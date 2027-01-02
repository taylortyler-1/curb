package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func loadFromString(t *testing.T, data string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "curb.yaml")
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return Load(path)
}

func TestLoadRequireFiles(t *testing.T) {
	cfg, err := loadFromString(t, `version: 1
layers:
  - name: features
    path: internal/features
    require_files:
      - doc.go
      - "*_test.go"
    fix_hint: "Add doc.go and unit tests."
`)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(cfg.Layers) != 1 {
		t.Fatalf("expected 1 layer, got %d", len(cfg.Layers))
	}

	want := []string{"doc.go", "*_test.go"}
	if !reflect.DeepEqual(cfg.Layers[0].RequireFiles.Files, want) {
		t.Fatalf("RequireFiles.Files = %v, want %v", cfg.Layers[0].RequireFiles.Files, want)
	}
	if got := cfg.Layers[0].RequireFiles.Meta().WithDefaults(cfg.Layers[0].Meta()).FixHint; got != "Add doc.go and unit tests." {
		t.Fatalf("unexpected resolved fix hint: %q", got)
	}
}

func TestLoadPerRuleConfig(t *testing.T) {
	cfg, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    forbid_imports:
      imports:
        - os/exec
      fix_hint: "Never exec from domain."
    allow_imports:
      imports:
        - context
        - errors
        - github.com/example/app/internal/domain
      fix_hint: "Domain may only import approved packages."
    require_files:
      files:
        - doc.go
      fix_hint: "Document every domain package."
    fix_hint: "Layer fallback hint."
`)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	layer := cfg.Layers[0]

	if !reflect.DeepEqual(layer.ForbidImports.Imports, []string{"os/exec"}) {
		t.Fatalf("ForbidImports.Imports = %v", layer.ForbidImports.Imports)
	}
	if got := layer.ForbidImports.Meta().WithDefaults(layer.Meta()).FixHint; got != "Never exec from domain." {
		t.Fatalf("ForbidImports fix hint = %q", got)
	}

	wantAllow := []string{"context", "errors", "github.com/example/app/internal/domain"}
	if !reflect.DeepEqual(layer.AllowImports.Imports, wantAllow) {
		t.Fatalf("AllowImports.Imports = %v, want %v", layer.AllowImports.Imports, wantAllow)
	}
	if !layer.AllowImports.IsActive() {
		t.Fatal("expected AllowImports to be active")
	}
	if got := layer.AllowImports.Meta().WithDefaults(layer.Meta()).FixHint; got != "Domain may only import approved packages." {
		t.Fatalf("AllowImports fix hint = %q", got)
	}

	if !reflect.DeepEqual(layer.RequireFiles.Files, []string{"doc.go"}) {
		t.Fatalf("RequireFiles.Files = %v", layer.RequireFiles.Files)
	}
	if got := layer.RequireFiles.Meta().WithDefaults(layer.Meta()).FixHint; got != "Document every domain package." {
		t.Fatalf("RequireFiles fix hint = %q", got)
	}
}

func TestLoadAllowImportsShorthandAndEmpty(t *testing.T) {
	t.Run("shorthand list inherits layer fix_hint", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: core
    path: internal/core
    allow_imports:
      - fmt
      - strings
    fix_hint: "Keep core minimal."
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		layer := cfg.Layers[0]
		if !layer.AllowImports.IsActive() {
			t.Fatal("expected AllowImports to be active")
		}
		if !reflect.DeepEqual(layer.AllowImports.Imports, []string{"fmt", "strings"}) {
			t.Fatalf("AllowImports.Imports = %v", layer.AllowImports.Imports)
		}
		if got := layer.AllowImports.Meta().WithDefaults(layer.Meta()).FixHint; got != "Keep core minimal." {
			t.Fatalf("expected fallback fix hint, got %q", got)
		}
	})

	t.Run("omitted allow_imports is inactive", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: core
    path: internal/core
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if cfg.Layers[0].AllowImports.IsActive() {
			t.Fatal("expected omitted AllowImports to be inactive")
		}
	})

	t.Run("null allow_imports is inactive", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: core
    path: internal/core
    allow_imports:
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if cfg.Layers[0].AllowImports.IsActive() {
			t.Fatal("expected null AllowImports to be inactive")
		}
	})

	t.Run("explicit empty shorthand list is active", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: leaf
    path: internal/leaf
    allow_imports: []
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if !cfg.Layers[0].AllowImports.IsActive() {
			t.Fatal("expected explicit empty AllowImports to be active")
		}
	})

	t.Run("explicit empty mapping list is active", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: leaf
    path: internal/leaf
    allow_imports:
      imports: []
      fix_hint: "No imports allowed."
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if !cfg.Layers[0].AllowImports.IsActive() {
			t.Fatal("expected explicit empty AllowImports mapping to be active")
		}
		if cfg.Layers[0].AllowImports.FixHint != "No imports allowed." {
			t.Fatalf("unexpected fix hint: %q", cfg.Layers[0].AllowImports.FixHint)
		}
	})
}

func TestLoadRejectsInvalidRuleConfig(t *testing.T) {
	t.Run("unknown field in import rule", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    allow_imports:
      import:
        - context
`)
		if err == nil {
			t.Fatal("expected error for unknown field, got nil")
		}
	})

	t.Run("scalar value for import rule", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    allow_imports: context
`)
		if err == nil {
			t.Fatal("expected error for scalar import rule, got nil")
		}
	})

	t.Run("unknown field in require_files rule", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    require_files:
      file:
        - doc.go
`)
		if err == nil {
			t.Fatal("expected error for unknown field, got nil")
		}
	})
}

func TestLoadFromFixtures(t *testing.T) {
	fixturesDir := filepath.Join("..", "..", "testdata", "configs")

	t.Run("valid fixture", func(t *testing.T) {
		cfg, err := Load(filepath.Join(fixturesDir, "valid.yaml"))
		if err != nil {
			t.Fatalf("Load(valid.yaml) returned error: %v", err)
		}
		if cfg.Version != 1 {
			t.Fatalf("Version = %d, want 1", cfg.Version)
		}
		if len(cfg.Layers) != 2 {
			t.Fatalf("len(Layers) = %d, want 2", len(cfg.Layers))
		}
	})

	invalidCases := []struct {
		name     string
		file     string
		contains []string
	}{
		{
			name:     "missing version",
			file:     "invalid_missing_version.yaml",
			contains: []string{"version is required and must be 1"},
		},
		{
			name:     "unsupported version",
			file:     "invalid_bad_version.yaml",
			contains: []string{"unsupported version 2"},
		},
		{
			name:     "empty layers",
			file:     "invalid_no_layers.yaml",
			contains: []string{"layers must contain at least one entry"},
		},
		{
			name:     "missing layer fields",
			file:     "invalid_missing_layer_fields.yaml",
			contains: []string{`layers[0]: name is required`, `layers[1] ("handlers"): path is required`},
		},
		{
			name:     "duplicate layer name",
			file:     "invalid_duplicate_layer_name.yaml",
			contains: []string{`duplicate layer name "domain"`},
		},
		{
			name:     "unknown top-level field",
			file:     "invalid_unknown_field.yaml",
			contains: []string{"layer"},
		},
		{
			name: "empty and invalid imports",
			file: "invalid_empty_imports.yaml",
			contains: []string{
				"forbid_imports[0] must not be empty",
				"allow_imports[0] must not be empty",
				`allow_imports[1] "..." is not a valid import pattern`,
			},
		},
		{
			name: "invalid require_files patterns",
			file: "invalid_glob_pattern.yaml",
			contains: []string{
				"require_files[0] must not be empty",
				`require_files[1] "[unclosed" is not a valid glob pattern`,
			},
		},
		{
			name:     "malformed yaml syntax",
			file:     "invalid_syntax.yaml",
			contains: []string{"parsing"},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(fixturesDir, tc.file)
			_, err := Load(path)
			if err == nil {
				t.Fatalf("Load(%s) expected error, got nil", tc.file)
			}
			for _, want := range tc.contains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Load(%s) error = %q, want substring %q", tc.file, err.Error(), want)
				}
			}
		})
	}
}

func TestLoadEdgeCases(t *testing.T) {
	t.Run("missing file returns not exist error", func(t *testing.T) {
		_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected os.ErrNotExist, got %v", err)
		}
	})

	t.Run("empty file is rejected", func(t *testing.T) {
		_, err := loadFromString(t, "")
		if err == nil {
			t.Fatal("expected error for empty config file, got nil")
		}
	})

	t.Run("multiple yaml documents are rejected", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
layers:
  - name: a
    path: internal/a
---
version: 1
layers:
  - name: b
    path: internal/b
`)
		if err == nil {
			t.Fatal("expected error for multi-document YAML, got nil")
		}
	})

	t.Run("duplicate keys are rejected", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
version: 1
layers:
  - name: domain
    path: internal/domain
`)
		if err == nil {
			t.Fatal("expected error for duplicate YAML keys, got nil")
		}
	})

	t.Run("unknown field on layer is rejected", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    forbid_import:
      - database/sql
`)
		if err == nil {
			t.Fatal("expected error for unknown layer field, got nil")
		}
	})

	t.Run("nil config fails Validate", func(t *testing.T) {
		var cfg *Config
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error for nil config, got nil")
		}
	})
}

func TestExtensibleSchemaGuardsAndMetadata(t *testing.T) {
	t.Run("parses guards and optional metadata on layers and rules", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    fix_hint: "Keep domain pure."
    example: internal/domain/example.go
    severity: error
    stage: edit
    waiver: forbidden
    forbid_imports:
      imports:
        - database/sql
      fix_hint: "No SQL."
      example: internal/store/repo.go
      severity: warn
      stage: stop
      waiver: require_reason
    allow_imports:
      imports:
        - context
      severity: audit
      stage: ci
      waiver: audit
    require_files:
      files:
        - doc.go
      example: internal/domain/doc.go
      severity: warn
      stage: deploy
      waiver: require_reason
guards:
  - name: protect-migrations
    fix_hint: "Do not edit existing migrations."
    example: migrations/0001_init.sql
    severity: error
    stage: ci
    waiver: forbidden
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}

		layer := cfg.Layers[0]
		if got := layer.Meta(); got != (RuleMeta{
			FixHint:  "Keep domain pure.",
			Example:  "internal/domain/example.go",
			Severity: SeverityError,
			Stage:    StageEdit,
			Waiver:   WaiverForbidden,
		}) {
			t.Fatalf("unexpected layer meta: %+v", got)
		}

		resolved := layer.AllowImports.Meta().WithDefaults(layer.Meta())
		if resolved != (RuleMeta{
			FixHint:  "Keep domain pure.",
			Example:  "internal/domain/example.go",
			Severity: SeverityAudit,
			Stage:    StageCI,
			Waiver:   WaiverAudit,
		}) {
			t.Fatalf("unexpected resolved allow_imports meta: %+v", resolved)
		}

		if len(cfg.Guards) != 1 || cfg.Guards[0].Name != "protect-migrations" {
			t.Fatalf("unexpected guards: %+v", cfg.Guards)
		}
		if cfg.Guards[0].Meta().Severity != SeverityError || cfg.Guards[0].Meta().Stage != StageCI {
			t.Fatalf("unexpected guard meta: %+v", cfg.Guards[0].Meta())
		}
	})

	t.Run("accepts guards-only config", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
guards:
  - name: protect-ci
    severity: error
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if len(cfg.Guards) != 1 {
			t.Fatalf("expected 1 guard, got %d", len(cfg.Guards))
		}
	})

	t.Run("rejects invalid metadata enums and invalid guards", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    severity: blocker
    stage: nightly
    waiver: always
    forbid_imports:
      imports:
        - database/sql
      severity: critical
guards:
  - name: ""
  - name: dup
  - name: dup
    stage: invalid
`)
		if err == nil {
			t.Fatal("expected validation error, got nil")
		}
		for _, want := range []string{
			`invalid severity "blocker"`,
			`invalid stage "nightly"`,
			`invalid waiver "always"`,
			`forbid_imports: invalid severity "critical"`,
			`guards[0]: name is required`,
			`duplicate guard name "dup"`,
			`invalid stage "invalid"`,
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q missing substring %q", err.Error(), want)
			}
		}
	})
}

func TestLoadAllowInternalImports(t *testing.T) {
	t.Run("shorthand list and empty list", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: a11y
    path: internal/a11y
    allow_internal_imports: []
    fix_hint: "Keep a11y pure."
  - name: config
    path: internal/config
    allow_internal_imports:
      - internal/a11y
      - internal/shared/*
  - name: mapped
    path: internal/mapped
    allow_internal_imports:
      imports:
        - internal/a11y/...
      fix_hint: "Only internal/a11y is allowed."
      severity: warn
  - name: omitted
    path: internal/omitted
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}

		if !cfg.Layers[0].AllowInternalImports.IsActive() || len(cfg.Layers[0].AllowInternalImports.Imports) != 0 {
			t.Fatalf("expected active empty allow_internal_imports on a11y, got %+v", cfg.Layers[0].AllowInternalImports)
		}
		if !cfg.Layers[1].AllowInternalImports.IsActive() || !reflect.DeepEqual(cfg.Layers[1].AllowInternalImports.Imports, []string{"internal/a11y", "internal/shared/*"}) {
			t.Fatalf("unexpected allow_internal_imports on config: %+v", cfg.Layers[1].AllowInternalImports)
		}
		if !cfg.Layers[2].AllowInternalImports.IsActive() || cfg.Layers[2].AllowInternalImports.FixHint != "Only internal/a11y is allowed." || cfg.Layers[2].AllowInternalImports.Severity != SeverityWarn {
			t.Fatalf("unexpected allow_internal_imports on mapped: %+v", cfg.Layers[2].AllowInternalImports)
		}
		if cfg.Layers[3].AllowInternalImports.IsActive() {
			t.Fatalf("expected omitted allow_internal_imports to be inactive")
		}
	})

	t.Run("rejects invalid import patterns across import rules", func(t *testing.T) {
		_, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
    forbid_imports:
      - "*"
      - "github.com/foo/[bad"
    allow_imports:
      - "/*"
    allow_internal_imports:
      imports:
        - ""
        - "..."
        - "internal/[unclosed"
      severity: nope
`)
		if err == nil {
			t.Fatal("expected validation error, got nil")
		}
		for _, want := range []string{
			`forbid_imports[0] "*" is not a valid import pattern`,
			`forbid_imports[1] "github.com/foo/[bad" is not a valid import pattern`,
			`allow_imports[0] "/*" is not a valid import pattern`,
			`allow_internal_imports[0] must not be empty`,
			`allow_internal_imports[1] "..." is not a valid import pattern`,
			`allow_internal_imports[2] "internal/[unclosed" is not a valid import pattern`,
			`allow_internal_imports: invalid severity "nope"`,
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q missing substring %q", err.Error(), want)
			}
		}
	})
}

func TestIgnoreTestsConfigAndPrecedence(t *testing.T) {
	t.Run("defaults to true when unset", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
layers:
  - name: domain
    path: internal/domain
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if cfg.IgnoreTests != nil || cfg.Layers[0].IgnoreTests != nil {
			t.Fatalf("expected nil pointers when unset")
		}
		if !cfg.ShouldIgnoreTests(cfg.Layers[0]) {
			t.Fatal("expected ShouldIgnoreTests to default to true")
		}
	})

	t.Run("global and per-layer overrides", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
ignore_tests: false
layers:
  - name: inherits_global
    path: internal/a
  - name: overrides_true
    path: internal/b
    ignore_tests: true
  - name: explicit_false
    path: internal/c
    ignore_tests: false
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if cfg.ShouldIgnoreTests(cfg.Layers[0]) {
			t.Error("expected inherits_global to inherit global ignore_tests: false")
		}
		if !cfg.ShouldIgnoreTests(cfg.Layers[1]) {
			t.Error("expected overrides_true to override global ignore_tests: false with true")
		}
		if cfg.ShouldIgnoreTests(cfg.Layers[2]) {
			t.Error("expected explicit_false to be false")
		}
	})

	t.Run("per-layer false overrides global true", func(t *testing.T) {
		cfg, err := loadFromString(t, `version: 1
ignore_tests: true
layers:
  - name: skips
    path: internal/a
  - name: checks_tests
    path: internal/b
    ignore_tests: false
`)
		if err != nil {
			t.Fatalf("Load returned error: %v", err)
		}
		if !cfg.ShouldIgnoreTests(cfg.Layers[0]) {
			t.Error("expected skips to inherit global ignore_tests: true")
		}
		if cfg.ShouldIgnoreTests(cfg.Layers[1]) {
			t.Error("expected checks_tests to override global ignore_tests: true with false")
		}
	})
}
