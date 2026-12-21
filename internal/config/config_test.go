package config

import (
	"os"
	"path/filepath"
	"reflect"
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
	if cfg.Layers[0].RequireFiles.FixHintOr(cfg.Layers[0].FixHint) != "Add doc.go and unit tests." {
		t.Fatalf("unexpected resolved fix hint: %q", cfg.Layers[0].RequireFiles.FixHintOr(cfg.Layers[0].FixHint))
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
	if layer.ForbidImports.FixHintOr(layer.FixHint) != "Never exec from domain." {
		t.Fatalf("ForbidImports fix hint = %q", layer.ForbidImports.FixHint)
	}

	wantAllow := []string{"context", "errors", "github.com/example/app/internal/domain"}
	if !reflect.DeepEqual(layer.AllowImports.Imports, wantAllow) {
		t.Fatalf("AllowImports.Imports = %v, want %v", layer.AllowImports.Imports, wantAllow)
	}
	if !layer.AllowImports.IsActive() {
		t.Fatal("expected AllowImports to be active")
	}
	if layer.AllowImports.FixHintOr(layer.FixHint) != "Domain may only import approved packages." {
		t.Fatalf("AllowImports fix hint = %q", layer.AllowImports.FixHint)
	}

	if !reflect.DeepEqual(layer.RequireFiles.Files, []string{"doc.go"}) {
		t.Fatalf("RequireFiles.Files = %v", layer.RequireFiles.Files)
	}
	if layer.RequireFiles.FixHintOr(layer.FixHint) != "Document every domain package." {
		t.Fatalf("RequireFiles fix hint = %q", layer.RequireFiles.FixHint)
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
		if layer.AllowImports.FixHintOr(layer.FixHint) != "Keep core minimal." {
			t.Fatalf("expected fallback fix hint, got %q", layer.AllowImports.FixHintOr(layer.FixHint))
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
