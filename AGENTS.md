# AGENTS.md

## Project Overview

`curb` is a lightweight Go CLI (`go 1.24` in `go.mod`) that enforces executable repository architecture rules (`curb.yaml`) identically across coding agent hooks, local pre-commit hooks, and CI. It checks Go import boundaries and required package files with fast, imports-only parsing and emits deterministic, agent-ready remediation hints (`Fix:`) to `stderr`.

## Source of Truth & Multi-Surface Workflow

- **GitHub is the single source of truth** for roadmap planning and tracking: all planned features live in GitHub Issues, SemVer Milestones, and the [Curb Roadmap](https://github.com/users/taylortyler-1/projects/2) GitHub Project board (`#2`). Do not create ad-hoc local roadmap or spec markdown files.
- **Starting a session:** Inspect active milestones, open issues, and the project board before selecting work:
  ```sh
  gh api repos/taylortyler-1/curb/milestones --jq '.[] | "\(.title): \(.open_issues) open — \(.description)"'
  gh issue list --state open --limit 100
  gh issue list --milestone v0.1.4
  gh project item-list 2 --owner taylortyler-1 --limit 100
  ```
- **Branch & PR discipline:** Work on focused branches scoped to a single issue or tightly coupled pair of issues. Include `Closes #<number>` in the PR description so merges automatically close issues, update milestone progress, move project board items, and populate release notes.
- **Keep living docs in sync:** Update [ARCHITECTURE.md](ARCHITECTURE.md) and [README.md](README.md) in the same PR whenever public CLI commands/flags, the `curb.yaml` schema, exit codes, or package boundaries change.

## Architecture & Package Boundaries

`curb` enforces its own package boundaries via [`curb.yaml`](curb.yaml) (see [ARCHITECTURE.md](ARCHITECTURE.md) for the full dependency diagram and schema details):

- **`.` (`main`)** — CLI entrypoint, flag parsing, subcommand dispatch (`check`, `init`, `validate`, `version`), and output formatting. Orchestrates `internal/*`.
- **`internal/config`** — YAML parsing (`go.yaml.in/yaml/v4`) and strict schema validation. Leaf package: only stdlib (`fmt`, `os`, `path`, `path/filepath`, `strings`) + `go.yaml.in/yaml/v4`; forbids `internal/lang`, `internal/rules`, `internal/scaffold`, and `os/exec`.
- **`internal/lang` & `internal/lang/golang`** — Pluggable language `Analyzer` interface, optional capability interfaces (`ModuleAnalyzer`, `CallAnalyzer`, `InitAnalyzer`, `StructTagAnalyzer`), and the stdlib Go implementation (`go/parser`, `go/ast`, `go.mod` parsing). Independent of `internal/config`, `internal/git`, `internal/rules`, `internal/scaffold`, and `os/exec`.
- **`internal/rules`** — Language-agnostic architecture rule evaluation (`forbid_imports`, `allow_imports`, `allow_internal_imports`, `require_files`). May import `internal/config`, `internal/lang/...`, and approved stdlib; forbids `internal/scaffold` and `os/exec`.
- **`internal/scaffold`** — Starter `curb.yaml`, platform-specific hook scripts, and setup snippets for `curb init`. Leaf package: stdlib only (`errors`, `fmt`, `os`, `path/filepath`, `slices`, `strings`); forbids `internal/config`, `internal/lang`, `internal/rules`, and `os/exec`.
- **`internal/git`** — Thin wrapper shelling out to `git` for `--staged` and `--changed` file lists. Leaf package: stdlib only (`fmt`, `os/exec`, `strings`); forbids `internal/config`, `internal/lang`, `internal/rules`, and `internal/scaffold`.
- **Tests required everywhere:** Every package directory (`.` and each `internal/*` package) must contain `*_test.go` unit tests.

## Non-Negotiable Invariants

- **Deterministic output & exit codes:** `0` for clean checks / help / version; `1` for config/runtime errors or default `curb check` violations; `2` for CLI usage/flag errors or hook violations when `--exit-code 2` is passed. Keep violation ordering deterministic.
- **Clean `stdout`/`stderr` separation:** Normal informational output (`init`, `validate`, `version`, `--help`) goes to `stdout`; violations and errors go to `stderr`. A clean `curb check` prints nothing.
- **Fast, static, minimal dependencies:** Default checks use `go/parser` in `ImportsOnly` mode (or directory listings for `require_files`) with zero full type-checking so agent hooks stay millisecond-fast. Keep `CGO_ENABLED=0` compatibility and avoid unnecessary third-party dependencies.
- **Idiomatic Go error handling:** Wrap errors with `%w`, handle all errors explicitly, and stay clean under `.golangci.yml` (including `errorlint`, `gocritic`, and `revive`).
- **Race-free tests:** All tests must pass under `go test -race ./...` without relying on ambient host state.

## Verification

Run the standard `Makefile` targets before opening or merging a PR:

- **Fast local check loop** (`curb` self-check, `go vet`, `golangci-lint`, `go test -race`):
  ```sh
  make check-fast
  ```
- **Full CI-equivalent suite** (adds `govulncheck`):
  ```sh
  make check
  ```

## Releases

Pushing a SemVer tag (`vX.Y.Z`) triggers [`.github/workflows/release.yml`](.github/workflows/release.yml):

1. Runs `go test -race ./...`, `go run . validate`, and `go run . check`.
2. Runs GoReleaser ([`.goreleaser.yaml`](.goreleaser.yaml)) to cross-compile `CGO_ENABLED=0` binaries for `darwin`, `linux`, and `windows` (`amd64` and `arm64`), package `.tar.gz`/`.zip` archives, generate SHA-256 `checksums.txt`, and publish the GitHub Release.
3. Triggers the `bump-formula.yml` workflow in `taylortyler-1/homebrew-tap` to update the Homebrew formula (`Formula/curb.rb`) for the new tag.
