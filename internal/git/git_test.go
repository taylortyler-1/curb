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

func TestStagedAndChangedChanges(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	dir := t.TempDir()
	runGitCmd(t, dir, "init")
	t.Chdir(dir)

	writeTestFile(t, filepath.Join(dir, "a.go"), "package a\n\nfunc Alpha() string { return \"alpha-value-1\" }\n")
	writeTestFile(t, filepath.Join(dir, "b.go"), "package b\n")
	writeTestFile(t, filepath.Join(dir, "c.go"), "package c\n\nfunc Gamma() string { return \"gamma-value-unique-content\" }\n")
	runGitCmd(t, dir, "add", "a.go", "b.go", "c.go")

	// Before first commit (no HEAD).
	staged, err := StagedChanges()
	if err != nil {
		t.Fatalf("StagedChanges (no HEAD): %v", err)
	}
	wantInitial := []Change{
		{Path: "a.go", Status: StatusAdded},
		{Path: "b.go", Status: StatusAdded},
		{Path: "c.go", Status: StatusAdded},
	}
	if !reflect.DeepEqual(staged, wantInitial) {
		t.Fatalf("StagedChanges (no HEAD) = %+v, want %+v", staged, wantInitial)
	}

	changed, err := ChangedChanges()
	if err != nil {
		t.Fatalf("ChangedChanges (no HEAD): %v", err)
	}
	if !reflect.DeepEqual(changed, wantInitial) {
		t.Fatalf("ChangedChanges (no HEAD) = %+v, want %+v", changed, wantInitial)
	}

	runGitCmd(t, dir, "commit", "-m", "initial")

	// Stage modification, deletion, rename, and leave an untracked file with spaces.
	writeTestFile(t, filepath.Join(dir, "a.go"), "package a\n\nfunc Alpha() string { return \"alpha-value-2\" }\n")
	runGitCmd(t, dir, "add", "a.go")
	runGitCmd(t, dir, "rm", "b.go")
	runGitCmd(t, dir, "mv", "c.go", "c_renamed.go")
	writeTestFile(t, filepath.Join(dir, "new file.go"), "package d\n")

	staged, err = StagedChanges()
	if err != nil {
		t.Fatalf("StagedChanges (dirty): %v", err)
	}
	sort.Slice(staged, func(i, j int) bool { return staged[i].Path < staged[j].Path })
	wantStaged := []Change{
		{Path: "a.go", Status: StatusModified},
		{Path: "b.go", Status: StatusDeleted},
		{Path: "c_renamed.go", OldPath: "c.go", Status: StatusRenamed},
	}
	if !reflect.DeepEqual(staged, wantStaged) {
		t.Fatalf("StagedChanges (dirty) = %+v, want %+v", staged, wantStaged)
	}

	changed, err = ChangedChanges()
	if err != nil {
		t.Fatalf("ChangedChanges (dirty): %v", err)
	}
	sort.Slice(changed, func(i, j int) bool { return changed[i].Path < changed[j].Path })
	wantChanged := []Change{
		{Path: "a.go", Status: StatusModified},
		{Path: "b.go", Status: StatusDeleted},
		{Path: "c_renamed.go", OldPath: "c.go", Status: StatusRenamed},
		{Path: "new file.go", Status: StatusAdded},
	}
	if !reflect.DeepEqual(changed, wantChanged) {
		t.Fatalf("ChangedChanges (dirty) = %+v, want %+v", changed, wantChanged)
	}
}

func TestParseNameStatus(t *testing.T) {
	t.Run("handles all statuses including rename and copy", func(t *testing.T) {
		raw := strings.Join([]string{
			"A", "add.go",
			"M", "mod.go",
			"D", "del.go",
			"T", "type.go",
			"R092", "old name.go", "new name.go",
			"C100", "src.go", "copy.go",
			"",
		}, "\x00")
		got, err := parseNameStatus([]byte(raw))
		if err != nil {
			t.Fatalf("parseNameStatus: %v", err)
		}
		want := []Change{
			{Path: "add.go", Status: StatusAdded},
			{Path: "mod.go", Status: StatusModified},
			{Path: "del.go", Status: StatusDeleted},
			{Path: "type.go", Status: StatusModified},
			{OldPath: "old name.go", Path: "new name.go", Status: StatusRenamed},
			{OldPath: "src.go", Path: "copy.go", Status: StatusAdded},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("rejects malformed and unknown entries", func(t *testing.T) {
		for _, raw := range []string{"A", "R100\x00only_old.go", "Z\x00weird.go"} {
			if _, err := parseNameStatus([]byte(raw)); err == nil {
				t.Errorf("parseNameStatus(%q): expected error, got nil", raw)
			}
		}
	})
}
