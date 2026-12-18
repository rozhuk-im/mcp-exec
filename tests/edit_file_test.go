package mcpxec_test

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	mcpxec "github.com/mcp-exec/src"
)

// Tests for the edit_file tool — the standard line-based editing tool of the MCP
// reference filesystem server: each edit replaces an exact line sequence, the
// reply is a git-style diff, dryRun previews without writing, and paths stay
// inside the configured roots. These drive the tool through the exported API, the
// same path an MCP client takes.

// testFileConfig sets the file-tool part of the process-wide config for one test
// and restores it afterwards (the tests share the global Cfg).
func testFileConfig(t *testing.T, allowedDirs []string, chroot string, maxFileSize int64) {
	t.Helper()
	old := mcpxec.Cfg
	t.Cleanup(func() { mcpxec.Cfg = old })
	mcpxec.Cfg.AllowedDirs = allowedDirs
	mcpxec.Cfg.ChrootPath = chroot
	mcpxec.Cfg.MaxFileSize = maxFileSize
}

// tempFile puts content into a file named sample.txt inside a test directory and
// returns its path.
func tempFile(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// callEditFile runs a full tools/call round trip for the edit_file tool — the request
// carries the name the way the server announces it.
func callEditFile(t *testing.T, args string) *mcpxec.MCPResponse {
	t.Helper()
	req := &mcpxec.MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name": "` + mcpxec.ToolName("edit_file") + `", "arguments": ` + args + `}`),
	}
	return mcpxec.HandleRequest(req)
}

// resultText pulls the text content block out of a successful tools/call result.
func resultText(t *testing.T, resp *mcpxec.MCPResponse) string {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("expected a tool result, got a JSON-RPC error: %v", resp.Error)
	}
	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected the result to be a map, got %T", resp.Result)
	}
	content, ok := result["content"].([]map[string]interface{})
	if !ok || len(content) == 0 {
		t.Fatalf("expected a non-empty content array, got %#v", resp.Result)
	}
	text, ok := content[0]["text"].(string)
	if !ok {
		t.Fatalf("expected text to be a string, got %T", content[0]["text"])
	}
	return text
}

// toolFailureText checks that a failing tool call answered the way the MCP spec
// says it must: a tool result with isError:true, not a JSON-RPC protocol error.
func toolFailureText(t *testing.T, resp *mcpxec.MCPResponse) string {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("a tool failure must be a result with isError:true, got JSON-RPC error %v", resp.Error)
	}
	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected the result to be a map, got %T", resp.Result)
	}
	if v, ok := result["isError"].(bool); !ok || !v {
		t.Errorf("expected isError:true, got %#v", result)
	}
	content, ok := result["content"].([]map[string]interface{})
	if !ok || len(content) == 0 {
		t.Fatalf("expected a non-empty content array, got %#v", result)
	}
	text, ok := content[0]["text"].(string)
	if !ok {
		t.Fatalf("expected text to be a string, got %T", content[0]["text"])
	}
	return text
}

func TestEditFileToolInList(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	resp := mcpxec.HandleRequest(&mcpxec.MCPRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"})
	result, ok := resp.Result.(mcpxec.ListToolsResponse)
	if !ok {
		t.Fatalf("expected ListToolsResponse, got %T", resp.Result)
	}

	var tool *mcpxec.Tool
	for i, tl := range result.Tools {
		if tl.Name == mcpxec.ToolName("edit_file") {
			tool = &result.Tools[i]
		}
	}
	if tool == nil {
		t.Fatal("edit_file must be in tools/list")
	}

	// the wording of the standard tool
	for _, want := range []string{"line-based edits", "exact line sequences", "git-style diff", "allowed directories"} {
		if !strings.Contains(tool.Description, want) {
			t.Errorf("the description must mention %q, got %q", want, tool.Description)
		}
	}

	schema := tool.InputSchema
	if schema.Type != "object" {
		t.Errorf("the input must be an object, got %s", schema.Type)
	}
	if len(schema.Required) != 2 || schema.Required[0] != "path" || schema.Required[1] != "edits" {
		t.Errorf("path and edits must be required, got %v", schema.Required)
	}
	for _, key := range []string{"path", "edits", "dryRun"} {
		if _, ok := schema.Properties[key]; !ok {
			t.Errorf("the schema must describe %s, got %v", key, schema.Properties)
		}
	}
	dryRun, ok := schema.Properties["dryRun"].(map[string]any)
	if !ok {
		t.Fatal("dryRun must be a schema object")
	}
	if dryRun["type"] != "boolean" {
		t.Errorf("dryRun must be a boolean, got %v", dryRun["type"])
	}
	// line-based edits: lineStart/lineEnd/text are required for every edit
	edits, ok := schema.Properties["edits"].(map[string]any)
	if !ok {
		t.Fatal("edits must be a schema object")
	}
	if edits["type"] != "array" {
		t.Errorf("edits must be an array, got %v", edits["type"])
	}
	items, ok := edits["items"].(map[string]any)
	if !ok {
		t.Fatal("the array must describe its items")
	}
	required, ok := items["required"].([]string)
	if !ok || len(required) != 3 {
		t.Fatalf("every edit must require lineStart, lineEnd and text, got %#v", items["required"])
	}
	for _, key := range []string{"lineStart", "lineEnd", "text"} {
		found := false
		for _, r := range required {
			if r == key {
				found = true
			}
		}
		if !found {
			t.Errorf("the item schema must require %s, got %v", key, required)
		}
	}
	// protocol 2025-06-18 annotations: the tool writes, so the hints must be visible
	if tool.Annotations == nil {
		t.Fatal("edit_file must carry the annotation hints the protocol defines")
	}
	if tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint {
		t.Error("a tool that writes a file must carry the destructive hint")
	}
	if tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
		t.Error("a tool confined to the local filesystem must not claim the open-world hint")
	}
}

func TestEditFileAppliesEditsAndReturnsGitDiff(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	path := filepath.ToSlash(tempFile(t, t.TempDir(), "one\ntwo\nthree\nfour\n"))

	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 2, "lineEnd": 3, "text": "replaced"}]}`)
	text := resultText(t, resp)

	lines := strings.Split(text, "\n")
	if len(lines) < 5 {
		t.Fatalf("the standard reply is the git-style diff of the change, got %q", text)
	}
	if lines[0] != "Index: "+path { // unconfined — the header shows the resolved path
		t.Errorf("unexpected Index header %q", lines[0])
	}
	if lines[1] != strings.Repeat("=", 71) {
		t.Errorf("the git header separator must be 71 equal signs, got %q", lines[1])
	}
	if lines[2] != "--- "+path || lines[3] != "+++ "+path {
		t.Errorf("---/+++ headers expected, got %q and %q", lines[2], lines[3])
	}
	if !strings.HasPrefix(lines[4], "@@ -1,4 +1,3 @@") {
		t.Errorf("unexpected hunk header %q", lines[4])
	}
	if !strings.Contains(text, "-two\n") || !strings.Contains(text, "-three\n") || !strings.Contains(text, "+replaced\n") {
		t.Errorf("the diff must show the change, got %q", text)
	}

	// and the file itself must have changed
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	want := "one\nreplaced\nfour\n"
	if string(data) != want {
		t.Errorf("expected %q on disk, got %q", want, string(data))
	}
}

func TestEditFileDryRunPreviewsWithoutWriting(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	path := filepath.ToSlash(tempFile(t, t.TempDir(), "a\nb\nc\n"))

	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 2, "lineEnd": 2, "text": "x"}], "dryRun": true}`)
	text := resultText(t, resp)

	if !strings.Contains(text, "-b\n") || !strings.Contains(text, "+x\n") {
		t.Errorf("the preview must show the change, got %q", text)
	}
	if !strings.Contains(text, "@@ -") {
		t.Errorf("the preview must be a git-style diff, got %q", text)
	}

	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "a\nb\nc\n" {
		t.Errorf("dryRun must not write the file, got %q", string(data))
	}
}

func TestExecuteEditFileAppliesEditsBottomUp(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	path := filepath.ToSlash(tempFile(t, t.TempDir(), "1\n2\n3\n4\n5\n6\n"))

	// the bottom edit is listed first: line numbers are checked against the
	// original file, so both ranges must land where the caller meant them
	args := `{"path": "` + path + `", "edits": [{"lineStart": 5, "lineEnd": 6, "text": "five"}, {"lineStart": 1, "lineEnd": 2, "text": "one"}]}`

	res, err := mcpxec.ExecuteEditFile(json.RawMessage(args))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// the diff the tool returns is the answer itself now — the text block a client reads
	if res == "" {
		t.Fatal("the edits changed the file, the diff must not be empty")
	}

	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	want := "one\n3\n4\nfive\n"
	if string(data) != want {
		t.Errorf("expected %q on disk, got %q", want, string(data))
	}
	if !strings.Contains(res, "+one\n") || !strings.Contains(res, "+five\n") {
		t.Errorf("the diff must cover both edits, got %q", res)
	}
}

func TestApplyEditsBottomUp(t *testing.T) {
	before := "a\nb\nc\nd\n"
	edits := []mcpxec.LineEdit{
		{LineStart: json.Number("4"), LineEnd: json.Number("4"), Text: "four", Context: &mcpxec.LineContext{Line: json.Number("1"), Text: "a"}},
		{LineStart: json.Number("2"), LineEnd: json.Number("3"), Text: ""}, // an empty text deletes the range
	}

	got := mcpxec.ApplyEdits(before, edits)
	want := "a\nfour\n"
	if got != want {
		t.Errorf("edits applied bottom-up must give %q, got %q", want, got)
	}
}

func TestGenerateGitDiffFormat(t *testing.T) {
	before := "one\ntwo\nthree\n"
	after := "one\nTWO\nthree\n"

	diff := mcpxec.GenerateGitDiff("a.txt", before, after)
	lines := strings.Split(diff, "\n")
	if len(lines) < 6 {
		t.Fatalf("the diff is too short: %q", diff)
	}
	if lines[0] != "Index: a.txt" {
		t.Errorf("unexpected Index header %q", lines[0])
	}
	if lines[1] != strings.Repeat("=", 71) {
		t.Errorf("the git header separator must be 71 equal signs, got %q", lines[1])
	}
	if lines[2] != "--- a.txt" || lines[3] != "+++ a.txt" {
		t.Errorf("---/+++ headers expected, got %q and %q", lines[2], lines[3])
	}
	if lines[4] != "@@ -1,3 +1,3 @@" {
		t.Errorf("unexpected hunk header %q", lines[4])
	}
	if !strings.Contains(diff, " one\n-two\n+TWO\n three\n") {
		t.Errorf("the hunk must show context around the change, got %q", diff)
	}

	if mcpxec.GenerateGitDiff("a.txt", before, before) != "" {
		t.Error("identical content must produce no diff")
	}
}

func TestGenerateGitDiffTrailingNewline(t *testing.T) {
	// the file has no trailing newline; git says so with the standard marker
	before := "a\nb"
	after := "a\nnew\nb"

	diff := mcpxec.GenerateGitDiff("a.txt", before, after)
	if !strings.Contains(diff, "@@ -1,2 +1,3 @@") {
		t.Errorf("unexpected hunk header, got %q", diff)
	}
	if !strings.Contains(diff, "+new\n") {
		t.Errorf("the addition is missing, got %q", diff)
	}
	if !strings.Contains(diff, "\\ No newline at end of file") {
		t.Errorf("git must mark the missing trailing newline, got %q", diff)
	}
}

func TestResolveEditPathConfinement(t *testing.T) {
	old := mcpxec.Cfg
	defer func() { mcpxec.Cfg = old }()

	root := t.TempDir()
	outside := t.TempDir()
	mcpxec.Cfg.AllowedDirs = []string{root}

	inside := filepath.Join(root, "inside.txt")
	if got, err := mcpxec.ResolveEditPath(inside); err != nil || got != filepath.Clean(inside) {
		t.Errorf("a path inside the allowed root must be accepted, got %q, %v", got, err)
	}
	if _, err := mcpxec.ResolveEditPath(filepath.Join(outside, "outside.txt")); err == nil {
		t.Error("a path outside the allowed roots must be refused")
	}
	if _, err := mcpxec.ResolveEditPath("inside.txt"); err == nil {
		t.Error("relative paths must be refused when allowed_dirs is set")
	}

	// the chroot doubles as the root when allowed_dirs is empty
	mcpxec.Cfg.AllowedDirs = nil
	mcpxec.Cfg.ChrootPath = root
	if _, err := mcpxec.ResolveEditPath(inside); err != nil {
		t.Errorf("a file inside the chroot directory must be accepted, got %v", err)
	}
	if _, err := mcpxec.ResolveEditPath(filepath.Join(outside, "outside.txt")); err == nil {
		t.Error("a file outside the chroot directory must be refused")
	}

	// a symlink must not be a way out of the root
	target := filepath.Join(outside, "target.txt")
	if err := os.WriteFile(target, []byte("x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are not available here (%v)", err)
	}
	if _, err := mcpxec.ResolveEditPath(link); err == nil {
		t.Error("a symlink pointing outside the allowed root must be refused")
	}

	// with no roots at all the path is unconfined, relative paths included
	mcpxec.Cfg.ChrootPath = ""
	if got, err := mcpxec.ResolveEditPath("relative.txt"); err != nil || !filepath.IsAbs(got) {
		t.Errorf("without roots the path stays unconfined but absolute, got %q, %v", got, err)
	}
}

// The roots are compared after resolving symlinks, so a root reached through a
// symlink is the same directory as the one it points to and the paths under it
// are inside it — which is how macOS reaches every temporary directory (/var is
// private/var), and the check has to resolve both sides to meet there.
func TestResolveEditPathSymlinkedRoot(t *testing.T) {
	old := mcpxec.Cfg
	defer func() { mcpxec.Cfg = old }()

	root := t.TempDir()
	linkDir := t.TempDir()
	link := filepath.Join(linkDir, "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlinks are not available here (%v)", err)
	}
	mcpxec.Cfg.AllowedDirs = []string{link}

	// the root named by what it really is, not through the link, is the same root
	inside := filepath.Join(root, "inside.txt")
	if got, err := mcpxec.ResolveEditPath(inside); err != nil || got != filepath.Clean(inside) {
		t.Errorf("a path inside a symlinked root must be accepted, got %q, %v", got, err)
	}
	// and the same path named through the link is the same file
	viaLink := filepath.Join(link, "inside.txt")
	if got, err := mcpxec.ResolveEditPath(viaLink); err != nil || got != filepath.Clean(viaLink) {
		t.Errorf("a path through the symlinked root must be accepted, got %q, %v", got, err)
	}

	// resolution works both ways: a file inside the root that is a symlink out of
	// it stays outside, and stays refused
	target := filepath.Join(linkDir, "target.txt")
	if err := os.WriteFile(target, []byte("x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(root, "escape.txt")
	if err := os.Symlink(target, escape); err != nil {
		t.Skipf("symlinks are not available here (%v)", err)
	}
	if _, err := mcpxec.ResolveEditPath(escape); err == nil {
		t.Error("a symlink inside the root pointing outside it must be refused")
	}
}

func TestEditFileStaysInsideAllowedDirs(t *testing.T) {
	inside := t.TempDir()
	outside := t.TempDir()
	testFileConfig(t, []string{inside}, "", 0)

	path := filepath.ToSlash(tempFile(t, inside, "a\nb\n"))
	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 2, "lineEnd": 2, "text": "B"}], "dryRun": true}`)
	text := resultText(t, resp)
	// inside a root the diff header is relative to it, as the reference server renders it
	if !strings.HasPrefix(text, "Index: sample.txt\n") {
		t.Errorf("the header must be relative to the allowed root, got %q", text)
	}
	if !strings.Contains(text, "-b\n") || !strings.Contains(text, "+B\n") {
		t.Errorf("the preview must show the change, got %q", text)
	}

	other := filepath.ToSlash(tempFile(t, outside, "a\nb\n"))
	resp = callEditFile(t, `{"path": "`+other+`", "edits": [{"lineStart": 2, "lineEnd": 2, "text": "B"}], "dryRun": true}`)
	if resp.Error == nil {
		t.Fatalf("a path outside the allowed directories must be refused, got result %#v", resp.Result)
	}
	if resp.Error.Code != -32602 {
		t.Errorf("expected -32602 Invalid params, got %d (%s)", resp.Error.Code, resp.Error.Message)
	}
	if !strings.Contains(resp.Error.Message, "allowed") {
		t.Errorf("the message must explain the confinement, got %q", resp.Error.Message)
	}
}

func TestEditFileInvalidParams(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	path := filepath.ToSlash(tempFile(t, t.TempDir(), "alpha\nbeta\ngamma\n"))

	cases := []struct {
		args string
		why  string
	}{
		{`{"path": "` + path + `", "edits": [{"lineStart": 1, "lineEnd": 4, "text": "x"}]}`, "lineEnd past the end of the file"},
		{`{"path": "` + path + `", "edits": [{"lineStart": 0, "lineEnd": 1, "text": "x"}]}`, "lineStart below 1"},
		{`{"path": "` + path + `", "edits": [{"lineStart": 2, "lineEnd": 1, "text": "x"}]}`, "lineEnd before lineStart"},
		{`{"path": "` + path + `", "edits": [{"lineStart": 1.5, "lineEnd": 2, "text": "x"}]}`, "fractional line number"},
		{`{"path": "` + path + `", "edits": [{"lineStart": 1, "lineEnd": 1, "text": "x", "context": {"line": 2, "text": "not beta"}}]}`, "the context anchor does not match"},
		{`{"path": "` + path + `", "edits": []}`, "edits must contain at least one edit"},
		{`{"path": "", "edits": [{"lineStart": 1, "lineEnd": 1, "text": "x"}]}`, "path is required"},
		{`{"path": "` + path + `", "edits": [{"lineStart": 1, "lineEnd": 2, "text": "x"}, {"lineStart": 2, "lineEnd": 3, "text": "y"}]}`, "overlapping edits"},
	}

	for _, c := range cases {
		resp := callEditFile(t, c.args)
		if resp.Error == nil {
			t.Errorf("%s: expected a JSON-RPC error, got result %#v", c.why, resp.Result)
			continue
		}
		if resp.Error.Code != -32602 {
			t.Errorf("%s: expected -32602 Invalid params, got %d (%s)", c.why, resp.Error.Code, resp.Error.Message)
		}
	}

	// nothing was written — validation happens before the file is touched
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "alpha\nbeta\ngamma\n" {
		t.Errorf("rejected calls must not touch the file, got %q", string(data))
	}
}

func TestEditFileMissingFileIsToolError(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	// per the MCP spec a tool that cannot do its job answers with a tool result
	// carrying isError:true, not with a JSON-RPC protocol error
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "missing.txt"))
	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 1, "lineEnd": 1, "text": "x"}], "dryRun": true}`)

	text := toolFailureText(t, resp)
	if !strings.Contains(text, "missing.txt") {
		t.Errorf("the failure must name the file, got %q", text)
	}
}

func TestEditFileNoModification(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	path := filepath.ToSlash(tempFile(t, t.TempDir(), "x\ny\n"))

	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 1, "lineEnd": 1, "text": "x"}]}`)
	if resp.Error != nil {
		t.Fatalf("a no-op edit is not an error, got %v", resp.Error)
	}
	if text := resultText(t, resp); text != "No modification" {
		t.Errorf("expected the standard 'No modification' answer, got %q", text)
	}

	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "x\ny\n" {
		t.Errorf("a no-op must leave the file alone, got %q", string(data))
	}
}

func TestEditFilePreservesLineEndings(t *testing.T) {
	testFileConfig(t, nil, "", 0)

	path := filepath.ToSlash(tempFile(t, t.TempDir(), "first\r\nsecond\r\nthird\r\n"))

	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 2, "lineEnd": 2, "text": "new"}]}`)
	text := resultText(t, resp)
	if !strings.Contains(text, "+new") {
		t.Errorf("the change must show up in the diff, got %q", text)
	}

	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	want := "first\r\nnew\r\nthird\r\n"
	if string(data) != want {
		t.Errorf("a CRLF file must stay CRLF, expected %q, got %q", want, string(data))
	}
}

func TestEditFileKeepsPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are not a Windows concept here")
	}
	testFileConfig(t, nil, "", 0)

	path := filepath.Join(t.TempDir(), "mode.txt")
	if err := os.WriteFile(path, []byte("a\nb\nc\n"), 0640); err != nil {
		t.Fatal(err)
	}

	resp := callEditFile(t, `{"path": "`+filepath.ToSlash(path)+`", "edits": [{"lineStart": 2, "lineEnd": 2, "text": "B"}]}`)
	resultText(t, resp)

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0640 {
		t.Errorf("the atomic rewrite must keep the original permissions, got %v", fi.Mode().Perm())
	}
}

func TestEditFileSizeLimit(t *testing.T) {
	if mcpxec.DefaultMaxFileSize != 10*1024*1024 {
		t.Errorf("the documented default is 10MB, got %d", mcpxec.DefaultMaxFileSize)
	}
	testFileConfig(t, nil, "", 10) // 10 bytes

	path := filepath.ToSlash(tempFile(t, t.TempDir(), "this file is definitely longer than ten bytes\n"))

	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 1, "lineEnd": 1, "text": "x"}], "dryRun": true}`)
	text := toolFailureText(t, resp)
	if !strings.Contains(text, "max_file_size") {
		t.Errorf("the size limit must be reported to the caller, got %q", text)
	}
}

// TestApplyEditsNumberAgainstTheOriginalFile is the property test of a call with
// several edits: the numbers of every edit are the numbers of the ORIGINAL file, so
// an edit that changes the length of the file must not move the lines another edit
// is about. The reference is written straight from that rule — walk the original
// lines, splice each replacement in at its own number — and the order the edits
// arrive in is shuffled, because the order is not supposed to matter either.
func TestApplyEditsNumberAgainstTheOriginalFile(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	alphabet := []string{"alpha", "beta", "", "delta", "epsilon"}
	pick := func() string { return alphabet[rng.Intn(len(alphabet))] }

	// refEdit is one edit as the caller states it: a range of the original file and
	// the text that must stand there afterwards (empty = the range is deleted)
	type refEdit struct {
		start, end int
		text       string
	}

	// modelLines are the lines as the tool counts them — a file that ends with a
	// newline has one line per newline, not one more, and the line endings the file
	// mostly uses are the ones it keeps
	modelLines := func(content string) []string {
		if content == "" {
			return []string{""}
		}
		parts := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
		for i, p := range parts {
			parts[i] = strings.TrimSuffix(p, "\r")
		}
		return parts
	}

	referenceApply := func(content string, edits []refEdit) string {
		eol := "\n"
		crlf := strings.Count(content, "\r\n")
		if crlf > strings.Count(content, "\n")-crlf {
			eol = "\r\n"
		}
		final := strings.HasSuffix(content, "\n")
		lines := modelLines(content)

		sorted := append([]refEdit(nil), edits...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].start < sorted[j].start })

		var out []string
		cur := 1
		for _, e := range sorted {
			out = append(out, lines[cur-1:e.start-1]...)
			if e.text != "" {
				out = append(out, strings.Split(e.text, "\n")...)
			}
			cur = e.end + 1
		}
		out = append(out, lines[cur-1:]...)

		res := strings.Join(out, eol)
		if final && len(res) > 0 {
			res += eol
		}
		return res
	}

	checked := 0
	for iter := 0; iter < 400; iter++ {
		eol := "\n"
		if iter%3 == 0 {
			eol = "\r\n"
		}
		n := 1 + rng.Intn(30)
		base := make([]string, n)
		for i := range base {
			base[i] = pick()
		}
		final := iter%5 != 0
		if !final && base[n-1] == "" {
			// "...beta\n" is a file that ENDS with a newline, not a file whose last
			// line is empty and has no newline — the generator must not mix them up
			base[n-1] = "last"
		}
		content := strings.Join(base, eol)
		if final {
			content += eol
		}
		if len(modelLines(content)) != n {
			t.Fatalf("iter %d: the generator and the tool disagree about %q", iter, content)
		}

		// one to four edits, all of them ranges of the original file (overlapping
		// ones are refused by the tool, so they are not what this is about)
		var planned []refEdit
		for tries := 0; len(planned) < 1+rng.Intn(4) && tries < 25; tries++ {
			s := 1 + rng.Intn(n)
			e := s + rng.Intn(3)
			if e > n {
				e = n
			}
			overlap := false
			for _, p := range planned {
				if s <= p.end && p.start <= e {
					overlap = true
				}
			}
			if overlap {
				continue
			}
			text := ""
			switch rng.Intn(4) {
			case 1:
				text = pick()
			case 2, 3:
				k := 1 + rng.Intn(3)
				var sb []string
				for i := 0; i < k; i++ {
					sb = append(sb, pick())
				}
				text = strings.Join(sb, "\n")
			}
			planned = append(planned, refEdit{start: s, end: e, text: text})
		}
		if len(planned) == 0 {
			planned = append(planned, refEdit{start: 1, end: 1, text: "solo"})
		}

		shuffled := append([]refEdit(nil), planned...)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })

		edits := make([]mcpxec.LineEdit, len(shuffled))
		for i, p := range shuffled {
			edits[i] = mcpxec.LineEdit{
				LineStart: json.Number(strconv.Itoa(p.start)),
				LineEnd:   json.Number(strconv.Itoa(p.end)),
				Text:      p.text,
			}
		}

		got := mcpxec.ApplyEdits(content, edits)
		want := referenceApply(content, planned)
		checked++
		if got != want {
			t.Errorf("iter %d: content %q, the edits %v\nthe rule gives %q\nthe tool gives %q", iter, content, planned, want, got)
		}
	}
	t.Logf("cases checked: %d", checked)
}

// TestEditFileMultipleEditsShift is the same rule driven through the whole tool, with
// an edit that moves lines: the first edit inserts a line, so everything under it
// shifts down, and the second edit is written for line 5 of the file as it was before
// the call — it must still land on exactly that line.
func TestEditFileMultipleEditsShift(t *testing.T) {
	testFileConfig(t, nil, "", 0)
	path := filepath.ToSlash(tempFile(t, t.TempDir(), "beta\nalpha\ndelta\nepsilon\ndelta\n"))

	args := `{"path": "` + path + `", "edits": [{"lineStart": 2, "lineEnd": 4, "text": "alpha\nINSERTED"}, {"lineStart": 5, "lineEnd": 5, "text": ""}]}`
	text := resultText(t, callEditFile(t, args))

	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	want := "beta\nalpha\nINSERTED\n"
	if string(data) != want {
		t.Errorf("the file must be the original with both edits spliced in\nwant %q\ngot  %q", want, string(data))
	}
	if !strings.Contains(text, "+INSERTED\n") || !strings.Contains(text, "-delta\n") {
		t.Errorf("the diff must show both edits, got\n%s", text)
	}

	// the numbers of an edit are the numbers of the file before the call, so a range
	// reaching past its last line is bad input and nothing is written
	resp := callEditFile(t, `{"path": "`+path+`", "edits": [{"lineStart": 1, "lineEnd": 1, "text": "x"}, {"lineStart": 4, "lineEnd": 4, "text": ""}]}`)
	if resp.Error == nil {
		t.Errorf("the ranges must be measured on the original file, got result %#v", resp.Result)
	}
	data, err = os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Errorf("a rejected call must not touch the file, got %q", string(data))
	}
}
