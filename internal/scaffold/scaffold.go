package scaffold

import (
	"errors"
	"os"
	"path/filepath"
)

const starterConfig = `version: 1
layers:
  - name: domain
    path: internal/domain
    forbid_imports:
      - database/sql
      - net/http
    fix_hint: "Keep transport and database details out of internal/domain. Move them to internal/handlers or internal/store."
`

const starterHookScript = `#!/usr/bin/env bash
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

func WriteConfig(path string, force bool) (created bool, err error) {
	return writeFile(path, []byte(starterConfig), 0644, force)
}

func WriteHookScript(path string, force bool) (created bool, err error) {
	return writeFile(path, []byte(starterHookScript), 0755, force)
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
