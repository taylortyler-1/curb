package scaffold

import (
	"encoding/json"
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
			"printf '{}\\n'",
			"command -v curb >/dev/null 2>&1",
			"curb check --changed --config curb.yaml --format claude-stop",
			"go tool curb check --changed --config curb.yaml --format claude-stop",
		} {
			if !strings.Contains(content, want) {
				t.Errorf("hook script missing %q:\n%s", want, content)
			}
		}
		for _, forbidden := range []string{"git diff --name-only HEAD", "jq", "python3"} {
			if strings.Contains(content, forbidden) {
				t.Errorf("hook script should not contain %q:\n%s", forbidden, content)
			}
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
		if string(mustReadFile(t, path)) != claudeStopHookScript {
			t.Fatal("expected script contents to match claudeStopHookScript")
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

func TestNormalizePlatform(t *testing.T) {
	t.Run("defaults empty to claude-code", func(t *testing.T) {
		got, err := NormalizePlatform("  ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "claude-code" {
			t.Fatalf("got %q, want claude-code", got)
		}
	})

	t.Run("normalizes supported platforms case-insensitively", func(t *testing.T) {
		for _, want := range SupportedPlatforms() {
			got, err := NormalizePlatform(" " + strings.ToUpper(want) + " ")
			if err != nil {
				t.Errorf("NormalizePlatform(%q): %v", want, err)
			}
			if got != want {
				t.Errorf("NormalizePlatform(%q) = %q, want %q", want, got, want)
			}
		}
	})

	t.Run("rejects unknown platform", func(t *testing.T) {
		_, err := NormalizePlatform("unknown-agent")
		if err == nil {
			t.Fatal("expected error for unknown platform, got nil")
		}
		if !strings.Contains(err.Error(), "unsupported platform") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestPlatformScriptsAndSnippets(t *testing.T) {
	cases := []struct {
		platform      string
		wantScript    string
		wantNotScript string
		wantDefault   string
		wantSnippet   string
	}{
		{
			platform:    "claude-code",
			wantScript:  "--format claude-stop",
			wantDefault: "scripts/curb-stop-hook.sh",
			wantSnippet: ".claude/settings.json",
		},
		{
			platform:      "antigravity",
			wantScript:    "--format antigravity-stop",
			wantNotScript: "stop_hook_active",
			wantDefault:   "scripts/curb-stop-hook.sh",
			wantSnippet:   ".agents/hooks.json",
		},
		{
			platform:      "cursor",
			wantScript:    "(aborted|error)",
			wantNotScript: "stop_hook_active",
			wantDefault:   "scripts/curb-stop-hook.sh",
			wantSnippet:   ".cursor/hooks.json",
		},
		{
			platform:    "gemini",
			wantScript:  "stop_hook_active",
			wantDefault: "scripts/curb-stop-hook.sh",
			wantSnippet: ".gemini/settings.json",
		},
		{
			platform:    "codex",
			wantScript:  "stop_hook_active",
			wantDefault: "scripts/curb-stop-hook.sh",
			wantSnippet: ".codex/hooks.json",
		},
		{
			platform:      "pre-commit",
			wantScript:    "check --staged --config curb.yaml --exit-code 1",
			wantNotScript: "stop_hook_active",
			wantDefault:   ".git/hooks/pre-commit",
			wantSnippet:   "chmod +x",
		},
		{
			platform:    "ci",
			wantDefault: "",
			wantSnippet: ".github/workflows/curb.yml",
		},
	}

	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			defPath, err := DefaultScriptPath(tc.platform)
			if err != nil {
				t.Fatalf("DefaultScriptPath: %v", err)
			}
			if defPath != tc.wantDefault {
				t.Fatalf("DefaultScriptPath = %q, want %q", defPath, tc.wantDefault)
			}

			script, err := HookScript(tc.platform)
			if err != nil {
				t.Fatalf("HookScript: %v", err)
			}
			if tc.platform == "ci" {
				if script != "" {
					t.Fatalf("expected empty script for ci, got:\n%s", script)
				}
			} else {
				if !strings.Contains(script, tc.wantScript) {
					t.Errorf("script missing %q:\n%s", tc.wantScript, script)
				}
				if tc.wantNotScript != "" && strings.Contains(script, tc.wantNotScript) {
					t.Errorf("script should not contain %q:\n%s", tc.wantNotScript, script)
				}
				for _, dep := range []string{"jq", "python3"} {
					if strings.Contains(script, dep) {
						t.Errorf("script should not depend on %q:\n%s", dep, script)
					}
				}
			}

			snippet, err := SetupSnippet(tc.platform, defPath)
			if err != nil {
				t.Fatalf("SetupSnippet: %v", err)
			}
			if !strings.Contains(snippet, tc.wantSnippet) {
				t.Errorf("snippet missing %q:\n%s", tc.wantSnippet, snippet)
			}
		})
	}
}

func TestAntigravityHookScript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scripts", "curb-stop-hook.sh")

	created, err := WriteHookScriptForPlatform(path, "antigravity", false)
	if err != nil {
		t.Fatalf("WriteHookScriptForPlatform returned error: %v", err)
	}
	if !created {
		t.Fatal("expected created=true for new antigravity script")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm()&0100 == 0 {
		t.Fatalf("expected script to be executable, got mode %v", info.Mode().Perm())
	}

	content := string(mustReadFile(t, path))
	for _, want := range []string{
		"#!/usr/bin/env bash",
		"continuationActive",
		"terminationReason",
		"NO_TOOL_CALL",
		"BASH_SOURCE",
		"rev-parse --show-toplevel",
		"printf '{}\\n'",
		"command -v curb >/dev/null 2>&1",
		"curb check --changed --config curb.yaml --format antigravity-stop",
		"go tool curb check --changed --config curb.yaml --format antigravity-stop",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("antigravity hook script missing %q:\n%s", want, content)
		}
	}
	for _, forbidden := range []string{"jq", "python3", "stop_hook_active"} {
		if strings.Contains(content, forbidden) {
			t.Errorf("antigravity hook script should not contain %q:\n%s", forbidden, content)
		}
	}
}

func TestDefaultHookConfigPathAndHookConfig(t *testing.T) {
	t.Run("antigravity returns .agents/hooks.json and valid Stop hook JSON", func(t *testing.T) {
		gotPath, err := DefaultHookConfigPath("antigravity")
		if err != nil {
			t.Fatalf("DefaultHookConfigPath: %v", err)
		}
		if gotPath != ".agents/hooks.json" {
			t.Fatalf("DefaultHookConfigPath = %q, want .agents/hooks.json", gotPath)
		}

		cfg, err := HookConfig("antigravity", "scripts/curb-stop-hook.sh")
		if err != nil {
			t.Fatalf("HookConfig: %v", err)
		}

		var parsed map[string]struct {
			Stop []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"Stop"`
		}
		if err := json.Unmarshal([]byte(cfg), &parsed); err != nil {
			t.Fatalf("HookConfig produced invalid JSON: %v\n%s", err, cfg)
		}
		hook, ok := parsed["curb"]
		if !ok {
			t.Fatalf("expected top-level %q hook entry:\n%s", "curb", cfg)
		}
		if len(hook.Stop) != 1 {
			t.Fatalf("expected 1 Stop handler, got %d:\n%s", len(hook.Stop), cfg)
		}
		if hook.Stop[0].Type != "command" {
			t.Errorf("Stop[0].Type = %q, want command", hook.Stop[0].Type)
		}
		if hook.Stop[0].Command != "../scripts/curb-stop-hook.sh" {
			t.Errorf("Stop[0].Command = %q, want ../scripts/curb-stop-hook.sh", hook.Stop[0].Command)
		}
		if hook.Stop[0].Timeout != 30 {
			t.Errorf("Stop[0].Timeout = %d, want 30", hook.Stop[0].Timeout)
		}
	})

	t.Run("other platforms do not scaffold hook config files", func(t *testing.T) {
		for _, platform := range []string{"claude-code", "cursor", "gemini", "codex", "pre-commit", "ci"} {
			gotPath, err := DefaultHookConfigPath(platform)
			if err != nil {
				t.Fatalf("DefaultHookConfigPath(%q): %v", platform, err)
			}
			if gotPath != "" {
				t.Errorf("DefaultHookConfigPath(%q) = %q, want empty", platform, gotPath)
			}

			cfg, err := HookConfig(platform, "scripts/curb-stop-hook.sh")
			if err != nil {
				t.Fatalf("HookConfig(%q): %v", platform, err)
			}
			if cfg != "" {
				t.Errorf("HookConfig(%q) = %q, want empty", platform, cfg)
			}
		}
	})

	t.Run("rejects unknown platform", func(t *testing.T) {
		if _, err := DefaultHookConfigPath("unknown"); err == nil {
			t.Fatal("expected error from DefaultHookConfigPath for unknown platform")
		}
		if _, err := HookConfig("unknown", "scripts/curb-stop-hook.sh"); err == nil {
			t.Fatal("expected error from HookConfig for unknown platform")
		}
	})
}

func TestWriteHookConfigForPlatform(t *testing.T) {
	t.Run("creates .agents/hooks.json with relative command and parent directory", func(t *testing.T) {
		dir := t.TempDir()
		cfgPath := filepath.Join(dir, ".agents", "hooks.json")

		created, err := WriteHookConfigForPlatform(cfgPath, "antigravity", "scripts/curb-stop-hook.sh", false)
		if err != nil {
			t.Fatalf("WriteHookConfigForPlatform: %v", err)
		}
		if !created {
			t.Fatal("expected created=true for new hooks.json")
		}

		data := mustReadFile(t, cfgPath)
		if !json.Valid(data) {
			t.Fatalf("generated hooks.json is not valid JSON:\n%s", string(data))
		}
		if !strings.Contains(string(data), `"command": "../scripts/curb-stop-hook.sh"`) {
			t.Fatalf("unexpected command in hooks.json:\n%s", string(data))
		}
	})

	t.Run("resolves custom script paths relative to .agents", func(t *testing.T) {
		cases := []struct {
			name       string
			scriptPath string
			wantCmd    string
		}{
			{
				name:       "inside .agents",
				scriptPath: ".agents/hooks/curb-stop-hook.sh",
				wantCmd:    "./hooks/curb-stop-hook.sh",
			},
			{
				name:       "custom repo subdirectory",
				scriptPath: "tools/curb-stop.sh",
				wantCmd:    "../tools/curb-stop.sh",
			},
			{
				name:       "absolute script path",
				scriptPath: "/usr/local/bin/curb-stop-hook.sh",
				wantCmd:    "/usr/local/bin/curb-stop-hook.sh",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cfgPath := filepath.Join(t.TempDir(), ".agents", "hooks.json")
				created, err := WriteHookConfigForPlatform(cfgPath, "antigravity", tc.scriptPath, false)
				if err != nil {
					t.Fatalf("WriteHookConfigForPlatform: %v", err)
				}
				if !created {
					t.Fatal("expected created=true")
				}
				data := string(mustReadFile(t, cfgPath))
				want := `"command": "` + tc.wantCmd + `"`
				if !strings.Contains(data, want) {
					t.Fatalf("hooks.json missing %s:\n%s", want, data)
				}
			})
		}
	})

	t.Run("is idempotent when force is false and overwrites when force is true", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), ".agents", "hooks.json")
		existing := "{\"custom\":{}}\n"
		if err := os.MkdirAll(filepath.Dir(cfgPath), 0755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(cfgPath, []byte(existing), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		created, err := WriteHookConfigForPlatform(cfgPath, "antigravity", "scripts/curb-stop-hook.sh", false)
		if err != nil {
			t.Fatalf("WriteHookConfigForPlatform(force=false): %v", err)
		}
		if created {
			t.Fatal("expected created=false when hooks.json exists and force=false")
		}
		if got := string(mustReadFile(t, cfgPath)); got != existing {
			t.Fatalf("existing hooks.json was modified: got %q, want %q", got, existing)
		}

		created, err = WriteHookConfigForPlatform(cfgPath, "antigravity", "scripts/curb-stop-hook.sh", true)
		if err != nil {
			t.Fatalf("WriteHookConfigForPlatform(force=true): %v", err)
		}
		if !created {
			t.Fatal("expected created=true when force=true")
		}
		if got := string(mustReadFile(t, cfgPath)); !strings.Contains(got, `"curb"`) {
			t.Fatalf("expected overwritten hooks.json to contain curb hook, got:\n%s", got)
		}
	})

	t.Run("skips platforms without a hook config file", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), ".agents", "hooks.json")
		created, err := WriteHookConfigForPlatform(cfgPath, "claude-code", "scripts/curb-stop-hook.sh", false)
		if err != nil {
			t.Fatalf("WriteHookConfigForPlatform: %v", err)
		}
		if created {
			t.Fatal("expected created=false for claude-code")
		}
		if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
			t.Fatalf("expected no file written for claude-code, got err=%v", err)
		}
	})

	t.Run("returns error for invalid platform or blocked parent directory", func(t *testing.T) {
		if _, err := WriteHookConfigForPlatform(filepath.Join(t.TempDir(), "hooks.json"), "invalid", "scripts/curb-stop-hook.sh", false); err == nil {
			t.Fatal("expected error for invalid platform")
		}

		blocker := filepath.Join(t.TempDir(), ".agents")
		if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		if _, err := WriteHookConfigForPlatform(filepath.Join(blocker, "hooks.json"), "antigravity", "scripts/curb-stop-hook.sh", false); err == nil {
			t.Fatal("expected error when parent path is a file")
		}
	})
}
