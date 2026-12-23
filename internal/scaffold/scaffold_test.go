package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteConfig(t *testing.T) {
	t.Run("creates starter config and parent directories", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nested", "curb.yaml")

		created, err := WriteConfig(path, false)
		if err != nil {
			t.Fatalf("WriteConfig returned error: %v", err)
		}
		if !created {
			t.Fatal("expected created=true for new file")
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		content := string(data)
		for _, want := range []string{"version: 1", "layers:", "forbid_imports:", "fix_hint:"} {
			if !strings.Contains(content, want) {
				t.Errorf("starter config missing %q:\n%s", want, content)
			}
		}
	})

	t.Run("skips existing file when force is false", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "curb.yaml")
		existing := "version: 1\n# custom\n"
		if err := os.WriteFile(path, []byte(existing), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		created, err := WriteConfig(path, false)
		if err != nil {
			t.Fatalf("WriteConfig returned error: %v", err)
		}
		if created {
			t.Fatal("expected created=false when file exists and force=false")
		}

		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if string(got) != existing {
			t.Fatalf("file was modified: got %q, want %q", string(got), existing)
		}
	})

	t.Run("overwrites existing file when force is true", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "curb.yaml")
		if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		created, err := WriteConfig(path, true)
		if err != nil {
			t.Fatalf("WriteConfig returned error: %v", err)
		}
		if !created {
			t.Fatal("expected created=true when force=true")
		}

		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if string(got) != starterConfig {
			t.Fatalf("unexpected content after overwrite:\n%s", string(got))
		}
	})
}

func TestWriteHookScript(t *testing.T) {
	t.Run("creates executable hook script and parent directories", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "scripts", "curb-stop-hook.sh")

		created, err := WriteHookScript(path, false)
		if err != nil {
			t.Fatalf("WriteHookScript returned error: %v", err)
		}
		if !created {
			t.Fatal("expected created=true for new script")
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if info.Mode().Perm()&0100 == 0 {
			t.Fatalf("expected script to be executable, got mode %v", info.Mode().Perm())
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		content := string(data)
		for _, want := range []string{
			"#!/usr/bin/env bash",
			"stop_hook_active",
			"command -v curb >/dev/null 2>&1",
			"curb check --changed --config curb.yaml --exit-code 2",
			"go tool curb check --changed --config curb.yaml --exit-code 2",
		} {
			if !strings.Contains(content, want) {
				t.Errorf("hook script missing %q:\n%s", want, content)
			}
		}
		if strings.Contains(content, "git diff --name-only HEAD") {
			t.Errorf("hook script should delegate change detection to curb --changed instead of git diff:\n%s", content)
		}
	})

	t.Run("skips existing script when force is false", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "curb-stop-hook.sh")
		existing := "#!/usr/bin/env bash\nexit 0\n"
		if err := os.WriteFile(path, []byte(existing), 0755); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		created, err := WriteHookScript(path, false)
		if err != nil {
			t.Fatalf("WriteHookScript returned error: %v", err)
		}
		if created {
			t.Fatal("expected created=false when script exists and force=false")
		}

		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if string(got) != existing {
			t.Fatalf("script was modified: got %q, want %q", string(got), existing)
		}
	})

	t.Run("overwrites existing script when force is true", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "curb-stop-hook.sh")
		if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		created, err := WriteHookScript(path, true)
		if err != nil {
			t.Fatalf("WriteHookScript returned error: %v", err)
		}
		if !created {
			t.Fatal("expected created=true when force=true")
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if string(mustReadFile(t, path)) != starterHookScript {
			t.Fatal("expected script contents to match starterHookScript")
		}
		if info.Mode().Perm()&0100 == 0 {
			t.Fatalf("expected overwritten script to remain executable, got %v", info.Mode().Perm())
		}
	})

	t.Run("returns error when parent path is a file", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		if _, err := WriteHookScript(filepath.Join(blocker, "hook.sh"), false); err == nil {
			t.Fatal("expected error when parent path is a file, got nil")
		}
	})
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile %s: %v", path, err)
	}
	return data
}
