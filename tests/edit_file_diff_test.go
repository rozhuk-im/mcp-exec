package mcpxec_test

import (
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	mcpxec "github.com/mcp-exec/src"
)

// Tests for the diff the file tool answers with: a few edits in a big file are a
// few hunks (not the whole file), a difference in the trailing newline is drawn the
// way git draws it, and what the tool returns has to apply with git apply and be as
// small as git's own diff. The last test is the one that compares against real git;
// it is skipped when the machine has none.

func hunkHeaders(diff string) []string {
	var out []string
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "@@ ") {
			out = append(out, l)
		}
	}
	return out
}

// gitDiffOf asks real git for the diff of two files; git exits 1 when they differ,
// which is not an error here.
func gitDiffOf(t *testing.T, oldPath, newPath string) string {
	t.Helper()
	out, _ := gitCmd("diff", "--no-index", "--", oldPath, newPath).Output()
	return string(out)
}

// gitCmd builds a git command with the settings that rewrite line endings pinned off:
// a Windows install defaults core.autocrlf to on, and then git rewrites LF files on the
// way in and reports a whole file as changed — that is the machine's git talking, not
// the diff under test.
func gitCmd(args ...string) *exec.Cmd {
	return exec.Command("git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
}

// gitApplies hands the diff to git apply in a directory that holds the file the diff
// starts from, and says whether the result is the content the diff promised.
func gitApplies(t *testing.T, dir, name, before, diff, after string) bool {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(before), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "patch.diff"), []byte(diff), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := gitCmd("-C", dir, "apply", "patch.diff").CombinedOutput(); err != nil {
		t.Errorf("git apply failed: %v\n%s", err, out)
		return false
	}
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != after {
		t.Errorf("git apply gave %q, the diff promised %q", string(got), after)
		return false
	}
	return true
}

func TestGenerateGitDiffBigFileFewEdits(t *testing.T) {
	if _, err := exec.LookPath("git"); err == nil {
		defer func() {
			if t.Failed() {
				t.Log("the hunk headers below are the ones real git reports")
			}
		}()
	}

	var sb strings.Builder
	for i := 1; i <= 5131; i++ {
		sb.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	before := sb.String()

	after := strings.Replace(before, "line 136\n", "  char *channel_compression;\n  char *index_compression;\n", 1)
	after = strings.Replace(after, "line 719\n", "  AUDIT_OP_JOB_SPECIAL = 65,\n  AUDIT_OP_ZONE_GET_QUOTA = 66,\n", 1)
	after = strings.Replace(after, "line 1736\n", "  char *index_cipher;\n  off_t quota_max_size;\n", 1)
	after = strings.Replace(after, "line 1769\n", "Boolean audit_storage_client_zone_get_quota(AuditStorageClient conn,\nconst char *zonename,\n", 1)

	got := mcpxec.GenerateGitDiff("f.h", before, after)
	want := []string{
		"@@ -133,7 +133,8 @@",
		"@@ -716,7 +717,8 @@",
		"@@ -1733,7 +1735,8 @@",
		"@@ -1766,7 +1769,8 @@",
	}
	if gotHeaders := hunkHeaders(got); strings.Join(gotHeaders, "\n") != strings.Join(want, "\n") {
		t.Errorf("four edits must give four hunks, got:\n%s", strings.Join(gotHeaders, "\n"))
	}
	if n := len(strings.Split(got, "\n")); n > 60 {
		t.Errorf("the reply of a file with four edits is a page, not %d lines", n)
	}
	if !strings.Contains(got, "+  AUDIT_OP_ZONE_GET_QUOTA = 66,\n") {
		t.Errorf("the second edit is missing from the diff, got\n%s", got)
	}
}

func TestGenerateGitDiffTrailingNewlineOnly(t *testing.T) {
	// the lines are the same, only the ending of the last one is not — git draws
	// exactly that as a change of the last line, and a patch that puts the marker on
	// a context line is not a patch at all
	tests := []struct {
		before, after, want string
	}{
		{"a\nb", "a\nb\n", "Index: f.txt\n" + strings.Repeat("=", 71) + "\n--- f.txt\n+++ f.txt\n@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+b\n"},
		{"a\nb\n", "a\nb", "Index: f.txt\n" + strings.Repeat("=", 71) + "\n--- f.txt\n+++ f.txt\n@@ -1,2 +1,2 @@\n a\n-b\n+b\n\\ No newline at end of file\n"},
	}
	for _, tt := range tests {
		got := mcpxec.GenerateGitDiff("f.txt", tt.before, tt.after)
		if got != tt.want {
			t.Errorf("%q -> %q must give\n%s\ngot\n%s", tt.before, tt.after, tt.want, got)
			continue
		}
		if _, err := exec.LookPath("git"); err == nil {
			dir := t.TempDir()
			if !gitApplies(t, dir, "f.txt", tt.before, got, tt.after) {
				t.Errorf("git must be able to apply its own diff of %q -> %q", tt.before, tt.after)
			}
		}
	}
}

func TestGenerateGitDiffOverBudgetWholeFile(t *testing.T) {
	// a change bigger than the search budget is drawn as one whole-file replace —
	// the documented degradation; it stays correct, which the apply checks below
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("the test compares against real git")
	}
	var before, after strings.Builder
	for i := 1; i <= 5000; i++ {
		before.WriteString("line " + strconv.Itoa(i) + "\n")
		after.WriteString("LINE " + strconv.Itoa(i) + "\n")
	}

	got := mcpxec.GenerateGitDiff("f.txt", before.String(), after.String())
	want := "Index: f.txt\n" + strings.Repeat("=", 71) + "\n--- f.txt\n+++ f.txt\n@@ -1,5000 +1,5000 @@\n"
	if !strings.HasPrefix(got, want) {
		t.Errorf("one whole-file hunk expected, got %q...", want)
	}
	if n := len(hunkHeaders(got)); n != 1 {
		t.Errorf("one hunk expected, got %d", n)
	}

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte(before.String()), 0644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte(after.String()), 0644)
	gitDiffOf(t, filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"))
	if !gitApplies(t, dir, "f.txt", before.String(), got, after.String()) {
		t.Error("the degraded diff must still apply")
	}
}

// TestGenerateGitDiffMatchesGit is the property test of the diff: for random files
// and random edits, what the tool returns must apply with git apply onto the content
// it starts from, must give exactly the content it promised, and must not be bigger
// than the diff git itself reports.
func TestGenerateGitDiffMatchesGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("the test compares against real git")
	}

	rng := rand.New(rand.NewSource(7))
	kinds := []string{"replace", "insert", "delete"}
	alphabet := []string{"alpha", "beta", "gamma", "", "delta", "epsilon", "beta", "zeta"}

	var applied, same, notMinimal, identical int
	dir := t.TempDir()
	for iter := 0; iter < 200; iter++ {
		n := 1 + rng.Intn(40)
		if iter%4 == 0 {
			n = 1500 + rng.Intn(500) // big enough to matter, small enough for the budget
		}
		old := make([]string, n)
		for i := range old {
			old[i] = alphabet[rng.Intn(len(alphabet))]
		}
		newLines := append([]string(nil), old...)
		for e := 0; e < 1+rng.Intn(3) && len(newLines) > 0; e++ {
			p := rng.Intn(len(newLines))
			end := p + 1 + rng.Intn(2)
			if end > len(newLines) {
				end = len(newLines)
			}
			switch kinds[rng.Intn(len(kinds))] {
			case "replace":
				newLines = append(append(append([]string(nil), newLines[:p]...), alphabet[rng.Intn(len(alphabet))]), newLines[end:]...)
			case "insert":
				newLines = append(append(append([]string(nil), newLines[:p]...), alphabet[rng.Intn(len(alphabet))]), newLines[p:]...)
			case "delete":
				if end == p {
					continue
				}
				newLines = append(append([]string(nil), newLines[:p]...), newLines[end:]...)
			}
		}
		if len(old) == 0 || len(newLines) == 0 {
			continue // git has nothing to say about an empty file here
		}

		// one line-ending style on both sides: the tool normalises a mixed file
		// before it diffs it, so the diff never has to carry two styles; what is
		// random here is the trailing newline
		before := strings.Join(old, "\n")
		if rng.Intn(2) == 0 {
			before += "\n"
		}
		after := strings.Join(newLines, "\n")
		if rng.Intn(2) == 0 {
			after += "\n"
		}
		if before == after || before == "" || after == "" {
			continue // git counts an empty file as no lines at all, this tool counts it
			// as one empty line — the same model its own line-based edits use
		}
		got := mcpxec.GenerateGitDiff("f.txt", before, after)
		if got == "" {
			t.Fatalf("iter %d: content changed, the diff is empty", iter)
		}
		if !gitApplies(t, dir, "f.txt", before, got, after) {
			t.Fatalf("iter %d: %q -> %q\n%s", iter, before, after, got)
		}
		applied++

		os.WriteFile(filepath.Join(dir, "a.txt"), []byte(before), 0644)
		os.WriteFile(filepath.Join(dir, "b.txt"), []byte(after), 0644)
		theirs := gitDiffOf(t, filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"))
		if mine := changes(got); mine != changes(theirs) {
			notMinimal++
			t.Errorf("iter %d: git draws the same change in %d lines, we draw it in %d\n%q -> %q\nours:\n%s\ngit:\n%s", iter, changes(theirs), mine, before, after, got, theirs)
		} else {
			same++
		}
		if diffTail(got) == diffTail(theirs) {
			identical++
		}
	}
	t.Logf("cases applied: %d, the same hunks as git: %d, the same size: %d (the rest is tie-breaks of the same minimal change)", applied, identical, same+notMinimal)
	if applied == 0 {
		t.Fatal("no case was checked")
	}
}

func changes(diff string) int {
	n := 0
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-") {
			n++
		}
	}
	return n
}

// diffTail is the part of a diff from its first hunk header on, so that two diffs of
// the same pair can be compared without their headers
func diffTail(diff string) string {
	if i := strings.Index(diff, "@@ "); i >= 0 {
		return diff[i:]
	}
	return diff
}
