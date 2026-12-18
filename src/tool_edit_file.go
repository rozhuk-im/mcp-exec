package mcpxec

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// This file implements the edit_file tool — the standard line-based file-editing
// tool of the MCP reference filesystem server: every edit replaces an exact line
// sequence with new content, the reply is a git-style diff, and dryRun previews
// the change without touching the file. Paths are confined to the configured
// roots (allowed_dirs, falling back to chroot_path); with no roots the file tool
// runs unconfined, which is the documented "trusted caller" model this server
// already uses for exec/shell. Pure stdlib, like the rest of the project.

// LineEdit is one line-based edit: the exact line sequence
// [LineStart, LineEnd] (1-indexed, inclusive) is replaced with Text.
// An empty Text deletes the range; Text may itself be several lines long.
type LineEdit struct {
	LineStart json.Number  `json:"lineStart"`
	LineEnd   json.Number  `json:"lineEnd"`
	Text      string       `json:"text"`
	Context   *LineContext `json:"context,omitempty"`
}

// LineContext anchors an edit to the original file: if it is given, line
// Context.Line must hold exactly Context.Text when the file is read. It makes an
// edit aimed at the wrong part of a file that changed under the caller fail
// loudly instead of quietly rewriting the wrong lines.
type LineContext struct {
	Line json.Number `json:"line"`
	Text string      `json:"text"`
}

// EditParams are the arguments of the edit_file tool — the standard
// path/edits/dryRun set.
type EditParams struct {
	Path   string     `json:"path"`
	Edits  []LineEdit `json:"edits"`
	DryRun bool       `json:"dryRun"`
}

// invalidParamsError marks an error that has to be reported as JSON-RPC -32602:
// bad input — missing or malformed parameters, a path outside the allowed roots.
type invalidParamsError struct{ message string }

func (e *invalidParamsError) Error() string { return e.message }

// fsError marks a tool-level failure (the file is missing, a read or a write
// failed). Per the MCP spec these come back as a tool result with isError:true,
// not as a protocol error.
type fsError struct{ message string }

func (e *fsError) Error() string { return e.message }

// toolHints spells out the protocol-2025-06-18 annotation hints for a tool.
// All four are given explicitly so a client sees the intent instead of the spec
// defaults (readOnly false, destructive true, idempotent false, openWorld true).
func toolHints(readOnly, destructive, idempotent, openWorld bool) *ToolAnnotations {
	return &ToolAnnotations{
		ReadOnlyHint:    &readOnly,
		DestructiveHint: &destructive,
		IdempotentHint:  &idempotent,
		OpenWorldHint:   &openWorld,
	}
}

// editFileTool is the tool definition, worded the way the standard tool is worded.
// The key is the [tool:<name>] section name, the argument ToolName builds the announced
// name from, and the title the tool reports.
func editFileTool() Tool {
	key := "edit_file"
	return Tool{
		Name:        ToolName(key),
		Title:       key,
		Description: fmt.Sprintf("Make line-based edits to a text file. Each edit replaces exact line sequences with new content. Returns a git-style diff showing the changes made. Only works within allowed directories. It runs on %s.", ServerName()),
		InputSchema: InputSchema{
			Type: "object",
			Properties: map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Path of the file to edit — absolute when allowed_dirs is set",
				},
				"edits": map[string]any{
					"type":        "array",
					"description": "Line-based edits, applied from the bottom of the file upwards so the line numbers stay valid",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"lineStart": map[string]any{"type": "number", "description": "First line of the edit (1-indexed)"},
							"lineEnd":   map[string]any{"type": "number", "description": "Last line of the edit (1-indexed, inclusive)"},
							"text":      map[string]any{"type": "string", "description": "Content to replace the edited lines with; may be multi-line, empty deletes the range"},
							"context": map[string]any{
								"description": "Optional anchor: this line of the original file must hold this text before the edit is applied",
								"anyOf": []any{
									map[string]any{
										"type": "object",
										"properties": map[string]any{
											"line": map[string]any{"type": "number", "description": "Line number of the anchor line (1-indexed)"},
											"text": map[string]any{"type": "string", "description": "Content the anchor line must have"},
										},
										"required": []string{"line", "text"},
									},
									map[string]any{"type": "null"},
								},
							},
						},
						"required": []string{"lineStart", "lineEnd", "text"},
					},
				},
				"dryRun": map[string]any{
					"type":        "boolean",
					"description": "Preview changes using git-style diff format",
					"default":     false,
				},
			},
			Required: []string{"path", "edits"},
		},
		Annotations: toolHints(false, true, false, false),
	}
}

// ExecuteEditFile applies the line-based edits of a standard edit_file call and returns
// the git-style diff of the change — the text block the answer carries, "No modification"
// when the edits turned out to be a no-op. Input problems come back as
// *invalidParamsError (JSON-RPC -32602); failures to touch the file come back as
// *fsError, which the caller renders as a tool result with isError:true.
func ExecuteEditFile(params json.RawMessage) (string, error) {
	var p EditParams
	if err := json.Unmarshal(params, &p); err != nil {
		return "", &invalidParamsError{message: "invalid parameters: " + err.Error()}
	}
	if strings.TrimSpace(p.Path) == "" {
		return "", &invalidParamsError{message: "path is required"}
	}
	if len(p.Edits) == 0 {
		return "", &invalidParamsError{message: "edits is required and must contain at least one edit"}
	}

	resolved, err := ResolveEditPath(p.Path)
	if err != nil {
		return "", &invalidParamsError{message: err.Error()}
	}

	content, err := readTextFile(resolved)
	if err != nil {
		return "", &fsError{message: err.Error()}
	}

	if err := validateEdits(content, p.Edits); err != nil {
		return "", &invalidParamsError{message: err.Error()}
	}

	newContent := ApplyEdits(content, p.Edits)
	display := displayPath(resolved)

	if newContent == content {
		return "No modification", nil
	}

	diff := GenerateGitDiff(display, content, newContent)

	if !p.DryRun {
		// Re-read immediately before writing: the edits were validated against the
		// content read above, and a concurrent writer must not be clobbered silently
		now, err := readTextFile(resolved)
		if err != nil {
			return "", &fsError{message: err.Error()}
		}
		if now != content {
			return "", &fsError{message: fmt.Sprintf("%s changed while editing; re-read it and apply the edits again", resolved)}
		}
		if err := writeTextFileAtomic(resolved, newContent); err != nil {
			return "", &fsError{message: err.Error()}
		}
	}

	return diff, nil
}

// splitAllowedDirs splits the comma-separated list of allowed roots (the same
// convention this server uses for auth_keys).
func splitAllowedDirs(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// fileRoots returns the roots the file tool is confined to. Explicit allowed_dirs
// wins; a configured chroot doubles as the root when nothing else is set — chroot()
// is applied to the child processes only, so the server itself sees the host
// filesystem, and pointing the file tool at the same directory gives the isolation
// the chroot option promises. No roots = no confinement, matching the documented
// "trusted caller" model of this server.
func fileRoots() []string {
	roots := make([]string, 0, len(Cfg.AllowedDirs)+1)
	for _, d := range Cfg.AllowedDirs {
		if strings.TrimSpace(d) == "" {
			continue
		}
		if abs, err := filepath.Abs(strings.TrimSpace(d)); err == nil {
			roots = append(roots, filepath.Clean(abs))
		}
	}
	if len(roots) == 0 && Cfg.ChrootPath != "" {
		if abs, err := filepath.Abs(Cfg.ChrootPath); err == nil {
			roots = append(roots, filepath.Clean(abs))
		}
	}
	return roots
}

// maxFileSizeLimit is the configured cap with the built-in default applied.
func maxFileSizeLimit() int64 {
	if Cfg.MaxFileSize > 0 {
		return Cfg.MaxFileSize
	}
	return DefaultMaxFileSize
}

// ResolveEditPath resolves the path argument of edit_file against the allowed
// roots. Confinement is checked after resolving symlinks as deep as the existing
// part of the path goes, the roots the same way, so a symlink cannot be used to
// edit something outside the roots and a root reached through a symlink keeps
// covering its own tree. With no roots configured the path is cleaned and used
// as-is.
func ResolveEditPath(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("path is required")
	}
	roots := fileRoots()

	abs := p
	if !filepath.IsAbs(abs) {
		if len(roots) == 0 {
			// unconfined — relative paths are taken against the server's working directory
			if wd, err := os.Getwd(); err == nil {
				abs = filepath.Join(wd, abs)
			}
		} else {
			return "", fmt.Errorf("path %s must be absolute when allowed_dirs is set", p)
		}
	}

	clean := filepath.Clean(abs)
	if len(roots) == 0 {
		return clean, nil
	}

	real, err := realpathNearest(clean)
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		// the root is resolved too, so both sides of the check meet on the real
		// filesystem: a root reached through a symlink is the directory it points
		// to (macOS mounts /var — and every temporary directory under it — as
		// private/var), and comparing that root as spelled would leave everything
		// inside it outside
		if realRoot, err := realpathNearest(root); err == nil && insideRoot(realRoot, real) {
			return clean, nil
		}
		// a root that does not exist cannot be resolved, and is taken as spelled
		if insideRoot(root, real) {
			return clean, nil
		}
	}
	return "", fmt.Errorf("path %s is outside the allowed directories (%s)", p, strings.Join(roots, ", "))
}

// realpathNearest resolves symlinks as far as the path exists on disk (the file
// itself may not exist yet, so EvalSymlinks alone is not enough); the unresolved
// tail is appended back to the resolved prefix.
func realpathNearest(p string) (string, error) {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(real), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("cannot resolve symlinks on %s (%v), so it cannot be confirmed to be inside the allowed directories", p, err)
	}

	var tail []string
	path := filepath.Clean(p)
	for {
		tail = append(tail, filepath.Base(path))
		parent := filepath.Dir(path)
		if parent == path {
			return filepath.Clean(p), nil // nothing on the path exists — nothing to resolve
		}
		path = parent
		if real, err := filepath.EvalSymlinks(path); err == nil {
			out := real
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return filepath.Clean(out), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("cannot resolve symlinks on %s (%v), so it cannot be confirmed to be inside the allowed directories", p, err)
		}
	}
}

// insideRoot reports whether a cleaned path sits inside a cleaned root
// (the path being the root itself counts as inside).
func insideRoot(root, p string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// displayPath is the path the diff header shows — relative to the allowed root
// when there is one (as the reference server renders it, so the absolute layout
// of the server host is not leaked into the reply), otherwise the path as
// resolved. Both spell the path the way the reply says it: the slash form of
// git, which on Windows is not the way the OS spells it.
func displayPath(abs string) string {
	for _, root := range fileRoots() {
		if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

// readTextFile reads a file for the file tool, refusing anything that is not a
// regular file and anything larger than the configured max_file_size.
func readTextFile(p string) (string, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", p, err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", p)
	}
	if limit := maxFileSizeLimit(); fi.Size() > limit {
		return "", fmt.Errorf("%s is %d bytes, over max_file_size (%d bytes)", p, fi.Size(), limit)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", p, err)
	}
	return string(data), nil
}

// writeTextFileAtomic writes through a temporary file in the target's own
// directory and renames it over the target, so a reader never sees a half-written
// file (rename is atomic within one filesystem — which is exactly why the
// temporary file is put next to the target). The original permissions are kept.
func writeTextFileAtomic(p, content string) error {
	mode := os.FileMode(0644)
	if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
		mode = fi.Mode().Perm()
	}

	tmp, err := os.CreateTemp(filepath.Dir(p), ".mcp-exec-")
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", p, err)
	}
	name := tmp.Name()
	fail := func(action string, err error) error {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("cannot %s %s: %w", action, p, err)
	}

	if _, err := tmp.WriteString(content); err != nil {
		return fail("write", err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail("set the permissions of", err)
	}
	if err := tmp.Sync(); err != nil {
		return fail("flush", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("cannot write %s: %w", p, err)
	}
	if err := os.Rename(name, p); err != nil {
		os.Remove(name)
		return fmt.Errorf("cannot replace %s: %w", p, err)
	}
	return nil
}

// splitLines splits content into lines without their endings and reports whether
// the last line ended with a newline — git-style diffs need to know that.
// CRLF endings are normalised away here and restored on join, so the round trip
// through ApplyEdits preserves the line endings a file predominantly uses.
func splitLines(content string) ([]string, bool) {
	if content == "" {
		return []string{""}, false
	}
	finalNL := strings.HasSuffix(content, "\n")
	body := content
	if finalNL {
		// for diff purposes the last line is the text before the final newline
		body = body[:len(body)-1]
	}
	parts := strings.Split(body, "\n")
	for i, p := range parts {
		parts[i] = strings.TrimSuffix(p, "\r")
	}
	return parts, finalNL
}

// dominantEOL picks the line ending the file mostly uses (what an editor writes
// back on save); mixed endings are normalised to the dominant style, and pure LF
// files stay LF.
func dominantEOL(content string) string {
	crlf := strings.Count(content, "\r\n")
	lf := strings.Count(content, "\n") - crlf
	if crlf > lf {
		return "\r\n"
	}
	return "\n"
}

// joinLines is the inverse of splitLines.
func joinLines(lines []string, eol string, finalNL bool) string {
	if len(lines) == 0 {
		return ""
	}
	out := strings.Join(lines, eol)
	if finalNL {
		out += eol
	}
	return out
}

// ApplyEdits applies line-based edits to content and returns the new content.
// Edits are applied from the bottom of the file upwards (stable sort by
// lineStart, descending), so the line numbers of every remaining edit stay valid
// after the previous ones have changed the length of the file — which is what
// lets a caller list several edits for one call in any order.
func ApplyEdits(content string, edits []LineEdit) string {
	lines, finalNL := splitLines(content)
	eol := dominantEOL(content)

	sorted := make([]LineEdit, len(edits))
	copy(sorted, edits)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, _ := strconv.Atoi(sorted[i].LineStart.String())
		b, _ := strconv.Atoi(sorted[j].LineStart.String())
		return a > b
	})

	for _, e := range sorted {
		start, _ := strconv.Atoi(e.LineStart.String())
		end, _ := strconv.Atoi(e.LineEnd.String())
		// the ranges were validated against this content by validateEdits,
		// and edits never overlap, so the mapping is exact
		var replacement []string
		if e.Text != "" {
			replacement = strings.Split(e.Text, "\n")
		}
		out := make([]string, 0, len(lines))
		out = append(out, lines[:start-1]...)
		out = append(out, replacement...)
		out = append(out, lines[end:]...)
		lines = out
	}

	return joinLines(lines, eol, finalNL)
}

// checkedEdit is a validated edit — whole numbers, ready for the overlap check.
type checkedEdit struct {
	order int // 1-based position in the request, for readable messages
	start int
	end   int
}

// validateEdits checks every edit against the original file before anything is
// written: ranges must be inside the file, ordered and non-overlapping, whole
// numbers, and a given context anchor must match. Overlapping edits are rejected
// because the result would depend on the order they are applied in.
func validateEdits(content string, edits []LineEdit) error {
	lines, _ := splitLines(content)

	checked := make([]checkedEdit, 0, len(edits))
	for i, e := range edits {
		start, err := wholeNumber(e.LineStart, "lineStart")
		if err != nil {
			return fmt.Errorf("edit %d: %s", i+1, err)
		}
		end, err := wholeNumber(e.LineEnd, "lineEnd")
		if err != nil {
			return fmt.Errorf("edit %d: %s", i+1, err)
		}
		if start < 1 {
			return fmt.Errorf("edit %d: lineStart must be >= 1 (line numbers are 1-indexed)", i+1)
		}
		if end < start {
			return fmt.Errorf("edit %d: lineEnd %d cannot be before lineStart %d", i+1, end, start)
		}
		if end > len(lines) {
			return fmt.Errorf("edit %d: lineEnd %d is out of range — the file has %d line(s)", i+1, end, len(lines))
		}

		if e.Context != nil {
			line, err := wholeNumber(e.Context.Line, "context.line")
			if err != nil {
				return fmt.Errorf("edit %d: %s", i+1, err)
			}
			if line < 1 || line > len(lines) {
				return fmt.Errorf("edit %d: context.line %d is out of range — the file has %d line(s)", i+1, line, len(lines))
			}
			if lines[line-1] != e.Context.Text {
				return fmt.Errorf("edit %d: context mismatch — line %d holds %q, the caller expected %q", i+1, line, lines[line-1], e.Context.Text)
			}
		}

		checked = append(checked, checkedEdit{order: i + 1, start: start, end: end})
	}

	sorted := make([]checkedEdit, len(checked))
	copy(sorted, checked)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].start < sorted[j].start })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].start <= sorted[i-1].end {
			return fmt.Errorf("edit %d (lines %d-%d) and edit %d (lines %d-%d) overlap — edits must cover distinct line ranges",
				sorted[i-1].order, sorted[i-1].start, sorted[i-1].end, sorted[i].order, sorted[i].start, sorted[i].end)
		}
	}
	return nil
}

// wholeNumber accepts only whole JSON numbers, so a fractional line number cannot
// slip through the "number" schema type.
func wholeNumber(n json.Number, name string) (int, error) {
	if n.String() == "" {
		return 0, fmt.Errorf("%s is required (whole 1-indexed line numbers)", name)
	}
	v, err := strconv.Atoi(n.String())
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole line number, got %s", name, n.String())
	}
	return v, nil
}

// diffOp is one line of a diff script: " " = unchanged, "-" = removed from the
// original, "+" = added by the new content. oldNo/newNo are the 1-based line numbers
// in the two files (0 when the line does not exist there): the renderer takes the
// text from the file the line belongs to, and the numbers are also what decides
// where the "\ No newline at end of file" marker goes.
type diffOp struct {
	kind  string
	oldNo int
	newNo int
}

// diffHunk is one hunk of a git-style diff, with the numbers for its @@ header.
type diffHunk struct {
	ops      []diffOp
	oldStart int
	oldCount int
	newStart int
	newCount int
}

// diffContext is the number of unchanged lines shown around a change — git's
// default, which is also the unified-diff standard.
const diffContext = 3

// maxDiffEdits is the budget of the diff search: a change bigger than this is a
// rewrite, and a rewrite is drawn as a single whole-file replace hunk, which is still
// a correct diff, just not a minimal one.
const maxDiffEdits = 1 << 12

// GenerateGitDiff renders a git-style diff between two versions of the same file:
// Index/===/---/+++ headers, @@ -old +new @@ hunk headers, and the
// "\ No newline at end of file" marker where git would put it. It returns an
// empty string when nothing changed.
func GenerateGitDiff(path, oldContent, newContent string) string {
	if oldContent == newContent {
		return ""
	}

	oldLines, oldFinal := splitLines(oldContent)
	newLines, newFinal := splitLines(newContent)

	// a line is the same line for the diff only if it also ends the same way, so the
	// search runs on the keys and the text is taken from the two files when the answer
	// is written
	ops := normalizeScript(diffLines(matchKeys(oldLines, oldFinal), matchKeys(newLines, newFinal)))
	hunks := groupHunks(ops)

	var sb strings.Builder
	sb.WriteString("Index: " + path + "\n")
	sb.WriteString(strings.Repeat("=", 71) + "\n") // git's header separator
	sb.WriteString("--- " + path + "\n")
	sb.WriteString("+++ " + path + "\n")

	for _, h := range hunks {
		sb.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", h.oldStart, h.oldCount, h.newStart, h.newCount))
		for _, op := range h.ops {
			noNewline := (op.oldNo == len(oldLines) && !oldFinal && op.kind != "+") ||
				(op.newNo == len(newLines) && !newFinal && op.kind != "-")

			text := ""
			switch op.kind {
			case "+":
				text = newLines[op.newNo-1]
			default: // " " is the same text in both files, "-" is the original's
				text = oldLines[op.oldNo-1]
			}

			sb.WriteString(op.kind + text + "\n")
			if noNewline {
				sb.WriteString("\\ No newline at end of file\n")
			}
		}
	}

	return sb.String()
}

// matchKeys returns how the diff sees every line: the lines that end with a newline
// carry it in their key, so the last line of a file that has no trailing newline —
// the one the marker is about — cannot pair with a line that does end with one.
func matchKeys(lines []string, finalNL bool) []string {
	keys := make([]string, len(lines))
	for i := range lines {
		keys[i] = lines[i]
		if finalNL || i < len(lines)-1 {
			keys[i] += "\n"
		}
	}
	return keys
}

// diffLines produces the diff script of the two files — the shortest edit script
// (Myers' O((N+M)D) algorithm in its linear-space form, the search the line-based
// diff tools run, so the script comes out the way theirs comes out). The common prefix
// and the common suffix are unchanged lines by definition and are taken out of the
// search first: that is what keeps a few edits in a big file a few hunks. A change
// above maxDiffEdits degrades to one whole-file replace.
func diffLines(oldKeys, newKeys []string) []diffOp {
	n, m := len(oldKeys), len(newKeys)
	ops := make([]diffOp, 0, n+m)

	max := (n + m + 1) / 2
	st := &myersState{
		fwd:    make([]int, 2*max+3),
		rev:    make([]int, 2*max+3),
		off:    max + 1, // centres diagonal 0; the slack lets a step read k±1 at the edges
		ops:    &ops,
		budget: maxDiffEdits,
	}

	myersWalk(oldKeys, newKeys, 0, n, 0, m, st)
	if st.bailed {
		return wholeFileOps(n, m)
	}
	return ops
}

// myersState carries the two frontiers of the search — allocated once for the whole
// walk and reused by every level of the recursion — the line numbers of the answer,
// and the edit budget.
type myersState struct {
	fwd    []int // furthest column reached on diagonal k (index k+off), from the start
	rev    []int // the same measured from the end (mirrored coordinates)
	off    int
	ops    *[]diffOp
	budget int
	bailed bool
}

// myersWalk appends the edit script of a[lo:hi] against b[blo:bhi] to *st.ops,
// dividing the range at a diagonal run of an optimal path (the middle snake) and
// recursing on the two halves — the linear-space form of Myers' algorithm. A range
// the budget cannot afford sets st.bailed; the caller then draws the file as one
// whole-file change, so a half-written answer is fine.
func myersWalk(a, b []string, lo, hi, blo, bhi int, st *myersState) {
	if st.bailed {
		return
	}

	// the common prefix is emitted at once, the common suffix after the core —
	// trimming both is what keeps the search the size of the change, and it is what
	// guarantees that the middle snake below splits the core into two smaller ones
	for lo < hi && blo < bhi && a[lo] == b[blo] {
		*st.ops = append(*st.ops, diffOp{kind: " ", oldNo: lo + 1, newNo: blo + 1})
		lo++
		blo++
	}
	suffixLo, suffixBlo := hi, bhi
	for suffixLo > lo && suffixBlo > blo && a[suffixLo-1] == b[suffixBlo-1] {
		suffixLo--
		suffixBlo--
	}

	switch {
	case lo == suffixLo && blo == suffixBlo:
		// nothing is left between the two trims
	case lo == suffixLo:
		for j := blo; j < suffixBlo; j++ {
			*st.ops = append(*st.ops, diffOp{kind: "+", newNo: j + 1})
		}
	case blo == suffixBlo:
		for i := lo; i < suffixLo; i++ {
			*st.ops = append(*st.ops, diffOp{kind: "-", oldNo: i + 1})
		}
	default:
		x0, y0, x1, y1, ok := middleSnake(a, b, lo, suffixLo, blo, suffixBlo, st)
		if !ok {
			st.bailed = true
			return
		}
		myersWalk(a, b, lo, x0, blo, y0, st)
		for i, j := x0, y0; i < x1; i++ {
			*st.ops = append(*st.ops, diffOp{kind: " ", oldNo: i + 1, newNo: j + 1})
			j++
		}
		myersWalk(a, b, x1, suffixLo, y1, suffixBlo, st)
	}

	for i, j := suffixLo, suffixBlo; i < hi; i++ {
		*st.ops = append(*st.ops, diffOp{kind: " ", oldNo: i + 1, newNo: j + 1})
		j++
	}
}

// middleSnake finds a diagonal run an optimal path through the core a[lo:hi] against
// b[blo:bhi] passes through — Myers' MIDDLE_SNAKE. Both sides are non-empty and
// differ at both ends (myersWalk guarantees that), so the run always splits the core
// into two smaller ones. ok is false when the search reaches the budget without the
// two frontiers overlapping.
func middleSnake(a, b []string, lo, hi, blo, bhi int, st *myersState) (x0, y0, x1, y1 int, ok bool) {
	n, m := hi-lo, bhi-blo
	delta := n - m
	odd := delta&1 != 0

	// the depth the budget allows: an overlap at depth d means D = 2d-1 with an odd
	// delta and D = 2d with an even one (D always has delta's parity), and the search
	// never needs more than ceil((n+m)/2)
	limit := (n + m + 1) / 2
	depth := st.budget
	if odd {
		depth = (st.budget + 1) / 2
	} else {
		depth = st.budget / 2
	}
	if depth < limit {
		limit = depth
	}

	// the frontiers are shared by every level of the recursion: only the seed slot is
	// reset here, every other slot a depth reads was written by this same call
	fwd, rev, off := st.fwd, st.rev, st.off
	fwd[off+1] = 0
	rev[off+1] = 0

	for d := 0; d <= limit; d++ {
		// forward, from the top-left: the furthest column reached on each diagonal of
		// this parity, taking the step down (an insert) when the two tie
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && fwd[off+k-1] < fwd[off+k+1]) {
				x = fwd[off+k+1]
			} else {
				x = fwd[off+k-1] + 1
			}
			y := x - k
			xStart, yStart := x, y
			for x < n && y < m && a[lo+x] == b[blo+y] {
				x++
				y++
			}
			fwd[off+k] = x
			if odd && k >= delta-(d-1) && k <= delta+(d-1) && x+rev[off+delta-k] >= n {
				return lo + xStart, blo + yStart, lo + x, blo + y, true
			}
		}

		// backward, from the bottom-right, in mirrored coordinates: u counts from the
		// end of a, v from the end of b
		for k := -d; k <= d; k += 2 {
			var u int
			if k == -d || (k != d && rev[off+k-1] < rev[off+k+1]) {
				u = rev[off+k+1]
			} else {
				u = rev[off+k-1] + 1
			}
			v := u - k
			uStart, vStart := u, v
			for u < n && v < m && a[lo+n-u-1] == b[blo+m-v-1] {
				u++
				v++
			}
			rev[off+k] = u
			if !odd && k >= delta-d && k <= delta+d && u+fwd[off+delta-k] >= n {
				return lo + n - u, blo + m - v, lo + n - uStart, blo + m - vStart, true
			}
		}
	}
	return 0, 0, 0, 0, false
}

// wholeFileOps draws every line of the two files as a change — the shape the diff
// takes when the change is bigger than the search budget.
func wholeFileOps(n, m int) []diffOp {
	ops := make([]diffOp, 0, n+m)
	for i := 1; i <= n; i++ {
		ops = append(ops, diffOp{kind: "-", oldNo: i})
	}
	for j := 1; j <= m; j++ {
		ops = append(ops, diffOp{kind: "+", newNo: j})
	}
	return ops
}

// groupHunks packs the script into hunks with up to diffContext unchanged lines
// around each change; two change blocks separated by no more than 2*diffContext
// unchanged lines are merged into one hunk, as git and unified diff do.
func groupHunks(ops []diffOp) []diffHunk {
	var changes []int
	for i, op := range ops {
		if op.kind != " " {
			changes = append(changes, i)
		}
	}
	if len(changes) == 0 {
		return nil
	}

	var groups [][2]int
	first, last := changes[0], changes[0]
	for _, c := range changes[1:] {
		if c-last-1 > 2*diffContext {
			groups = append(groups, [2]int{first, last})
			first = c
		}
		last = c
	}
	groups = append(groups, [2]int{first, last})

	hunks := make([]diffHunk, 0, len(groups))
	for _, g := range groups {
		lo, hi := g[0]-diffContext, g[1]+diffContext+1
		if lo < 0 {
			lo = 0
		}
		if hi > len(ops) {
			hi = len(ops)
		}
		h := diffHunk{ops: ops[lo:hi]}
		for _, op := range h.ops {
			if op.oldNo > 0 {
				if h.oldCount == 0 {
					h.oldStart = op.oldNo
				}
				h.oldCount++
			}
			if op.newNo > 0 {
				if h.newCount == 0 {
					h.newStart = op.newNo
				}
				h.newCount++
			}
		}
		hunks = append(hunks, h)
	}
	return hunks
}

// normalizeScript puts every run of changes in the shape the diff tools write it
// in: the lines removed from the original first, then the lines the new content
// adds. A run of changes is a maximal block of changed lines, and the removals and
// the additions of such a block are one change whatever their order in the script —
// each op carries the number of the line it is about, and a patch reads its
// consumption stream from the "-" and " " ops and its output stream from the "+" and
// " " ones, so grouping them leaves both streams exactly as they were. git, GNU
// diff and patch all write a change this way, so doing it makes the reply theirs.
func normalizeScript(ops []diffOp) []diffOp {
	out := make([]diffOp, 0, len(ops))
	for i := 0; i < len(ops); {
		if ops[i].kind == " " {
			out = append(out, ops[i])
			i++
			continue
		}
		j := i
		for j < len(ops) && ops[j].kind != " " {
			j++
		}
		var dels, adds []diffOp
		for _, op := range ops[i:j] {
			if op.kind == "-" {
				dels = append(dels, op)
			} else {
				adds = append(adds, op)
			}
		}
		out = append(out, dels...)
		out = append(out, adds...)
		i = j
	}
	return out
}
