package rules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/taylortyler-1/curb/internal/config"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestCheckRequireFiles(t *testing.T) {
	t.Run("all package directories satisfy exact and glob patterns", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "auth", "auth.go"), "package auth\n")
		writeTestFile(t, filepath.Join(root, "auth", "doc.go"), "package auth\n")
		writeTestFile(t, filepath.Join(root, "auth", "auth_test.go"), "package auth\n")
		writeTestFile(t, filepath.Join(root, "billing", "billing.go"), "package billing\n")
		writeTestFile(t, filepath.Join(root, "billing", "doc.go"), "package billing\n")
		writeTestFile(t, filepath.Join(root, "billing", "billing_test.go"), "package billing\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "features",
					Path:         root,
					RequireFiles: []string{"doc.go", "*_test.go"},
					FixHint:      "Add doc.go and unit tests.",
				},
			},
		}

		violations, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations, got %+v", violations)
		}
	})

	t.Run("reports missing files without parsing go syntax", func(t *testing.T) {
		root := t.TempDir()
		// Intentionally invalid Go syntax to prove CheckRequireFiles does not parse ASTs.
		writeTestFile(t, filepath.Join(root, "orders", "orders.go"), "not valid go syntax {{{")
		writeTestFile(t, filepath.Join(root, "orders", "doc.go"), "package orders\n")
		writeTestFile(t, filepath.Join(root, "users", "users.go"), "also invalid go syntax !!!")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "features",
					Path:         root,
					RequireFiles: []string{"doc.go", "*_test.go"},
					FixHint:      "Add doc.go and tests.",
				},
			},
		}

		violations, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 3 {
			t.Fatalf("expected 3 violations, got %d: %+v", len(violations), violations)
		}

		want := []Violation{
			{
				File:        filepath.ToSlash(filepath.Join(root, "orders")),
				Layer:       "features",
				Rule:        "require_files",
				MissingFile: "*_test.go",
				FixHint:     "Add doc.go and tests.",
			},
			{
				File:        filepath.ToSlash(filepath.Join(root, "users")),
				Layer:       "features",
				Rule:        "require_files",
				MissingFile: "doc.go",
				FixHint:     "Add doc.go and tests.",
			},
			{
				File:        filepath.ToSlash(filepath.Join(root, "users")),
				Layer:       "features",
				Rule:        "require_files",
				MissingFile: "*_test.go",
				FixHint:     "Add doc.go and tests.",
			},
		}

		for i := range want {
			if violations[i] != want[i] {
				t.Errorf("violation[%d] = %+v, want %+v", i, violations[i], want[i])
			}
		}
	})

	t.Run("skips non-package and excluded directories", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "assets", "logo.png"), "png")
		writeTestFile(t, filepath.Join(root, "testdata", "fixture.go"), "package fixture\n")
		writeTestFile(t, filepath.Join(root, "vendor", "dep", "dep.go"), "package dep\n")
		writeTestFile(t, filepath.Join(root, ".hidden", "hidden.go"), "package hidden\n")
		writeTestFile(t, filepath.Join(root, "_draft", "draft.go"), "package draft\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "features",
					Path:         root,
					RequireFiles: []string{"doc.go"},
				},
			},
		}

		violations, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations, got %+v", violations)
		}
	})

	t.Run("checks layer root itself when it contains go files", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "handler.go"), "package handler\n")
		writeTestFile(t, filepath.Join(root, "sub", "sub.go"), "package sub\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "handlers",
					Path:         root,
					RequireFiles: []string{"doc.go"},
				},
			},
		}

		violations, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 2 {
			t.Fatalf("expected 2 violations, got %d: %+v", len(violations), violations)
		}
	})

	t.Run("ignores missing layer path and empty require_files", func(t *testing.T) {
		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "missing",
					Path:         filepath.Join(t.TempDir(), "does-not-exist"),
					RequireFiles: []string{"doc.go"},
				},
				{
					Name: "empty-rule",
					Path: t.TempDir(),
				},
			},
		}

		violations, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations, got %+v", violations)
		}
	})

	t.Run("returns error on invalid glob pattern", func(t *testing.T) {
		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "bad",
					Path:         t.TempDir(),
					RequireFiles: []string{"[unclosed"},
				},
			},
		}

		if _, err := CheckRequireFiles(cfg); err == nil {
			t.Fatal("expected error for invalid glob pattern, got nil")
		}
	})

	t.Run("returns error on empty pattern", func(t *testing.T) {
		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "bad",
					Path:         t.TempDir(),
					RequireFiles: []string{"   "},
				},
			},
		}

		if _, err := CheckRequireFiles(cfg); err == nil {
			t.Fatal("expected error for empty pattern, got nil")
		}
	})

	t.Run("returns error when layer path is a file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "single.go")
		writeTestFile(t, file, "package single\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "file",
					Path:         file,
					RequireFiles: []string{"doc.go"},
				},
			},
		}

		if _, err := CheckRequireFiles(cfg); err == nil {
			t.Fatal("expected error when layer path is a file, got nil")
		}
	})

	t.Run("ignores subdirectories when matching required files", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "svc", "svc.go"), "package svc\n")
		if err := os.MkdirAll(filepath.Join(root, "svc", "doc.go"), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "services",
					Path:         root,
					RequireFiles: []string{"doc.go"},
				},
			},
		}

		violations, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 1 {
			t.Fatalf("expected 1 violation when doc.go is a directory, got %+v", violations)
		}
	})
}
