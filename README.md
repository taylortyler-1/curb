# Curb

`curb` is a lightweight Go CLI that enforces executable architecture and
production guardrails directly in the repository (`curb.yaml`), shared
identically by human developers (pre-commit, CI) and coding agents
(`Stop` / `PostToolUse` hooks). Define your layer boundaries, required
files, and `fix_hint` instructions in `curb.yaml`. When `curb` finds a
violation, it prints a clear, agent-ready message (with an optional
`Fix:` hint) to `stderr` so an agent or CI check knows exactly what to
fix.

```text
> Agent edits internal/domain/user.go (adds `import "database/sql"`)

Stop hook: ./scripts/curb-stop-hook.sh (exit code 2)
internal/domain/user.go:4:2: [domain] forbidden import "database/sql"
  Fix: Keep transport and database details out of internal/domain. Move them to internal/handlers or internal/store.

> Agent moves SQL query to internal/store/user_store.go and retries

Stop hook: ./scripts/curb-stop-hook.sh (exit code 0)
```

## Why `curb`?

- **Deterministic hooks vs. `CLAUDE.md` drift:** Prose instructions in `CLAUDE.md` or system prompts get ignored, compacted away, or forgotten on long runs. `curb` enforces the same executable rules from `curb.yaml` across every agent hook, pre-commit check, and CI run—feeding actionable `Fix:` hints straight back when a boundary is crossed.
- **Complements, does not replace, existing tools:** Run alongside `golangci-lint`, `eslint`, `ruff`, `gitleaks`, `atlas`, and `go test`. Those tools own general correctness, style, and vulnerability scanning; `curb` owns fast, repo-specific architectural contracts, paved roads, diff invariants, and blast-radius controls with actionable `fix_hint`s and zero heavy type-checking so hooks stay instant.
- **Rails in the repo, not in a vendor:** Guardrails live in plain, version-controlled `curb.yaml` so teams and solo builders can ship deployable production apps on standard, portable stacks (Go today, expanding to TypeScript, Python, Postgres, and your own infra) without vendor lock-in to closed platforms.
- **Safe autonomy on large, critical codebases:** Gives maintainers deterministic boundaries—expanding toward blast-radius protection, incremental ratcheting, and auditable exceptions—so both humans and long-horizon agents can work safely at scale.

## Installation

### Homebrew (macOS & Linux)

```sh
brew install --cask taylortyler-1/tap/curb
```

### Prebuilt GitHub Release Binaries

Download the latest archive for macOS, Linux, or Windows from the [GitHub Releases](https://github.com/taylortyler-1/curb/releases) page, extract `curb`, and place it on your `PATH`.

### Zero-install via `go run`

Try `curb` without installing anything or touching `go.mod`:

```sh
go run github.com/taylortyler-1/curb@latest check
```

### Global Install via `go install`

```sh
go install github.com/taylortyler-1/curb@latest
```

### Project Tool Dependency (`go get -tool`, Go 1.24+)

Pin `curb` inside your Go module so every contributor and CI job uses the same version:

```sh
go get -tool github.com/taylortyler-1/curb@latest
go tool curb --help
```

## Quick Start with Your Agent

Paste this prompt into Claude Code, Antigravity, Cursor, or Codex to have it inspect your repo and set up an initial `curb.yaml`:

```text
Inspect this repository's Go package layout and existing boundaries (e.g. domain, handlers, store, services, features).
Run `curb init` (or `go run github.com/taylortyler-1/curb@latest init`) to scaffold `curb.yaml` and `scripts/curb-stop-hook.sh`,
then edit `curb.yaml` to enforce our real layer import boundaries (`forbid_imports` / `allow_imports`) and any consistent package file layouts (`require_files`), with clear `fix_hint` messages tailored to this repo.
Finish by running `curb validate` and `curb check` and showing me any violations you found.
```

## Commands

### `curb init`

Sets up curb in a repository in one step:

- Creates a starter `curb.yaml` if one does not already exist.
- Creates an executable Stop hook script at `scripts/curb-stop-hook.sh` (preferring `curb` on `PATH` and falling back to `go tool curb`, with no `jq` or `python3` dependency) if one does not already exist. For `claude-code`, the script invokes `curb check --changed --config curb.yaml --format claude-stop`; for `antigravity`, it speaks Antigravity's camelCase protojson Stop contract and invokes `curb check --changed --config curb.yaml --format antigravity-stop`.
- For `--platform antigravity`, also creates `.agents/hooks.json` wired to the generated Stop hook script if it does not already exist.
- Prints a copy-pasteable configuration snippet for the selected platform (e.g., Claude Code's `.claude/settings.json` or Antigravity's `.agents/hooks.json`).

Existing files are left alone unless you pass `--force`.

Flags:

- `--config` — Path for the starter config file (default: `curb.yaml`)
- `--platform` / `--agent` — Target coding agent or platform (`claude-code`, `antigravity`, `cursor`, `gemini`, `codex`, `pre-commit`, `ci`; default: `claude-code`). Tailors the generated hook script (output format, exit code, and stdin payload handling), scaffolds `.agents/hooks.json` for `antigravity`, and prints the setup snippet.
- `--script` — Path for the hook script (default: `scripts/curb-stop-hook.sh`, `.git/hooks/pre-commit` for `pre-commit`, or none for `ci`)
- `--force` — Overwrite existing files if they already exist (default: `false`)

### `curb check`

Reads your `curb.yaml` and runs all configured rules across your layers. `check` is also the default command, so running `curb` with no subcommand does the same thing.

What to expect:

- **No violations:** exits with code `0`. `--format text` prints nothing; JSON, SARIF, and hook formats print valid empty output (`violations: []`, `results: []`, or `{}`) to `stdout`.
- **Violations found:** `--format text` prints each violation (and its `Fix:` hint, if set) to `stderr` and exits with `--exit-code` (default `1`). `--format json` and `--format sarif` write structured output to `stdout` and exit with `--exit-code` (default `1`). `--format antigravity-stop` and `--format claude-stop` write hook decision JSON to `stdout` and exit `0` unless `--exit-code` is explicitly passed.
- **Config or rule error:** prints the error to `stderr` and exits with code `1`.

Flags:

- `--config` — Path to the configuration file (default: `curb.yaml`)
- `--format` — Output format: `text` (default), `json`, `sarif` (SARIF 2.1.0 for GitHub Code Scanning), `antigravity-stop` (`{}` or `{"decision":"continue","reason":"..."}`), or `claude-stop` (`{}` or `{"decision":"block","reason":"..."}`). All JSON formats escape strings inside `curb` without `jq` or `python3`.
- `--exit-code` — Exit code to return when violations are found (default: `1`; defaults to `0` for `antigravity-stop` and `claude-stop`; use `2` for exit-code-based hooks)
- `--files` — Comma-separated list of file paths to check instead of walking the entire repository
- `--staged` — Check only staged files (`git diff --cached`)
- `--changed` — Check changed files (staged, unstaged against `HEAD`, and untracked)

When `--files`, `--staged`, or `--changed` is passed, `curb` checks only the matching files (and for `require_files`, only the package directories containing them). If no files match, it exits `0` without walking the repo (still emitting empty valid JSON for structured/hook formats). If multiple filter flags are combined, their file lists are unioned.

### `curb validate`

Parses and validates your `curb.yaml` without running any repository checks. Validation also runs automatically on every `curb check`.

What it checks:

- Valid YAML syntax, exactly one document, no duplicate keys, and no unknown fields.
- Supported `version` (`1`).
- At least one layer, with required non-empty `name` and `path` and no duplicate layer names.
- Non-empty `forbid_imports` / `allow_imports` entries (and valid `allow_imports` patterns).
- Non-empty, syntactically valid `require_files` glob patterns.

What to expect:

- **Valid config:** prints `curb: <path> is valid (<n> layer(s))` to `stdout` and exits with code `0`.
- **Invalid or missing config:** prints all validation errors to `stderr` and exits with code `1`.

Flags:

- `--config` — Path to the configuration file (default: `curb.yaml`)

### `curb version`

Prints the installed `curb` version (and commit/build timestamp when available). Also accepts `--version` or `-version`.

## Pre-commit Hook

To block commits that violate your architecture rules while keeping checks fast, install a `.git/hooks/pre-commit` script using `--staged`:

```sh
#!/usr/bin/env sh
set -eu

if [ ! -f curb.yaml ]; then
  exit 0
fi

curb check --staged --config curb.yaml
```

Make it executable:

```sh
chmod +x .git/hooks/pre-commit
```

If you run `curb` via Go rather than an installed binary, replace the last line with `go tool curb check --staged --config curb.yaml` (or `go run . check --staged --config curb.yaml` inside this repo).

## GitHub Actions CI

Run `curb` in CI so pull requests are checked against the same `curb.yaml` rules as local hooks:

```yaml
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
```

If `curb` is pinned in `go.mod` via `go get -tool`, replace `go run github.com/taylortyler-1/curb@latest` with `go tool curb`.

## Rules

Each entry under `layers` in `curb.yaml` has a `name`, a `path`, an optional layer-level `fix_hint`, and one or more of the rules below. If a layer's `path` does not exist yet, curb skips it instead of failing.

Every rule supports two YAML forms:

- **Shorthand list** (inherits the layer's `fix_hint`)
- **Per-rule mapping** with rule-specific fields (`imports` for import rules, `files` for `require_files`, and an optional per-rule `fix_hint` that overrides the layer-level `fix_hint`)

### `forbid_imports`

Stops packages in a layer from importing packages they should not depend on.

- Walks `.go` files under the layer's `path`, skipping `*_test.go` files as well as subdirectories named `testdata`, `vendor`, or starting with `.` or `_`.
- Parses only the `import` block of each file (`go/parser` in imports-only mode), so it stays fast.
- Flags an import if it matches a forbidden entry directly (e.g., `net/http`), as a subpackage (e.g., `net/http/httptest`), or as a path segment inside a longer import path (e.g., `internal/rules` inside `github.com/you/app/internal/rules`).

Example output:

```text
internal/domain/user.go:4:2: [domain] forbidden import "database/sql"
  Fix: Keep transport and database details out of internal/domain. Move them to internal/handlers or internal/store.
```

### `allow_imports`

Restricts packages in a layer to an explicit allowlist of imports—useful when a denylist would keep growing.

- Walks `.go` files under the layer's `path`, skipping `*_test.go` files as well as subdirectories named `testdata`, `vendor`, or starting with `.` or `_`, using `go/parser` in imports-only mode.
- Matches exact import paths by default (e.g., `os` allows `os`, not `os/exec`). Append `/...` to allow a package and all of its subpackages (e.g., `github.com/you/app/internal/domain/...`). Unlike `forbid_imports`, it never does substring or path-segment matching.
- An explicit empty allowlist (`allow_imports: []` or `imports: []`) flags every import in the layer; omitting the rule (or setting it to `null`) disables it.
- Can be combined with `forbid_imports` on the same layer (for example, allow a package tree while forbidding a specific subpackage).

Example output:

```text
internal/domain/user.go:4:2: [domain] import "database/sql" is not in allow_imports
  Fix: Domain packages may only import approved stdlib and domain packages.
```

### `require_files`

Checks that every Go package directory under a layer contains the files you expect—great for enforcing directory layout guardrails (like requiring a `doc.go` or test file in every package).

- Accepts exact filenames (like `doc.go`) or glob patterns (like `*_test.go`).
- Does zero AST parsing—it only reads directory listings.
- Checks the layer's `path` itself if it contains `.go` files, plus any subdirectory that contains `.go` files.
- Skips directories with no `.go` files, as well as subdirectories named `testdata`, `vendor`, or starting with `.` or `_`.
- Only counts actual files (a subdirectory with a matching name does not satisfy the rule).
- Reports an error if a pattern is empty/invalid or if the layer's `path` points to a file instead of a directory.

Example output:

```text
internal/features/billing: [features] missing required file "*_test.go"
  Fix: Add doc.go and unit tests to every package under internal/features.
```

## Example `curb.yaml`

```yaml
version: 1
layers:
  - name: domain
    path: internal/domain
    forbid_imports:
      imports:
        - database/sql
        - net/http
      fix_hint: "Keep transport and database details out of internal/domain."
    allow_imports:
      imports:
        - context
        - errors
        - github.com/you/app/internal/domain/...
      fix_hint: "Domain packages may only import approved stdlib and domain packages."

  - name: features
    path: internal/features
    require_files:
      - doc.go
      - "*_test.go"
    fix_hint: "Add doc.go and unit tests to every package under internal/features."
```

## Development & Roadmap

- **Architecture & Package Boundaries:** See [ARCHITECTURE.md](ARCHITECTURE.md) and [`curb.yaml`](curb.yaml).
- **Contributor & Agent Workflow:** See [AGENTS.md](AGENTS.md).
- **Roadmap & Issue Tracking:** Planned work is tracked in [GitHub Milestones](https://github.com/taylortyler-1/curb/milestones), [GitHub Issues](https://github.com/taylortyler-1/curb/issues), and the [Curb Roadmap](https://github.com/users/taylortyler-1/projects/2) project board.

### Local Verification

Run the standardized `Makefile` targets (`make help` lists all targets):

```sh
# Fast local loop (curb self-check, go vet, golangci-lint, go test -race)
make check-fast

# Full CI-equivalent suite (adds govulncheck)
make check
```
