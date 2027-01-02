package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestRunValidate(t *testing.T) {
	configsDir := filepath.Join("testdata", "configs")

	t.Run("valid fixture config", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join(configsDir, "valid.yaml")

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", stderr.String())
		}
		if !strings.Contains(stdout.String(), "is valid (2 layers)") {
			t.Fatalf("unexpected stdout: %q", stdout.String())
		}
	})

	t.Run("repository curb.yaml is valid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := "curb.yaml"

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "is valid (") {
			t.Fatalf("unexpected stdout: %q", stdout.String())
		}
	})

	t.Run("invalid fixture config returns error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join(configsDir, "invalid_missing_layer_fields.yaml")

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if stdout.Len() != 0 {
			t.Fatalf("expected empty stdout, got %q", stdout.String())
		}
		out := stderr.String()
		if !strings.Contains(out, "name is required") || !strings.Contains(out, "path is required") {
			t.Fatalf("unexpected stderr: %q", out)
		}
	})

	t.Run("missing config file returns error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join(t.TempDir(), "missing.yaml")

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "curb validate:") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})
}

func TestRunCheck(t *testing.T) {
	t.Run("valid fixture repo passes", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("testdata", "repos", "valid"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		var stdout, stderr bytes.Buffer
		code := runCheck([]string{"--config", "curb.yaml"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Fatalf("expected empty stdout, got %q", stdout.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", stderr.String())
		}
	})

	t.Run("violations fixture repo respects exit-code and prints hints", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("testdata", "repos", "violations"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		var stdout, stderr bytes.Buffer
		code := runCheck([]string{"--config", "curb.yaml", "--exit-code", "2"}, &stdout, &stderr)
		if code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		if stdout.Len() != 0 {
			t.Fatalf("expected empty stdout, got %q", stdout.String())
		}
		out := stderr.String()
		for _, want := range []string{
			`internal/domain/user.go:5:2: [domain] forbidden import "database/sql"`,
			`internal/domain/user.go:6:2: [domain] forbidden import "github.com/example/app/internal/store"`,
			`internal/domain/user.go:7:2: [domain] forbidden import "net/http/httptest"`,
			`internal/domain/user.go:6:2: [domain] import "github.com/example/app/internal/store" is not in allow_imports`,
			`internal/features/billing: [features] missing required file "doc.go"`,
			`internal/features/billing: [features] missing required file "*_test.go"`,
			"  Fix: Keep transport and database details out of internal/domain.",
			"  Fix: Domain packages may only import approved packages.",
			"  Fix: Add doc.go and unit tests to every feature package.",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("stderr missing %q\nfull output:\n%s", want, out)
			}
		}
	})

	t.Run("invalid config returns exit code 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join("testdata", "configs", "invalid_bad_version.yaml")

		code := runCheck([]string{"--config", path}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "unsupported version 2") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})
}

func TestRunCheckFormats(t *testing.T) {
	t.Run("rejects unknown format with exit code 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runCheck([]string{"--format", "xml"}, &stdout, &stderr)
		if code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		if stdout.Len() != 0 {
			t.Fatalf("expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), "unsupported format") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})

	t.Run("valid repo emits valid empty output for all formats", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("testdata", "repos", "valid"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		for _, format := range supportedFormats {
			t.Run(format, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				code := runCheck([]string{"--config", "curb.yaml", "--format", format}, &stdout, &stderr)
				if code != 0 {
					t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
				}
				if stderr.Len() != 0 {
					t.Fatalf("expected empty stderr, got %q", stderr.String())
				}
				if format == formatText {
					if stdout.Len() != 0 {
						t.Fatalf("expected empty stdout for text, got %q", stdout.String())
					}
					return
				}
				if !json.Valid(stdout.Bytes()) {
					t.Fatalf("%s emitted invalid JSON: %q", format, stdout.String())
				}
			})
		}
	})

	t.Run("empty --files emits valid empty JSON for structured and hook formats", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("testdata", "repos", "violations"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		for _, format := range []string{formatJSON, formatSARIF, formatAntigravityStop, formatClaudeStop} {
			var stdout, stderr bytes.Buffer
			code := runCheck([]string{"--config", "curb.yaml", "--files", "", "--format", format}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("%s: exit code = %d, want 0", format, code)
			}
			if !json.Valid(stdout.Bytes()) {
				t.Fatalf("%s: expected valid JSON, got %q", format, stdout.String())
			}
		}
	})

	t.Run("violations repo exit codes and streams by format", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("testdata", "repos", "violations"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		cases := []struct {
			args     []string
			wantCode int
			wantSub  string
			toStderr bool
		}{
			{args: []string{"--format", "text"}, wantCode: 1, wantSub: `forbidden import "database/sql"`, toStderr: true},
			{args: []string{"--format", "json"}, wantCode: 1, wantSub: `"rule": "forbid_imports"`},
			{args: []string{"--format", "sarif"}, wantCode: 1, wantSub: `"version": "2.1.0"`},
			{args: []string{"--format", "antigravity-stop"}, wantCode: 0, wantSub: `"decision":"continue"`},
			{args: []string{"--format", "claude-stop"}, wantCode: 0, wantSub: `"decision":"block"`},
			{args: []string{"--format", "antigravity-stop", "--exit-code", "2"}, wantCode: 2, wantSub: `"decision":"continue"`},
			{args: []string{"--format", "claude-stop", "--exit-code", "2"}, wantCode: 2, wantSub: `"decision":"block"`},
		}

		for _, tc := range cases {
			var stdout, stderr bytes.Buffer
			code := runCheck(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("runCheck(%v): exit code = %d, want %d (stderr: %q)", tc.args, code, tc.wantCode, stderr.String())
			}
			if tc.toStderr {
				if stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.wantSub) {
					t.Errorf("runCheck(%v): stdout=%q stderr=%q, want stderr containing %q", tc.args, stdout.String(), stderr.String(), tc.wantSub)
				}
				continue
			}
			if stderr.Len() != 0 || !strings.Contains(stdout.String(), tc.wantSub) {
				t.Errorf("runCheck(%v): stdout=%q stderr=%q, want stdout containing %q", tc.args, stdout.String(), stderr.String(), tc.wantSub)
			}
			if !json.Valid(stdout.Bytes()) {
				t.Errorf("runCheck(%v): stdout is not valid JSON: %q", tc.args, stdout.String())
			}
		}
	})
}

func TestRunCheckFilesFlag(t *testing.T) {
	repoDir, err := filepath.Abs(filepath.Join("testdata", "repos", "violations"))
	if err != nil {
		t.Fatalf("abs path: %v", err)
	}
	t.Chdir(repoDir)

	t.Run("clean file passes even when other files violate rules", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runCheck([]string{"--config", "curb.yaml", "--files", "internal/handlers/handler.go"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
	})

	t.Run("explicit empty --files exits 0 without walking repo", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runCheck([]string{"--config", "curb.yaml", "--files", ""}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
	})

	t.Run("comma-separated --files checks only specified files", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runCheck([]string{"--config", "curb.yaml", "--files", "internal/handlers/handler.go, internal/domain/user.go"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		out := stderr.String()
		if !strings.Contains(out, `internal/domain/user.go:5:2: [domain] forbidden import "database/sql"`) {
			t.Fatalf("expected domain violation, got:\n%s", out)
		}
		if strings.Contains(out, "internal/features/billing") {
			t.Fatalf("did not expect untouched features/billing violation, got:\n%s", out)
		}
	})
}

func runGit(t *testing.T, dir string, args ...string) {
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

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestRunCheckGitFlags(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	t.Chdir(dir)

	writeFile(t, filepath.Join(dir, "curb.yaml"), `version: 1
layers:
  - name: domain
    path: internal/domain
    forbid_imports:
      - database/sql
    fix_hint: "No SQL in domain."
`)
	writeFile(t, filepath.Join(dir, "internal/domain/clean.go"), "package domain\n")

	// Before first commit (no HEAD): staged violation should be caught by both --staged and --changed.
	writeFile(t, filepath.Join(dir, "internal/domain/staged_bad.go"), "package domain\n\nimport \"database/sql\"\n")
	runGit(t, dir, "add", "curb.yaml", "internal/domain/clean.go", "internal/domain/staged_bad.go")

	var stdout, stderr bytes.Buffer
	if code := runCheck([]string{"--staged"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "staged_bad.go") {
		t.Fatalf("--staged (no HEAD): code=%d stderr=%q", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runCheck([]string{"--changed"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "staged_bad.go") {
		t.Fatalf("--changed (no HEAD): code=%d stderr=%q", code, stderr.String())
	}

	// Commit baseline (including staged_bad.go so we verify untouched violating files are ignored).
	runGit(t, dir, "commit", "-m", "initial")

	// Clean working tree: both flags exit 0.
	stdout.Reset()
	stderr.Reset()
	if code := runCheck([]string{"--staged"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--staged clean: code=%d stderr=%q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCheck([]string{"--changed"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--changed clean: code=%d stderr=%q", code, stderr.String())
	}

	// Untracked violating file: --staged ignores it, --changed catches it.
	writeFile(t, filepath.Join(dir, "internal/domain/untracked_bad.go"), "package domain\n\nimport \"database/sql\"\n")
	stdout.Reset()
	stderr.Reset()
	if code := runCheck([]string{"--staged"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--staged should ignore untracked file: code=%d stderr=%q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCheck([]string{"--changed"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "untracked_bad.go") {
		t.Fatalf("--changed should catch untracked file: code=%d stderr=%q", code, stderr.String())
	}

	// Stage a clean edit and a deletion: --staged exits 0 and ignores untracked_bad.go and staged_bad.go.
	writeFile(t, filepath.Join(dir, "internal/domain/clean.go"), "package domain\n\nfunc OK() bool { return true }\n")
	runGit(t, dir, "add", "internal/domain/clean.go")
	runGit(t, dir, "rm", "internal/domain/staged_bad.go")

	stdout.Reset()
	stderr.Reset()
	if code := runCheck([]string{"--staged"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--staged clean+delete: code=%d stderr=%q", code, stderr.String())
	}
}

func TestVersionString(t *testing.T) {
	t.Run("prefers ldflags metadata when set", func(t *testing.T) {
		got := versionString("0.1.0", "abc1234", "2026-01-01T00:00:00Z", nil)
		want := "curb 0.1.0 (commit abc1234, built 2026-01-01T00:00:00Z)"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("falls back to build info for go install and go tool", func(t *testing.T) {
		readInfo := func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{
				Main: debug.Module{Version: "v0.1.0"},
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: "1234567890abcdef"},
					{Key: "vcs.time", Value: "2026-01-01T00:00:00Z"},
				},
			}, true
		}

		got := versionString("", "", "", readInfo)
		want := "curb v0.1.0 (commit 1234567, built 2026-01-01T00:00:00Z)"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("defaults to dev when no version info is available", func(t *testing.T) {
		readInfo := func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{
				Main: debug.Module{Version: "(devel)"},
			}, true
		}

		got := versionString("", "", "", readInfo)
		want := "curb dev"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestRunVersion(t *testing.T) {
	var stdout bytes.Buffer
	if code := runVersion(&stdout); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.HasPrefix(stdout.String(), "curb ") {
		t.Fatalf("unexpected version output: %q", stdout.String())
	}
}

func TestRunDispatch(t *testing.T) {
	for _, helpArg := range []string{"--help", "-h", "-help", "help"} {
		t.Run("top-level "+helpArg, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run([]string{helpArg}, &stdout, &stderr); code != 0 {
				t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Fatalf("expected empty stderr, got %q", stderr.String())
			}
			out := stdout.String()
			for _, cmd := range []string{"check", "init", "validate", "version"} {
				if !strings.Contains(out, cmd) {
					t.Errorf("usage missing command %q:\n%s", cmd, out)
				}
			}
		})
	}

	t.Run("help subcommand prints subcommand flags", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"help", "check"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if !strings.Contains(stderr.String(), "Usage of check:") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})

	t.Run("unknown command exits with code 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"vlaidate"}, &stdout, &stderr); code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		if !strings.Contains(stderr.String(), `unknown command "vlaidate"`) {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})

	t.Run("unexpected positional arguments rejected by subcommands", func(t *testing.T) {
		cases := [][]string{
			{"check", "extra"},
			{"validate", "extra"},
			{"init", "extra"},
			{"version", "extra"},
			{"--config", "curb.yaml", "extra"},
		}
		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr); code != 2 {
				t.Errorf("run(%v): exit code = %d, want 2", args, code)
			}
			if !strings.Contains(stderr.String(), "unexpected arguments") {
				t.Errorf("run(%v): unexpected stderr: %q", args, stderr.String())
			}
		}
	})

	t.Run("default check accepts top-level flags", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--config", "curb.yaml"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
	})
}

func TestRunInit(t *testing.T) {
	t.Run("defaults to claude-code", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if code := runInit(nil, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), ".claude/settings.json") {
			t.Fatalf("expected Claude Code snippet, got:\n%s", stdout.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "curb.yaml")); err != nil {
			t.Fatalf("expected curb.yaml to be created: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "scripts", "curb-stop-hook.sh")); err != nil {
			t.Fatalf("expected stop hook script to be created: %v", err)
		}
	})

	t.Run("supports --agent alias for cursor and codex", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--agent", "cursor"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), ".cursor/hooks.json") {
			t.Fatalf("expected Cursor snippet, got:\n%s", stdout.String())
		}
		data, err := os.ReadFile(filepath.Join(dir, "scripts", "curb-stop-hook.sh"))
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if !strings.Contains(string(data), "(aborted|error)") {
			t.Fatalf("expected Cursor script status check, got:\n%s", string(data))
		}
	})

	t.Run("pre-commit defaults script to .git/hooks/pre-commit", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--platform", "pre-commit"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		data, err := os.ReadFile(filepath.Join(dir, ".git", "hooks", "pre-commit"))
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if !strings.Contains(string(data), "--staged") || !strings.Contains(string(data), "--exit-code 1") {
			t.Fatalf("unexpected pre-commit script:\n%s", string(data))
		}
	})

	t.Run("ci skips hook script creation and prints workflow", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--platform", "ci"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "scripts", "curb-stop-hook.sh")); !os.IsNotExist(err) {
			t.Fatalf("expected no hook script for ci, got err=%v", err)
		}
		if !strings.Contains(stdout.String(), ".github/workflows/curb.yml") {
			t.Fatalf("expected CI workflow snippet, got:\n%s", stdout.String())
		}
	})

	t.Run("antigravity scaffolds curb.yaml, stop hook script, and .agents/hooks.json", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--platform", "antigravity"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", stderr.String())
		}

		out := stdout.String()
		for _, want := range []string{
			"curb: created curb.yaml",
			"curb: created scripts/curb-stop-hook.sh",
			"curb: created .agents/hooks.json",
			".agents/hooks.json",
			"--format antigravity-stop",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout missing %q:\n%s", want, out)
			}
		}

		scriptPath := filepath.Join(dir, "scripts", "curb-stop-hook.sh")
		info, err := os.Stat(scriptPath)
		if err != nil {
			t.Fatalf("expected stop hook script to be created: %v", err)
		}
		if info.Mode().Perm()&0100 == 0 {
			t.Fatalf("expected stop hook script to be executable, got mode %v", info.Mode().Perm())
		}
		scriptData, err := os.ReadFile(scriptPath)
		if err != nil {
			t.Fatalf("ReadFile script: %v", err)
		}
		if !strings.Contains(string(scriptData), "--format antigravity-stop") {
			t.Fatalf("unexpected antigravity script:\n%s", string(scriptData))
		}

		hooksData, err := os.ReadFile(filepath.Join(dir, ".agents", "hooks.json"))
		if err != nil {
			t.Fatalf("ReadFile .agents/hooks.json: %v", err)
		}
		if !json.Valid(hooksData) {
			t.Fatalf(".agents/hooks.json is not valid JSON:\n%s", string(hooksData))
		}
		if !strings.Contains(string(hooksData), `"command": "../scripts/curb-stop-hook.sh"`) {
			t.Fatalf("unexpected .agents/hooks.json:\n%s", string(hooksData))
		}
	})

	t.Run("antigravity init is idempotent and respects --force", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--platform", "antigravity"}, &stdout, &stderr); code != 0 {
			t.Fatalf("first init failed: code=%d stderr=%q", code, stderr.String())
		}

		customHooks := "{\"existing\":{}}\n"
		if err := os.WriteFile(filepath.Join(dir, ".agents", "hooks.json"), []byte(customHooks), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		stdout.Reset()
		stderr.Reset()
		if code := runInit([]string{"--platform", "antigravity"}, &stdout, &stderr); code != 0 {
			t.Fatalf("second init failed: code=%d stderr=%q", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{
			"curb: curb.yaml already exists, skipping",
			"curb: scripts/curb-stop-hook.sh already exists, skipping",
			"curb: .agents/hooks.json already exists, skipping",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("second init stdout missing %q:\n%s", want, out)
			}
		}
		gotHooks, err := os.ReadFile(filepath.Join(dir, ".agents", "hooks.json"))
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if string(gotHooks) != customHooks {
			t.Fatalf(".agents/hooks.json was overwritten without --force: got %q, want %q", string(gotHooks), customHooks)
		}

		stdout.Reset()
		stderr.Reset()
		if code := runInit([]string{"--platform", "antigravity", "--force"}, &stdout, &stderr); code != 0 {
			t.Fatalf("force init failed: code=%d stderr=%q", code, stderr.String())
		}
		gotHooks, err = os.ReadFile(filepath.Join(dir, ".agents", "hooks.json"))
		if err != nil {
			t.Fatalf("ReadFile after --force: %v", err)
		}
		if !strings.Contains(string(gotHooks), `"curb"`) {
			t.Fatalf("expected --force to overwrite .agents/hooks.json, got:\n%s", string(gotHooks))
		}
	})

	t.Run("antigravity respects custom --script path in .agents/hooks.json", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--platform", "antigravity", "--script", ".agents/hooks/curb-stop-hook.sh"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		hooksData, err := os.ReadFile(filepath.Join(dir, ".agents", "hooks.json"))
		if err != nil {
			t.Fatalf("ReadFile .agents/hooks.json: %v", err)
		}
		if !strings.Contains(string(hooksData), `"command": "./hooks/curb-stop-hook.sh"`) {
			t.Fatalf("unexpected custom script command in .agents/hooks.json:\n%s", string(hooksData))
		}
	})

	t.Run("rejects conflicting --platform and --agent", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--platform", "cursor", "--agent", "codex"}, &stdout, &stderr); code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		if !strings.Contains(stderr.String(), "disagree") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})

	t.Run("rejects unknown --platform", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := runInit([]string{"--platform", "invalid"}, &stdout, &stderr); code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		if !strings.Contains(stderr.String(), "unsupported platform") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})
}

func TestAntigravityStopHookEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	binDir := t.TempDir()
	binPath := filepath.Join(binDir, "curb")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build curb failed: %v\n%s", err, string(out))
	}

	repoDir := t.TempDir()
	runGit(t, repoDir, "init")
	t.Chdir(repoDir)

	var stdout, stderr bytes.Buffer
	if code := runInit([]string{"--platform", "antigravity"}, &stdout, &stderr); code != 0 {
		t.Fatalf("runInit failed: code=%d stderr=%q", code, stderr.String())
	}

	hooksBytes, err := os.ReadFile(filepath.Join(repoDir, ".agents", "hooks.json"))
	if err != nil {
		t.Fatalf("ReadFile .agents/hooks.json: %v", err)
	}
	var hooksCfg map[string]struct {
		Stop []struct {
			Command string `json:"command"`
		} `json:"Stop"`
	}
	if err := json.Unmarshal(hooksBytes, &hooksCfg); err != nil {
		t.Fatalf("Unmarshal .agents/hooks.json: %v", err)
	}
	hookCmd := hooksCfg["curb"].Stop[0].Command

	writeFile(t, filepath.Join(repoDir, "internal", "domain", "user.go"), "package domain\n\ntype User struct{}\n")
	runGit(t, repoDir, "add", "curb.yaml", "scripts/curb-stop-hook.sh", ".agents/hooks.json", "internal/domain/user.go")
	runGit(t, repoDir, "commit", "-m", "initial")

	runHook := func(t *testing.T, payload string) stopHookOutput {
		t.Helper()
		cmd := exec.Command("bash", "-c", hookCmd)
		// Antigravity executes hook commands with cwd set to the directory containing hooks.json.
		cmd.Dir = filepath.Join(repoDir, ".agents")
		cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		cmd.Stdin = strings.NewReader(payload)

		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("hook exited non-zero: %v\nstdout: %s\nstderr: %s", err, outBuf.String(), errBuf.String())
		}
		if errBuf.Len() != 0 {
			t.Fatalf("expected empty stderr from hook, got %q", errBuf.String())
		}
		var resp stopHookOutput
		if err := json.Unmarshal(outBuf.Bytes(), &resp); err != nil {
			t.Fatalf("hook emitted invalid JSON: %v\nstdout: %q", err, outBuf.String())
		}
		return resp
	}

	t.Run("clean working tree returns empty JSON", func(t *testing.T) {
		resp := runHook(t, `{"terminationReason":"NO_TOOL_CALL","continuationActive":false}`)
		if resp.Decision != "" || resp.Reason != "" {
			t.Fatalf("expected empty decision, got %+v", resp)
		}
	})

	// Introduce an architecture violation in a changed file.
	writeFile(t, filepath.Join(repoDir, "internal", "domain", "user.go"), "package domain\n\nimport _ \"database/sql\"\n")

	t.Run("normal completion with violation returns continue decision", func(t *testing.T) {
		for _, payload := range []string{
			`{"terminationReason":"NO_TOOL_CALL","continuationActive":false}`,
			`{"terminationReason": "NO_TOOL_CALL"}`,
		} {
			resp := runHook(t, payload)
			if resp.Decision != "continue" {
				t.Fatalf("payload %s: decision = %q, want continue (reason: %q)", payload, resp.Decision, resp.Reason)
			}
			if !strings.Contains(resp.Reason, `forbidden import "database/sql"`) || !strings.Contains(resp.Reason, "Fix:") {
				t.Fatalf("payload %s: unexpected reason:\n%s", payload, resp.Reason)
			}
		}
	})

	t.Run("continuationActive true skips re-checking to prevent loops", func(t *testing.T) {
		resp := runHook(t, `{"terminationReason":"NO_TOOL_CALL","continuationActive":true}`)
		if resp.Decision != "" || resp.Reason != "" {
			t.Fatalf("expected empty decision on continuation retry, got %+v", resp)
		}
	})

	t.Run("non-NO_TOOL_CALL termination reasons skip checking", func(t *testing.T) {
		for _, reason := range []string{"USER_CANCELED", "ERROR", "MAX_INVOCATIONS"} {
			resp := runHook(t, `{"terminationReason":"`+reason+`","continuationActive":false}`)
			if resp.Decision != "" || resp.Reason != "" {
				t.Fatalf("terminationReason %s: expected empty decision, got %+v", reason, resp)
			}
		}
	})

	t.Run("missing curb.yaml returns empty JSON", func(t *testing.T) {
		if err := os.Remove(filepath.Join(repoDir, "curb.yaml")); err != nil {
			t.Fatalf("Remove curb.yaml: %v", err)
		}
		resp := runHook(t, `{"terminationReason":"NO_TOOL_CALL","continuationActive":false}`)
		if resp.Decision != "" || resp.Reason != "" {
			t.Fatalf("expected empty decision when curb.yaml missing, got %+v", resp)
		}
	})
}

func TestRunCheckV020ImportFeatures(t *testing.T) {
	repoDir := t.TempDir()
	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repoDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	writeFile("go.mod", "module github.com/acme/accessible-mcp\n\ngo 1.24\n")
	writeFile("curb.yaml", `version: 1
ignore_tests: false
layers:
  - name: a11y
    path: internal/a11y
    ignore_tests: true
    forbid_imports:
      - net/http
      - github.com/chromedp/*
    allow_internal_imports:
      imports: []
      fix_hint: "Keep internal/a11y free of internal dependencies."
  - name: config
    path: internal/config
    allow_internal_imports:
      imports:
        - internal/a11y
      fix_hint: "internal/config may only import internal/a11y."
`)
	writeFile("internal/a11y/tree.go", `package a11y

import (
	"fmt"
	"github.com/chromedp/cdproto/dom"
)
`)
	writeFile("internal/a11y/tree_test.go", `package a11y

import "net/http/httptest"
`)
	writeFile("internal/config/config.go", `package config

import (
	"github.com/acme/accessible-mcp/internal/a11y"
	"github.com/acme/accessible-mcp/internal/httpapi"
)
`)
	writeFile("internal/config/config_test.go", `package config

import "github.com/acme/accessible-mcp/internal/httpapi"
`)

	t.Chdir(repoDir)

	var valOut, valErr bytes.Buffer
	if code := runValidate([]string{"--config", "curb.yaml"}, &valOut, &valErr); code != 0 {
		t.Fatalf("runValidate exit = %d, want 0 (stderr: %s)", code, valErr.String())
	}

	var stdout, stderr bytes.Buffer
	code := runCheck([]string{"--config", "curb.yaml", "--format", "json"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("runCheck exit = %d, want 1 (stderr: %s)", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr for json format, got %q", stderr.String())
	}

	var parsed jsonOutput
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout:\n%s", err, stdout.String())
	}
	if len(parsed.Violations) != 3 {
		t.Fatalf("expected 3 violations (cdproto/dom in a11y + httpapi in config.go & config_test.go), got %d: %+v", len(parsed.Violations), parsed.Violations)
	}
	if parsed.Violations[0].Rule != "forbid_imports" || parsed.Violations[0].Import != "github.com/chromedp/cdproto/dom" {
		t.Errorf("violation[0] = %+v", parsed.Violations[0])
	}
	if parsed.Violations[1].Rule != "allow_internal_imports" || parsed.Violations[1].File != "internal/config/config.go" || parsed.Violations[1].Import != "github.com/acme/accessible-mcp/internal/httpapi" {
		t.Errorf("violation[1] = %+v", parsed.Violations[1])
	}
	if parsed.Violations[2].Rule != "allow_internal_imports" || parsed.Violations[2].File != "internal/config/config_test.go" || parsed.Violations[2].Import != "github.com/acme/accessible-mcp/internal/httpapi" {
		t.Errorf("violation[2] = %+v", parsed.Violations[2])
	}
}
