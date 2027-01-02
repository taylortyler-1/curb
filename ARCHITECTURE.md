# Architecture

## System Overview

`curb` enforces executable architecture rules defined in `curb.yaml` so human developers (pre-commit, CI) and AI coding agents (`Stop` / `PostToolUse` hooks) share one deterministic contract. It complements general-purpose linters (`golangci-lint`, `eslint`, `ruff`) by owning fast, repo-specific architectural boundaries, required package layouts, and actionable `fix_hint` remediation messages.

At runtime, `curb check` follows a linear, stateless pipeline:

1. **CLI dispatch (`main.go`)**: Parses subcommand and flags (`check` is the default command).
2. **Config loading & validation (`internal/config`)**: Parses `curb.yaml` with strict YAML v4 decoding (`yaml.WithKnownFields()`) and collects all schema validation errors up front.
3. **Optional change filtering (`internal/git`)**: When `--staged`, `--changed`, or `--files` is supplied, builds structured change records (`Path`, `OldPath`, `Status`: `added`/`modified`/`deleted`/`renamed`) and/or explicit file paths relative to the working directory so hooks avoid walking untouched files.
4. **Rule evaluation (`internal/rules` + `internal/lang`)**: Initializes a language analyzer once per run (defaulting to `internal/lang/golang`, which reads `go.mod` once when present) and runs `rules.Run(cfg, opts)` in a single pass. `internal/rules` stays language-agnostic and delegates source discovery (`IsSourceFile`), test detection (`IsTestFile`), build-ignored directory skipping (`SkipDirs`), module path lookup (`ModuleAnalyzer`), and imports-only parsing (`ParseImports`) to `internal/lang`. Parsed imports are cached per touched file so `forbid_imports`, `allow_imports`, and `allow_internal_imports` parse each source file at most once, honoring global and per-layer `ignore_tests` (default `true`). File-layout rules (`require_files`) stay decoupled and run via plain directory listings (zero AST parsing), and deleted diff entries are skipped by import/layout rules while remaining visible for future diff-aware guards. Every rule emits uniform, self-describing `Violation` records (`Scope`, `Rule`, `Subject`, `Message`, `File`, `Line`, `Col`, `FixHint`, optional `Example`).
5. **Reporting & exit (`main.go`, `format.go`)**: Emits deterministic violations in the requested `--format` (`text` to `stderr`, or `json`, `sarif`, `antigravity-stop`, `claude-stop` to `stdout`) and exits with `0` (clean, or hook JSON formats by default), `--exit-code` (violations found), `1` (config/runtime error), or `2` (CLI usage error).

Separately, `curb init` uses `internal/scaffold` to write a starter `curb.yaml`, generate a platform-specific hook script (plus platform hook config files such as `.agents/hooks.json` for `antigravity`), and print the matching setup snippet to `stdout`.

## Package Layout & Boundaries

`curb` enforces its own boundaries via [`curb.yaml`](curb.yaml).

| Package | Responsibility | Allowed Internal Imports | Forbidden Dependencies |
| --- | --- | --- | --- |
| `.` (`main`) | CLI parsing, subcommand orchestration, violation formatting, version metadata | `internal/config`, `internal/git`, `internal/rules`, `internal/scaffold` | — |
| `internal/config` | `curb.yaml` schema types, custom YAML unmarshaling, validation (including `allow_internal_imports`, `ignore_tests`, extensible `guards:`, and optional rule metadata) | *(none — leaf)* | `internal/lang`, `internal/rules`, `internal/scaffold`, `os/exec` |
| `internal/lang` | Pluggable language `Analyzer` interface, optional capability interfaces (`ModuleAnalyzer`, `CallAnalyzer`, `InitAnalyzer`, `StructTagAnalyzer`), and shared skip-dir/module helpers | *(none — leaf)* | `internal/config`, `internal/git`, `internal/rules`, `internal/scaffold`, `os/exec` |
| `internal/lang/golang` | Go `Analyzer` + `ModuleAnalyzer` implementation using stdlib `go/parser`, `go/ast`, and per-repo `go.mod` parsing | `internal/lang` | `internal/config`, `internal/git`, `internal/rules`, `internal/scaffold`, `os/exec` |
| `internal/rules` | Language-agnostic `rules.Run` engine, uniform `Violation` model, `forbid_imports`, `allow_imports`, `allow_internal_imports`, `require_files`, single-parse import cache, file/change scoping | `internal/config`, `internal/lang/...` | `internal/scaffold`, `os/exec` |
| `internal/scaffold` | Starter `curb.yaml`, platform hook scripts, hook config files, and setup snippets for `curb init` | *(none — leaf)* | `internal/config`, `internal/lang`, `internal/rules`, `os/exec` |
| `internal/git` | `git` subprocess helpers for `--staged`/`--changed` file lists and structured `Change` records (`added`/`modified`/`deleted`/`renamed`) | *(none — leaf)* | `internal/config`, `internal/lang`, `internal/rules`, `internal/scaffold` |

Every package directory (including `.`) is required by `curb.yaml` to contain unit tests (`*_test.go`).

```mermaid
flowchart TD
    main["main (.)"]
    config["internal/config"]
    lang["internal/lang"]
    golang["internal/lang/golang"]
    rules["internal/rules"]
    scaffold["internal/scaffold"]
    git["internal/git"]

    main --> config
    main --> rules
    main --> scaffold
    main --> git
    rules --> config
    rules --> lang
    rules --> golang
    golang --> lang
```

## CLI Surface, Config Schema & Exit Codes

### Commands & Flags

| Command | Description | Flags (defaults) |
| --- | --- | --- |
| `curb check` *(default)* | Run all configured rules in `curb.yaml` | `--config` (`curb.yaml`), `--format` (`text`; valid: `text`, `json`, `sarif`, `antigravity-stop`, `claude-stop`), `--exit-code` (`1`; defaults to `0` for hook JSON formats), `--files` (`""`), `--staged` (`false`), `--changed` (`false`) |
| `curb init` | Scaffold `curb.yaml`, platform hook script/config, and setup snippet | `--config` (`curb.yaml`), `--platform` / `--agent` (`claude-code`; valid: `claude-code`, `antigravity`, `cursor`, `gemini`, `codex`, `pre-commit`, `ci`), `--script` (platform default), `--force` (`false`) |
| `curb validate` | Parse and validate `curb.yaml` without running repo checks | `--config` (`curb.yaml`) |
| `curb version` | Print version, commit, and build timestamp (`--version`, `-version`) | *(none)* |
| `curb help [command]` | Print top-level or command-specific usage (`-h`, `--help`) | *(none)* |

### `curb.yaml` Schema (`version: 1`)

Strict YAML decoding rejects unknown keys, duplicate keys, or multiple YAML documents. The `version: 1` schema reserves optional metadata fields (`example`, `severity`, `stage`, `waiver`) and a top-level `guards:` section for future guard, waiver, baseline, and staged-hook features.

```yaml
version: 1
ignore_tests: true                # Optional global default (true when unset); set false to check test files
layers:
  - name: domain                  # Required, unique across layers
    path: internal/domain         # Required; skipped if directory does not exist yet
    ignore_tests: true            # Optional per-layer override of global ignore_tests
    fix_hint: "..."               # Optional layer-level remediation hint
    example: "..."                # Optional golden-path reference file pointer
    severity: error               # Optional: error | warn | audit
    stage: edit                   # Optional: edit | stop | ci | deploy
    waiver: forbidden             # Optional: forbidden | require_reason | audit
    forbid_imports:               # Shorthand list OR { imports: [...], fix_hint, example, severity, stage, waiver }
      - database/sql
      - net/http
      - github.com/chromedp/*     # Supports go.mod-relative paths, /* subpackage wildcards, /..., and globs
    allow_imports:                # Shorthand list OR { imports: [...], fix_hint, example, severity, stage, waiver }
      imports:                    # Exact match by default; /* matches subpackages, /... matches package + subpackages
        - context
        - internal/domain/...     # Module-relative path resolved via go.mod
      fix_hint: "..."             # Optional per-rule override
    allow_internal_imports:       # Default-deny allowlist scoped to module-internal imports (from go.mod)
      imports:
        - internal/domain/...
      fix_hint: "..."             # Optional per-rule override
    require_files:                # Shorthand list OR { files: [...], fix_hint, example, severity, stage, waiver }
      - doc.go
      - "*_test.go"
# guards:                         # Reserved for future language-agnostic diff/content rules
#   - name: protect-migrations
#     fix_hint: "..."
```

Rule semantics:
- **Test-file scoping (`ignore_tests`)**: Defaults to `true` when unset (skipping `*_test.go` / `Analyzer.IsTestFile`). Set `ignore_tests: false` globally or per layer to include test files in import checks; per-layer `ignore_tests` overrides the global setting.
- **Module-relative paths & wildcards**: When `go.mod` is present, relative patterns such as `internal/domain`, `./internal/domain`, `.`, `internal/*`, and `internal/domain/...` resolve against the module path across `forbid_imports`, `allow_imports`, and `allow_internal_imports`. Trailing `/*` matches all subpackages under a prefix (e.g., `github.com/chromedp/*` matches `chromedp`, `cdproto`, and `cdproto/dom`), `/...` matches the package and all subpackages, and general `*` globs use `path.Match`.
- **`forbid_imports`**: Matches an import directly, as a subpackage prefix, via wildcards (`/*`, `/...`, globs), or as a path segment inside a longer import path. Skips directories returned by `Analyzer.SkipDirs()` (`testdata`, `vendor`, `.*`, `_*` for Go).
- **`allow_imports`**: Explicit allowlist with exact, module-relative, `/*`, `/...`, and glob matching; never performs arbitrary substring or path-segment matching. An explicit empty list (`[]`) rejects all imports; omitting it (or `null`) disables the rule.
- **`allow_internal_imports`**: Default-deny allowlist applied only to module-internal imports resolved from `go.mod`, leaving stdlib and third-party imports separate. An explicit empty list (`[]`) forbids all internal imports; requires a module path (e.g., `go.mod`).
- **`require_files`**: Checks every source package directory under `path` (directories containing at least one file matched by `Analyzer.IsSourceFile`) for matching regular files via `filepath.Match`, with zero AST parsing.

### Exit Codes & Streams

| Exit Code | Meaning | Stream |
| --- | --- | --- |
| `0` | Success (no violations, valid config, help, version, empty filtered file set, or violations emitted via `--format antigravity-stop` / `claude-stop` without explicit `--exit-code`) | `stdout` (silent on clean `curb check --format text`; valid empty JSON/SARIF/`{}` for structured/hook formats) |
| `1` | Default `curb check` violations found (`text`, `json`, `sarif`), or config/git/I/O runtime error | `stderr` (`text` violations & errors) / `stdout` (`json`, `sarif`) |
| `2` | Unknown command, invalid flags (including unknown `--format`), unexpected positional args, or `curb check --exit-code 2` violations (for exit-code-based agent hooks) | `stderr` (errors & `text`) / `stdout` (JSON/SARIF/hook formats) |
| `<N>` | Custom `--exit-code <N>` returned by `curb check` when violations are found | `stderr` (`text`) / `stdout` (`json`, `sarif`, `antigravity-stop`, `claude-stop`) |

## Explicit Non-Goals

- **Not a general-purpose linter or formatter:** `curb` does not duplicate `golangci-lint`, `gofmt`, `eslint`, `ruff`, or secret scanners. It focuses on repo-specific architectural contracts and agent-actionable `fix_hint`s.
- **No slow full type-checking on default hooks:** Default `curb check` rules rely on imports-only parsing and filesystem checks so agent edit/stop hooks stay sub-50ms. Any future type-aware checks will remain strictly opt-in (e.g., behind `--deep` / CI).
- **No daemon, SaaS, or vendor lock-in:** `curb` ships as a single static `CGO_ENABLED=0` binary that reads plain, version-controlled `curb.yaml` directly from the repository.
- **No automatic code rewriting:** `curb` detects boundary violations and points humans and coding agents to the right fix via `Fix:` hints rather than mutating source files behind their backs.
