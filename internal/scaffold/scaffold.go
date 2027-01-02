package scaffold

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	DefaultPlatform           = "claude-code"
	antigravityHookConfigPath = ".agents/hooks.json"
)

var supportedPlatforms = []string{
	"claude-code",
	"antigravity",
	"cursor",
	"gemini",
	"codex",
	"pre-commit",
	"ci",
}

const starterConfig = `version: 1
layers:
  - name: domain
    path: internal/domain
    forbid_imports:
      - database/sql
      - net/http
    fix_hint: "Keep transport and database details out of internal/domain. Move them to internal/handlers or internal/store."
`

const claudeStopHookScript = `#!/usr/bin/env bash
set -euo pipefail

# Skip on Stop hook retries or when curb.yaml is absent.
input="$(cat)"
if grep -q '"stop_hook_active":[[:space:]]*true' <<< "$input" || [ ! -f curb.yaml ]; then
  printf '{}\n'
  exit 0
fi

if command -v curb >/dev/null 2>&1; then
  curb check --changed --config curb.yaml --format claude-stop
else
  go tool curb check --changed --config curb.yaml --format claude-stop
fi
`

const antigravityStopHookScript = `#!/usr/bin/env bash
set -euo pipefail

# Read Antigravity Stop hook JSON payload (camelCase protojson).
input="$(cat)"

# Skip on Stop hook retries or non-normal terminations (e.g. USER_CANCELED, ERROR).
if grep -qE '"continuationActive"[[:space:]]*:[[:space:]]*true' <<< "$input" || \
  ! grep -qE '"terminationReason"[[:space:]]*:[[:space:]]*"NO_TOOL_CALL"' <<< "$input"; then
  printf '{}\n'
  exit 0
fi

# Resolve repo root safely regardless of cwd (Antigravity runs hooks from .agents/).
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(git -C "$script_dir" rev-parse --show-toplevel 2>/dev/null || git rev-parse --show-toplevel 2>/dev/null || (cd -- "$script_dir/.." && pwd))"
cd "$repo_root"

# Skip when curb.yaml is absent.
if [ ! -f curb.yaml ]; then
  printf '{}\n'
  exit 0
fi

if command -v curb >/dev/null 2>&1; then
  curb check --changed --config curb.yaml --format antigravity-stop
else
  go tool curb check --changed --config curb.yaml --format antigravity-stop
fi
`

const stopHookScriptTemplate = `#!/usr/bin/env bash
set -euo pipefail

# Read stdin (hook payload) and avoid infinite loops if already inside a Stop hook retry.
input="$(cat)"
if grep -q '"stop_hook_active":[[:space:]]*true' <<< "$input"; then
  exit 0
fi

# Skip if curb.yaml isn't present.
if [ ! -f curb.yaml ]; then
  exit 0
fi

if command -v curb >/dev/null 2>&1; then
  curb check --changed --config curb.yaml --exit-code 2
else
  go tool curb check --changed --config curb.yaml --exit-code 2
fi
`

const cursorHookScript = `#!/usr/bin/env bash
set -euo pipefail

# Read stdin (Cursor stop hook JSON payload).
input="$(cat)"
# Skip when the generation was aborted or errored.
if grep -qE '"status":[[:space:]]*"(aborted|error)"' <<< "$input"; then
  exit 0
fi

# Skip if curb.yaml isn't present.
if [ ! -f curb.yaml ]; then
  exit 0
fi

if command -v curb >/dev/null 2>&1; then
  curb check --changed --config curb.yaml --exit-code 2
else
  go tool curb check --changed --config curb.yaml --exit-code 2
fi
`

const preCommitHookScript = `#!/usr/bin/env bash
set -euo pipefail

# Skip if curb.yaml isn't present.
if [ ! -f curb.yaml ]; then
  exit 0
fi

if command -v curb >/dev/null 2>&1; then
  curb check --staged --config curb.yaml --exit-code 1
else
  go tool curb check --staged --config curb.yaml --exit-code 1
fi
`

// SupportedPlatforms returns the list of valid platform names for curb init.
func SupportedPlatforms() []string {
	return slices.Clone(supportedPlatforms)
}

// NormalizePlatform validates and normalizes a platform/agent name.
// An empty string resolves to DefaultPlatform ("claude-code").
func NormalizePlatform(name string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return DefaultPlatform, nil
	}
	if slices.Contains(supportedPlatforms, normalized) {
		return normalized, nil
	}
	return "", fmt.Errorf("unsupported platform %q (valid: %s)", name, strings.Join(supportedPlatforms, ", "))
}

// DefaultScriptPath returns the default hook script path for a platform.
// It returns an empty string for platforms that do not use a local hook script (e.g. "ci").
func DefaultScriptPath(platform string) (string, error) {
	p, err := NormalizePlatform(platform)
	if err != nil {
		return "", err
	}
	switch p {
	case "pre-commit":
		return filepath.ToSlash(filepath.Join(".git", "hooks", "pre-commit")), nil
	case "ci":
		return "", nil
	default:
		return "scripts/curb-stop-hook.sh", nil
	}
}

// DefaultHookConfigPath returns the default platform hook config file path.
// It returns an empty string for platforms that do not scaffold a hook config file.
func DefaultHookConfigPath(platform string) (string, error) {
	p, err := NormalizePlatform(platform)
	if err != nil {
		return "", err
	}
	if p == "antigravity" {
		return antigravityHookConfigPath, nil
	}
	return "", nil
}

// HookScript returns the generated hook script contents for a platform.
// It returns an empty string for "ci".
func HookScript(platform string) (string, error) {
	p, err := NormalizePlatform(platform)
	if err != nil {
		return "", err
	}
	switch p {
	case "claude-code":
		return claudeStopHookScript, nil
	case "antigravity":
		return antigravityStopHookScript, nil
	case "gemini", "codex":
		return stopHookScriptTemplate, nil
	case "cursor":
		return cursorHookScript, nil
	case "pre-commit":
		return preCommitHookScript, nil
	case "ci":
		return "", nil
	default:
		return "", fmt.Errorf("unsupported platform %q", platform)
	}
}

// HookConfig returns the generated hook config file contents for a platform.
// It returns an empty string for platforms that do not scaffold a hook config file.
func HookConfig(platform, scriptPath string) (string, error) {
	return hookConfigForPath(antigravityHookConfigPath, platform, scriptPath)
}

func hookConfigForPath(configPath, platform, scriptPath string) (string, error) {
	p, err := NormalizePlatform(platform)
	if err != nil {
		return "", err
	}
	if p == "antigravity" {
		return antigravityHookConfig(configPath, scriptPath), nil
	}
	return "", nil
}

// SetupSnippet returns the copy-pasteable configuration instructions for a platform.
func SetupSnippet(platform, scriptPath string) (string, error) {
	p, err := NormalizePlatform(platform)
	if err != nil {
		return "", err
	}
	cmd := "./" + strings.TrimPrefix(filepath.ToSlash(scriptPath), "./")

	switch p {
	case "claude-code":
		return fmt.Sprintf(`
Next step: wire the Stop hook into your agent config.
The script emits Claude Code Stop hook JSON directly via --format claude-stop (no jq or python3 required).

Claude Code (.claude/settings.json):
{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": %q
          }
        ]
      }
    ]
  }
}
`, cmd), nil

	case "antigravity":
		return fmt.Sprintf(`
Next step: Antigravity automatically discovers Stop hooks from .agents/hooks.json.
The script emits Antigravity Stop hook JSON directly via --format antigravity-stop (no jq or python3 required).
If .agents/hooks.json already existed, add this entry to it:

Antigravity (.agents/hooks.json):
%s`, antigravityHookConfig(antigravityHookConfigPath, scriptPath)), nil

	case "cursor":
		return fmt.Sprintf(`
Next step: wire the stop hook into your agent config.
Note: Cursor's stop hook is observational; violations are reported to the Hooks output channel.

Cursor (.cursor/hooks.json):
{
  "version": 1,
  "hooks": {
    "stop": [
      {
        "command": %q,
        "timeout": 15
      }
    ]
  }
}
`, cmd), nil

	case "gemini":
		return fmt.Sprintf(`
Next step: wire the AfterAgent hook into your agent config.
The script keeps stdout empty and exits with code 2 on violations so stderr is returned to Gemini CLI.

Gemini CLI (.gemini/settings.json):
{
  "hooks": {
    "AfterAgent": [
      {
        "matcher": "*",
        "hooks": [
          {
            "name": "curb-check",
            "type": "command",
            "command": %q
          }
        ]
      }
    ]
  }
}
`, cmd), nil

	case "codex":
		return fmt.Sprintf(`
Next step: wire the Stop hook into your agent config (and trust it via /hooks in Codex CLI).
The script exits with code 2 on violations so stderr is fed back to Codex to continue the turn.

Codex CLI (.codex/hooks.json):
{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": %q,
            "timeout": 30
          }
        ]
      }
    ]
  }
}
`, cmd), nil

	case "pre-commit":
		return fmt.Sprintf(`
Next step: the pre-commit hook runs curb on staged files before each commit.
Verify it is executable:

  chmod +x %s
`, filepath.ToSlash(scriptPath)), nil

	case "ci":
		return `
Next step: add this workflow to .github/workflows/curb.yml:

name: curb

on:
  push:
    branches: [main]
  pull_request:

jobs:
  curb:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version-file: go.mod
      - name: Validate curb.yaml
        run: go run github.com/taylortyler-1/curb@latest validate
      - name: Run curb architecture checks
        run: go run github.com/taylortyler-1/curb@latest check
`, nil

	default:
		return "", fmt.Errorf("unsupported platform %q", platform)
	}
}

func WriteConfig(path string, force bool) (created bool, err error) {
	return writeFile(path, []byte(starterConfig), 0644, force)
}

func WriteHookScript(path string, force bool) (created bool, err error) {
	return WriteHookScriptForPlatform(path, DefaultPlatform, force)
}

func WriteHookScriptForPlatform(path, platform string, force bool) (created bool, err error) {
	script, err := HookScript(platform)
	if err != nil {
		return false, err
	}
	if script == "" {
		return false, nil
	}
	return writeFile(path, []byte(script), 0755, force)
}

// WriteHookConfigForPlatform writes a platform's hook configuration file (such as .agents/hooks.json).
func WriteHookConfigForPlatform(path, platform, scriptPath string, force bool) (created bool, err error) {
	cfg, err := hookConfigForPath(path, platform, scriptPath)
	if err != nil {
		return false, err
	}
	if cfg == "" {
		return false, nil
	}
	return writeFile(path, []byte(cfg), 0644, force)
}

func antigravityHookConfig(configPath, scriptPath string) string {
	cmd := antigravityHookCommand(configPath, scriptPath)
	return fmt.Sprintf(`{
  "curb": {
    "Stop": [
      {
        "type": "command",
        "command": %q,
        "timeout": 30
      }
    ]
  }
}
`, cmd)
}

func antigravityHookCommand(configPath, scriptPath string) string {
	if strings.TrimSpace(scriptPath) == "" {
		scriptPath = "scripts/curb-stop-hook.sh"
	}
	if filepath.IsAbs(scriptPath) {
		return filepath.ToSlash(scriptPath)
	}

	baseDir := filepath.Dir(configPath)
	if configPath == "" || filepath.IsAbs(configPath) {
		baseDir = filepath.Dir(antigravityHookConfigPath)
	}
	if rel, err := filepath.Rel(baseDir, scriptPath); err == nil {
		return formatRelativeCommand(rel)
	}
	return "./" + strings.TrimPrefix(filepath.ToSlash(scriptPath), "./")
}

func formatRelativeCommand(rel string) string {
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "./") {
		return rel
	}
	return "./" + rel
}

func writeFile(path string, content []byte, perm os.FileMode, force bool) (bool, error) {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return false, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}

	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return false, err
		}
	}

	if err := os.WriteFile(path, content, perm); err != nil {
		return false, err
	}
	if err := os.Chmod(path, perm); err != nil {
		return false, err
	}

	return true, nil
}
