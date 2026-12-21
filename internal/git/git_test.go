package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func runGitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestStagedAndChangedFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	dir := t.TempDir()
	runGitCmd(t, dir, "init")
	t.Chdir(dir)

	writeTestFile(t, filepath.Join(dir, "a.go"), "package a\n")
	writeTestFile(t, filepath.Join(dir, "b.go"), "package b\n")
	runGitCmd(t, dir, "add", "a.go", "b.go")

	// Before first commit (no HEAD).
	staged, err := StagedFiles()
	if err != nil {
		t.Fatalf("StagedFiles (no HEAD): %v", err)
	}
	sort.Strings(staged)
	if !reflect.DeepEqual(staged, []string{"a.go", "b.go"}) {
		t.Fatalf("StagedFiles (no HEAD) = %v, want [a.go b.go]", staged)
	}

	changed, err := ChangedFiles()
	if err != nil {
		t.Fatalf("ChangedFiles (no HEAD): %v", err)
	}
	sort.Strings(changed)
	if !reflect.DeepEqual(changed, []string{"a.go", "b.go"}) {
		t.Fatalf("ChangedFiles (no HEAD) = %v, want [a.go b.go]", changed)
	}

	runGitCmd(t, dir, "commit", "-m", "initial")

	// Clean working tree.
	staged, err = StagedFiles()
	if err != nil || len(staged) != 0 {
		t.Fatalf("StagedFiles (clean) = %v, %v", staged, err)
	}
	changed, err = ChangedFiles()
	if err != nil || len(changed) != 0 {
		t.Fatalf("ChangedFiles (clean) = %v, %v", changed, err)
	}

	// Stage modification + deletion, leave an untracked file.
	writeTestFile(t, filepath.Join(dir, "a.go"), "package a\n\nfunc X() {}\n")
	runGitCmd(t, dir, "add", "a.go")
	runGitCmd(t, dir, "rm", "b.go")
	writeTestFile(t, filepath.Join(dir, "new file.go"), "package c\n")

	staged, err = StagedFiles()
	if err != nil {
		t.Fatalf("StagedFiles (dirty): %v", err)
	}
	if !reflect.DeepEqual(staged, []string{"a.go"}) {
		t.Fatalf("StagedFiles (dirty) = %v, want [a.go]", staged)
	}

	changed, err = ChangedFiles()
	if err != nil {
		t.Fatalf("ChangedFiles (dirty): %v", err)
	}
	sort.Strings(changed)
	wantChanged := []string{"a.go", "new file.go"}
	if !reflect.DeepEqual(changed, wantChanged) {
		t.Fatalf("ChangedFiles (dirty) = %v, want %v", changed, wantChanged)
	}
}
