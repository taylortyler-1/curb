package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/taylortyler-1/curb/internal/config"
	"github.com/taylortyler-1/curb/internal/lang"
	"github.com/taylortyler-1/curb/internal/lang/golang"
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
					RequireFiles: config.FileRule{Files: []string{"doc.go", "*_test.go"}},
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
					RequireFiles: config.FileRule{Files: []string{"doc.go", "*_test.go"}},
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
				Scope:   "features",
				Rule:    RuleRequireFiles,
				Subject: "*_test.go",
				Message: `[features] missing required file "*_test.go"`,
				File:    filepath.ToSlash(filepath.Join(root, "orders")),
				FixHint: "Add doc.go and tests.",
			},
			{
				Scope:   "features",
				Rule:    RuleRequireFiles,
				Subject: "doc.go",
				Message: `[features] missing required file "doc.go"`,
				File:    filepath.ToSlash(filepath.Join(root, "users")),
				FixHint: "Add doc.go and tests.",
			},
			{
				Scope:   "features",
				Rule:    RuleRequireFiles,
				Subject: "*_test.go",
				Message: `[features] missing required file "*_test.go"`,
				File:    filepath.ToSlash(filepath.Join(root, "users")),
				FixHint: "Add doc.go and tests.",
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
					RequireFiles: config.FileRule{Files: []string{"doc.go"}},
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
					RequireFiles: config.FileRule{Files: []string{"doc.go"}},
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
					RequireFiles: config.FileRule{Files: []string{"doc.go"}},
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
					RequireFiles: config.FileRule{Files: []string{"[unclosed"}},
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
					RequireFiles: config.FileRule{Files: []string{"   "}},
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
					RequireFiles: config.FileRule{Files: []string{"doc.go"}},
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
					RequireFiles: config.FileRule{Files: []string{"doc.go"}},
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

func TestCheckAllowImports(t *testing.T) {
	t.Run("allows exact matches and ellipsis subpackage trees", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "domain.go"), `package domain

import (
	"context"
	"encoding/json"
	"github.com/example/app/internal/domain"
	"github.com/example/app/internal/domain/user"
)

var _ = context.Background
var _ = json.Marshal
var _ = domain.ID
var _ = user.ID
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "domain",
					Path: root,
					AllowImports: config.ImportRule{
						Imports: []string{
							"context",
							"encoding/json",
							"github.com/example/app/internal/domain/...",
						},
					},
				},
			},
		}

		violations, err := CheckAllowImports(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations, got %+v", violations)
		}
	})

	t.Run("flags subpackages without ellipsis and other non-matching imports while skipping tests", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "service.go"), `package domain

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"github.com/evil/context/exec"
	"github.com/example/app/internal/domainextra"
	"contextextra"
)
`)
		writeTestFile(t, filepath.Join(root, "service_test.go"), `package domain

import "testing"
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "domain",
					Path: root,
					AllowImports: config.ImportRule{
						Imports: []string{
							"context",
							"os",
							"github.com/example/app/internal/domain/...",
						},
						FixHint: "Only approved packages are allowed.",
					},
					FixHint: "Layer fallback.",
				},
			},
		}

		violations, err := CheckAllowImports(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantImports := []string{
			"database/sql",
			"os/exec",
			"github.com/evil/context/exec",
			"github.com/example/app/internal/domainextra",
			"contextextra",
		}
		if len(violations) != len(wantImports) {
			t.Fatalf("expected %d violations, got %d: %+v", len(wantImports), len(violations), violations)
		}

		for i, wantImp := range wantImports {
			v := violations[i]
			if v.Rule != RuleAllowImports || v.Subject != wantImp || v.FixHint != "Only approved packages are allowed." || v.Scope != "domain" {
				t.Errorf("violation[%d] = %+v, want rule=allow_imports subject=%q fix_hint=%q", i, v, wantImp, "Only approved packages are allowed.")
			}
		}
	})

	t.Run("explicit empty allowlist flags every import", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "leaf.go"), `package leaf

import "fmt"
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "leaf",
					Path: root,
					AllowImports: config.ImportRule{
						Imports: []string{},
					},
					FixHint: "No imports permitted.",
				},
			},
		}

		violations, err := CheckAllowImports(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 1 || violations[0].Subject != "fmt" || violations[0].FixHint != "No imports permitted." {
			t.Fatalf("unexpected violations: %+v", violations)
		}
	})

	t.Run("inactive allow_imports and missing path are skipped", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "a.go"), `package a

import "net/http"
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "inactive",
					Path: root,
				},
				{
					Name: "missing",
					Path: filepath.Join(t.TempDir(), "does-not-exist"),
					AllowImports: config.ImportRule{
						Imports: []string{"context"},
					},
				},
			},
		}

		violations, err := CheckAllowImports(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations, got %+v", violations)
		}
	})
}

func TestCheckForbidImports(t *testing.T) {
	t.Run("matches direct, subpackage, and path-segment imports without false positives", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "service.go"), `package domain

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"github.com/example/app/internal/store"
	"github.com/example/app/internal/store/pg"
	"github.com/example/app/internal/storehouse"
)
`)
		writeTestFile(t, filepath.Join(root, "service_test.go"), `package domain

import (
	"database/sql"
	"testing"
)
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "domain",
					Path: root,
					ForbidImports: config.ImportRule{
						Imports: []string{"database/sql/", "net/http", "internal/store"},
					},
					FixHint: "Keep domain pure.",
				},
			},
		}

		violations, err := CheckForbidImports(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		wantImports := []string{
			"database/sql",
			"net/http/httptest",
			"github.com/example/app/internal/store",
			"github.com/example/app/internal/store/pg",
		}
		if len(violations) != len(wantImports) {
			t.Fatalf("expected %d violations, got %d: %+v", len(wantImports), len(violations), violations)
		}
		for i, wantImp := range wantImports {
			v := violations[i]
			if v.Rule != RuleForbidImports || v.Scope != "domain" || v.Subject != wantImp || v.FixHint != "Keep domain pure." {
				t.Errorf("violation[%d] = %+v, want rule=forbid_imports scope=domain subject=%q fix_hint=%q", i, v, wantImp, "Keep domain pure.")
			}
			if v.Line <= 0 || v.Col <= 0 {
				t.Errorf("violation[%d] missing source position: %+v", i, v)
			}
		}
	})

	t.Run("skips missing layer path and empty forbid_imports", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "a.go"), `package a

import "os/exec"
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:          "missing",
					Path:          filepath.Join(t.TempDir(), "does-not-exist"),
					ForbidImports: config.ImportRule{Imports: []string{"os/exec"}},
				},
				{
					Name: "empty-rule",
					Path: root,
				},
			},
		}

		violations, err := CheckForbidImports(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations, got %+v", violations)
		}
	})

	t.Run("returns error on invalid go syntax", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "broken.go"), "not valid go {{{")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:          "broken",
					Path:          root,
					ForbidImports: config.ImportRule{Imports: []string{"os/exec"}},
				},
			},
		}

		if _, err := CheckForbidImports(cfg); err == nil {
			t.Fatal("expected parse error, got nil")
		}
	})

	t.Run("skips excluded subdirectories during import walks", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "clean.go"), "package domain\n\nimport \"context\"\n")
		writeTestFile(t, filepath.Join(root, "testdata", "fixture.go"), "not valid go {{{")
		writeTestFile(t, filepath.Join(root, "sub", "testdata", "bad.go"), "package fixture\n\nimport \"os/exec\"\n")
		writeTestFile(t, filepath.Join(root, "vendor", "dep", "dep.go"), "package dep\n\nimport \"os/exec\"\n")
		writeTestFile(t, filepath.Join(root, ".hidden", "hidden.go"), "package hidden\n\nimport \"os/exec\"\n")
		writeTestFile(t, filepath.Join(root, "_draft", "draft.go"), "package draft\n\nimport \"os/exec\"\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:          "domain",
					Path:          root,
					ForbidImports: config.ImportRule{Imports: []string{"os/exec"}},
					AllowImports:  config.ImportRule{Imports: []string{"context"}},
				},
			},
		}

		forbidV, err := CheckForbidImports(cfg)
		if err != nil {
			t.Fatalf("CheckForbidImports unexpected error: %v", err)
		}
		allowV, err := CheckAllowImports(cfg)
		if err != nil {
			t.Fatalf("CheckAllowImports unexpected error: %v", err)
		}
		if len(forbidV) != 0 || len(allowV) != 0 {
			t.Fatalf("expected excluded dirs to be skipped, got forbid=%+v allow=%+v", forbidV, allowV)
		}
	})
}

func TestFixtureRepos(t *testing.T) {
	t.Run("valid repo passes all rules", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repos", "valid"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		cfg, err := config.Load("curb.yaml")
		if err != nil {
			t.Fatalf("config.Load: %v", err)
		}

		forbidV, err := CheckForbidImports(cfg)
		if err != nil {
			t.Fatalf("CheckForbidImports: %v", err)
		}
		allowV, err := CheckAllowImports(cfg)
		if err != nil {
			t.Fatalf("CheckAllowImports: %v", err)
		}
		fileV, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("CheckRequireFiles: %v", err)
		}

		if len(forbidV) != 0 || len(allowV) != 0 || len(fileV) != 0 {
			t.Fatalf("expected no violations, got forbid=%+v allow=%+v files=%+v", forbidV, allowV, fileV)
		}
	})

	t.Run("violations repo reports expected findings for each rule", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repos", "violations"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		cfg, err := config.Load("curb.yaml")
		if err != nil {
			t.Fatalf("config.Load: %v", err)
		}

		forbidV, err := CheckForbidImports(cfg)
		if err != nil {
			t.Fatalf("CheckForbidImports: %v", err)
		}
		wantForbid := []Violation{
			{
				Scope:   "domain",
				Rule:    RuleForbidImports,
				Subject: "database/sql",
				Message: `[domain] forbidden import "database/sql"`,
				File:    "internal/domain/user.go",
				Line:    5,
				Col:     2,
				FixHint: "Keep transport and database details out of internal/domain.",
			},
			{
				Scope:   "domain",
				Rule:    RuleForbidImports,
				Subject: "github.com/example/app/internal/store",
				Message: `[domain] forbidden import "github.com/example/app/internal/store"`,
				File:    "internal/domain/user.go",
				Line:    6,
				Col:     2,
				FixHint: "Keep transport and database details out of internal/domain.",
			},
			{
				Scope:   "domain",
				Rule:    RuleForbidImports,
				Subject: "net/http/httptest",
				Message: `[domain] forbidden import "net/http/httptest"`,
				File:    "internal/domain/user.go",
				Line:    7,
				Col:     2,
				FixHint: "Keep transport and database details out of internal/domain.",
			},
		}
		if len(forbidV) != len(wantForbid) {
			t.Fatalf("forbid violations = %d (%+v), want %d", len(forbidV), forbidV, len(wantForbid))
		}
		for i := range wantForbid {
			if forbidV[i] != wantForbid[i] {
				t.Errorf("forbid[%d] = %+v, want %+v", i, forbidV[i], wantForbid[i])
			}
		}

		allowV, err := CheckAllowImports(cfg)
		if err != nil {
			t.Fatalf("CheckAllowImports: %v", err)
		}
		wantAllow := []Violation{
			{
				Scope:   "domain",
				Rule:    RuleAllowImports,
				Subject: "github.com/example/app/internal/store",
				Message: `[domain] import "github.com/example/app/internal/store" is not in allow_imports`,
				File:    "internal/domain/user.go",
				Line:    6,
				Col:     2,
				FixHint: "Domain packages may only import approved packages.",
			},
		}
		if len(allowV) != len(wantAllow) || allowV[0] != wantAllow[0] {
			t.Fatalf("allow violations = %+v, want %+v", allowV, wantAllow)
		}

		fileV, err := CheckRequireFiles(cfg)
		if err != nil {
			t.Fatalf("CheckRequireFiles: %v", err)
		}
		wantFiles := []Violation{
			{
				Scope:   "features",
				Rule:    RuleRequireFiles,
				Subject: "doc.go",
				Message: `[features] missing required file "doc.go"`,
				File:    "internal/features/billing",
				FixHint: "Add doc.go and unit tests to every feature package.",
			},
			{
				Scope:   "features",
				Rule:    RuleRequireFiles,
				Subject: "*_test.go",
				Message: `[features] missing required file "*_test.go"`,
				File:    "internal/features/billing",
				FixHint: "Add doc.go and unit tests to every feature package.",
			},
		}
		if len(fileV) != len(wantFiles) {
			t.Fatalf("file violations = %d (%+v), want %d", len(fileV), fileV, len(wantFiles))
		}
		for i := range wantFiles {
			if fileV[i] != wantFiles[i] {
				t.Errorf("file[%d] = %+v, want %+v", i, fileV[i], wantFiles[i])
			}
		}
	})
}

func TestCheckForFilesFilter(t *testing.T) {
	t.Run("limits import and file checks to touched files only", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repos", "violations"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		cfg, err := config.Load("curb.yaml")
		if err != nil {
			t.Fatalf("config.Load: %v", err)
		}

		// Clean handler file should produce zero violations even though other files violate rules.
		forbidV, err := CheckForbidImportsForFiles(cfg, []string{"internal/handlers/handler.go"})
		if err != nil {
			t.Fatalf("CheckForbidImportsForFiles: %v", err)
		}
		allowV, err := CheckAllowImportsForFiles(cfg, []string{"internal/handlers/handler.go"})
		if err != nil {
			t.Fatalf("CheckAllowImportsForFiles: %v", err)
		}
		fileV, err := CheckRequireFilesForFiles(cfg, []string{"internal/handlers/handler.go"})
		if err != nil {
			t.Fatalf("CheckRequireFilesForFiles: %v", err)
		}
		if len(forbidV) != 0 || len(allowV) != 0 || len(fileV) != 0 {
			t.Fatalf("expected no violations for clean touched file, got forbid=%+v allow=%+v files=%+v", forbidV, allowV, fileV)
		}

		// Touching domain/user.go (with ./ prefix, abs path, duplicate, and missing path) checks only that file.
		absUser := filepath.Join(repoDir, "internal", "domain", "user.go")
		files := []string{
			"./internal/domain/user.go",
			absUser,
			"internal/domain/deleted.go",
			"internal/domainextra/ignored.go",
		}
		forbidV, err = CheckForbidImportsForFiles(cfg, files)
		if err != nil {
			t.Fatalf("CheckForbidImportsForFiles: %v", err)
		}
		if len(forbidV) != 3 {
			t.Fatalf("expected 3 forbid violations for domain/user.go, got %d: %+v", len(forbidV), forbidV)
		}
		allowV, err = CheckAllowImportsForFiles(cfg, files)
		if err != nil {
			t.Fatalf("CheckAllowImportsForFiles: %v", err)
		}
		if len(allowV) != 1 || allowV[0].Subject != "github.com/example/app/internal/store" {
			t.Fatalf("unexpected allow violations: %+v", allowV)
		}
		fileV, err = CheckRequireFilesForFiles(cfg, files)
		if err != nil {
			t.Fatalf("CheckRequireFilesForFiles: %v", err)
		}
		if len(fileV) != 0 {
			t.Fatalf("expected no require_files violations when features was not touched, got %+v", fileV)
		}

		// Touching billing.go checks only internal/features/billing.
		fileV, err = CheckRequireFilesForFiles(cfg, []string{"internal/features/billing/billing.go"})
		if err != nil {
			t.Fatalf("CheckRequireFilesForFiles: %v", err)
		}
		if len(fileV) != 2 {
			t.Fatalf("expected 2 require_files violations for billing, got %d: %+v", len(fileV), fileV)
		}
	})

	t.Run("empty file list checks nothing", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repos", "violations"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		cfg, err := config.Load("curb.yaml")
		if err != nil {
			t.Fatalf("config.Load: %v", err)
		}

		forbidV, err := CheckForbidImportsForFiles(cfg, []string{})
		if err != nil {
			t.Fatalf("CheckForbidImportsForFiles: %v", err)
		}
		allowV, err := CheckAllowImportsForFiles(cfg, []string{})
		if err != nil {
			t.Fatalf("CheckAllowImportsForFiles: %v", err)
		}
		fileV, err := CheckRequireFilesForFiles(cfg, []string{})
		if err != nil {
			t.Fatalf("CheckRequireFilesForFiles: %v", err)
		}
		if len(forbidV) != 0 || len(allowV) != 0 || len(fileV) != 0 {
			t.Fatalf("expected no violations for empty file list, got forbid=%+v allow=%+v files=%+v", forbidV, allowV, fileV)
		}
	})

	t.Run("skips excluded subdirectories in require_files filter mode", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "sub", "testdata", "fixture.go"), "package fixture\n")
		writeTestFile(t, filepath.Join(root, "vendor", "dep", "dep.go"), "package dep\n")
		writeTestFile(t, filepath.Join(root, ".hidden", "h.go"), "package hidden\n")
		writeTestFile(t, filepath.Join(root, "_draft", "d.go"), "package draft\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "features",
					Path:         root,
					RequireFiles: config.FileRule{Files: []string{"doc.go"}},
				},
			},
		}

		fileV, err := CheckRequireFilesForFiles(cfg, []string{
			filepath.Join(root, "sub", "testdata", "fixture.go"),
			filepath.Join(root, "vendor", "dep", "dep.go"),
			filepath.Join(root, ".hidden", "h.go"),
			filepath.Join(root, "_draft", "d.go"),
		})
		if err != nil {
			t.Fatalf("CheckRequireFilesForFiles: %v", err)
		}
		if len(fileV) != 0 {
			t.Fatalf("expected excluded dirs to be skipped, got %+v", fileV)
		}
	})

	t.Run("skips excluded subdirectories in import rule filter mode", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "testdata", "broken.go"), "not valid go {{{")
		writeTestFile(t, filepath.Join(root, "sub", "testdata", "fixture.go"), "package fixture\n\nimport \"os/exec\"\n")
		writeTestFile(t, filepath.Join(root, "vendor", "dep", "dep.go"), "package dep\n\nimport \"os/exec\"\n")
		writeTestFile(t, filepath.Join(root, ".hidden", "h.go"), "package hidden\n\nimport \"os/exec\"\n")
		writeTestFile(t, filepath.Join(root, "_draft", "d.go"), "package draft\n\nimport \"os/exec\"\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:          "domain",
					Path:          root,
					ForbidImports: config.ImportRule{Imports: []string{"os/exec"}},
					AllowImports:  config.ImportRule{Imports: []string{"context"}},
				},
			},
		}

		excluded := []string{
			filepath.Join(root, "testdata", "broken.go"),
			filepath.Join(root, "sub", "testdata", "fixture.go"),
			filepath.Join(root, "vendor", "dep", "dep.go"),
			filepath.Join(root, ".hidden", "h.go"),
			filepath.Join(root, "_draft", "d.go"),
		}
		forbidV, err := CheckForbidImportsForFiles(cfg, excluded)
		if err != nil {
			t.Fatalf("CheckForbidImportsForFiles: %v", err)
		}
		allowV, err := CheckAllowImportsForFiles(cfg, excluded)
		if err != nil {
			t.Fatalf("CheckAllowImportsForFiles: %v", err)
		}
		if len(forbidV) != 0 || len(allowV) != 0 {
			t.Fatalf("expected excluded dirs to be skipped, got forbid=%+v allow=%+v", forbidV, allowV)
		}
	})

	t.Run("skips untouched violating package directory and avoids parsing untouched broken files", func(t *testing.T) {
		root := t.TempDir()
		// Intentionally invalid Go syntax in an untouched file; filtered mode must not parse it.
		writeTestFile(t, filepath.Join(root, "broken.go"), "not valid go {{{")
		writeTestFile(t, filepath.Join(root, "clean.go"), "package pkg\n\nimport \"context\"\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:          "pkg",
					Path:          root,
					ForbidImports: config.ImportRule{Imports: []string{"os/exec"}},
					AllowImports:  config.ImportRule{Imports: []string{"context"}},
				},
			},
		}

		forbidV, err := CheckForbidImportsForFiles(cfg, []string{filepath.Join(root, "clean.go")})
		if err != nil {
			t.Fatalf("unexpected error (should not parse untouched broken.go): %v", err)
		}
		allowV, err := CheckAllowImportsForFiles(cfg, []string{filepath.Join(root, "clean.go")})
		if err != nil {
			t.Fatalf("unexpected error (should not parse untouched broken.go): %v", err)
		}
		if len(forbidV) != 0 || len(allowV) != 0 {
			t.Fatalf("expected no violations, got forbid=%+v allow=%+v", forbidV, allowV)
		}
	})
}

func TestPerRuleFixHints(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "svc.go"), `package svc

import (
	"os/exec"
	"net/http"
)
`)

	cfg := &config.Config{
		Version: 1,
		Layers: []config.Layer{
			{
				Name: "svc",
				Path: root,
				ForbidImports: config.ImportRule{
					Imports: []string{"os/exec"},
					FixHint: "Forbid hint.",
				},
				AllowImports: config.ImportRule{
					Imports: []string{"context"},
					FixHint: "Allow hint.",
				},
				RequireFiles: config.FileRule{
					Files:   []string{"doc.go"},
					FixHint: "Files hint.",
				},
				FixHint: "Layer hint.",
			},
		},
	}

	forbidV, err := CheckForbidImports(cfg)
	if err != nil {
		t.Fatalf("CheckForbidImports: %v", err)
	}
	if len(forbidV) != 1 || forbidV[0].FixHint != "Forbid hint." {
		t.Fatalf("forbid violations = %+v", forbidV)
	}

	allowV, err := CheckAllowImports(cfg)
	if err != nil {
		t.Fatalf("CheckAllowImports: %v", err)
	}
	if len(allowV) != 2 || allowV[0].FixHint != "Allow hint." {
		t.Fatalf("allow violations = %+v", allowV)
	}

	fileV, err := CheckRequireFiles(cfg)
	if err != nil {
		t.Fatalf("CheckRequireFiles: %v", err)
	}
	if len(fileV) != 1 || fileV[0].FixHint != "Files hint." {
		t.Fatalf("file violations = %+v", fileV)
	}
}

func TestRunEngine(t *testing.T) {
	t.Run("rejects nil config", func(t *testing.T) {
		if _, err := Run(nil, Options{}); err == nil {
			t.Fatal("expected error for nil config, got nil")
		}
	})

	t.Run("parses each touched file once across rules and overlapping layers", func(t *testing.T) {
		root := t.TempDir()
		domainDir := filepath.Join(root, "domain")
		writeTestFile(t, filepath.Join(domainDir, "user.go"), `package domain

import (
	"database/sql"
	"net/http"
)
`)
		writeTestFile(t, filepath.Join(domainDir, "user_test.go"), "package domain\n\nimport \"testing\"\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:    "domain",
					Path:    domainDir,
					FixHint: "Layer hint.",
					Example: "internal/domain/example.go",
					ForbidImports: config.ImportRule{
						Imports: []string{"database/sql"},
						FixHint: "Forbid hint.",
						Example: "internal/store/user_store.go",
					},
					AllowImports: config.ImportRule{
						Imports: []string{"context"},
					},
					RequireFiles: config.FileRule{
						Files: []string{"doc.go"},
					},
				},
				{
					Name: "all",
					Path: root,
					ForbidImports: config.ImportRule{
						Imports: []string{"net/http"},
					},
				},
			},
		}

		analyzer, err := golang.New(root)
		if err != nil {
			t.Fatalf("golang.New: %v", err)
		}
		cache := newImportCache(analyzer)
		violations, err := runWithCache(cfg, Options{}, cache)
		if err != nil {
			t.Fatalf("runWithCache: %v", err)
		}
		if cache.parseCount != 1 {
			t.Fatalf("parseCount = %d, want 1 (user.go should be parsed once across all rules and overlapping layers)", cache.parseCount)
		}

		want := []Violation{
			{
				Scope:   "domain",
				Rule:    RuleForbidImports,
				Subject: "database/sql",
				Message: `[domain] forbidden import "database/sql"`,
				File:    filepath.ToSlash(filepath.Join(domainDir, "user.go")),
				Line:    4,
				Col:     2,
				FixHint: "Forbid hint.",
				Example: "internal/store/user_store.go",
			},
			{
				Scope:   "all",
				Rule:    RuleForbidImports,
				Subject: "net/http",
				Message: `[all] forbidden import "net/http"`,
				File:    filepath.ToSlash(filepath.Join(domainDir, "user.go")),
				Line:    5,
				Col:     2,
			},
			{
				Scope:   "domain",
				Rule:    RuleAllowImports,
				Subject: "database/sql",
				Message: `[domain] import "database/sql" is not in allow_imports`,
				File:    filepath.ToSlash(filepath.Join(domainDir, "user.go")),
				Line:    4,
				Col:     2,
				FixHint: "Layer hint.",
				Example: "internal/domain/example.go",
			},
			{
				Scope:   "domain",
				Rule:    RuleAllowImports,
				Subject: "net/http",
				Message: `[domain] import "net/http" is not in allow_imports`,
				File:    filepath.ToSlash(filepath.Join(domainDir, "user.go")),
				Line:    5,
				Col:     2,
				FixHint: "Layer hint.",
				Example: "internal/domain/example.go",
			},
			{
				Scope:   "domain",
				Rule:    RuleRequireFiles,
				Subject: "doc.go",
				Message: `[domain] missing required file "doc.go"`,
				File:    filepath.ToSlash(domainDir),
				FixHint: "Layer hint.",
				Example: "internal/domain/example.go",
			},
		}
		if len(violations) != len(want) {
			t.Fatalf("got %d violations (%+v), want %d", len(violations), violations, len(want))
		}
		for i := range want {
			if violations[i] != want[i] {
				t.Errorf("violation[%d] = %+v, want %+v", i, violations[i], want[i])
			}
		}
	})

	t.Run("require_files only performs zero AST parses", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "broken.go"), "not valid go {{{")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:         "features",
					Path:         root,
					RequireFiles: config.FileRule{Files: []string{"doc.go"}},
				},
			},
		}

		analyzer, err := golang.New(root)
		if err != nil {
			t.Fatalf("golang.New: %v", err)
		}
		cache := newImportCache(analyzer)
		violations, err := runWithCache(cfg, Options{}, cache)
		if err != nil {
			t.Fatalf("runWithCache: %v", err)
		}
		if cache.parseCount != 0 {
			t.Fatalf("parseCount = %d, want 0", cache.parseCount)
		}
		if len(violations) != 1 || violations[0].Rule != RuleRequireFiles {
			t.Fatalf("unexpected violations: %+v", violations)
		}
	})

	t.Run("structured Changes skips deletions and respects active filter", func(t *testing.T) {
		root := t.TempDir()
		badFile := filepath.Join(root, "bad.go")
		cleanFile := filepath.Join(root, "clean.go")
		deletedFile := filepath.Join(root, "deleted.go")
		renamedFile := filepath.Join(root, "renamed.go")

		writeTestFile(t, badFile, "package pkg\n\nimport \"database/sql\"\n")
		writeTestFile(t, cleanFile, "package pkg\n\nimport \"context\"\n")
		writeTestFile(t, renamedFile, "package pkg\n\nimport \"database/sql\"\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:          "pkg",
					Path:          root,
					ForbidImports: config.ImportRule{Imports: []string{"database/sql"}},
				},
			},
		}

		// Delete-only change list skips walking the repo and ignores badFile.
		violations, err := Run(cfg, Options{
			FilterFiles: true,
			Changes: []FileChange{
				{Path: deletedFile, Status: ChangeDeleted},
			},
		})
		if err != nil {
			t.Fatalf("delete-only Run: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations for delete-only filter, got %+v", violations)
		}

		// Renamed file is checked while untouched badFile is ignored.
		violations, err = Run(cfg, Options{
			Changes: []FileChange{
				{Path: cleanFile, Status: ChangeModified},
				{OldPath: "old.go", Path: renamedFile, Status: ChangeRenamed},
				{Path: deletedFile, Status: ChangeDeleted},
			},
		})
		if err != nil {
			t.Fatalf("changes Run: %v", err)
		}
		if len(violations) != 1 || violations[0].File != filepath.ToSlash(renamedFile) {
			t.Fatalf("expected single violation on renamed file, got %+v", violations)
		}
	})
}

func boolPtr(v bool) *bool { return &v }

func TestGoModRelativeAndWildcardImports(t *testing.T) {
	t.Run("resolves module-relative paths, /* globs, and /... subtrees across rules", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "go.mod"), "module github.com/acme/accessible-mcp\n\ngo 1.24\n")
		writeTestFile(t, filepath.Join(root, "internal", "domain", "service.go"), `package domain

import (
	"context"
	"encoding/json"
	"github.com/acme/accessible-mcp/internal/a11y"
	"github.com/acme/accessible-mcp/internal/a11y/tree"
	"github.com/acme/accessible-mcp/internal/browser"
	"github.com/acme/accessible-mcp/internal/browser/cdp"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/cdproto/dom"
	"github.com/other/repo/internal/a11y"
)
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "domain",
					Path: filepath.Join(root, "internal", "domain"),
					ForbidImports: config.ImportRule{
						Imports: []string{
							"internal/browser",
							"github.com/chromedp/*",
						},
					},
					AllowImports: config.ImportRule{
						Imports: []string{
							"context",
							"encoding/*",
							"internal/a11y/...",
						},
					},
				},
			},
		}

		violations, err := Run(cfg, Options{RepoRoot: root})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}

		var gotForbid, gotAllow []string
		for _, v := range violations {
			switch v.Rule {
			case RuleForbidImports:
				gotForbid = append(gotForbid, v.Subject)
			case RuleAllowImports:
				gotAllow = append(gotAllow, v.Subject)
			}
		}

		wantForbid := []string{
			"github.com/acme/accessible-mcp/internal/browser",
			"github.com/acme/accessible-mcp/internal/browser/cdp",
			"github.com/chromedp/chromedp",
			"github.com/chromedp/cdproto/dom",
		}
		if strings.Join(gotForbid, ",") != strings.Join(wantForbid, ",") {
			t.Errorf("forbid subjects = %v, want %v", gotForbid, wantForbid)
		}

		wantAllow := []string{
			"github.com/acme/accessible-mcp/internal/browser",
			"github.com/acme/accessible-mcp/internal/browser/cdp",
			"github.com/chromedp/chromedp",
			"github.com/chromedp/cdproto/dom",
			"github.com/other/repo/internal/a11y",
		}
		if strings.Join(gotAllow, ",") != strings.Join(wantAllow, ",") {
			t.Errorf("allow subjects = %v, want %v", gotAllow, wantAllow)
		}
	})

	t.Run("distinguishes /* subpackages from /... subtree and supports . and single-segment globs", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "go.mod"), "module github.com/acme/app\n\ngo 1.24\n")
		writeTestFile(t, filepath.Join(root, "internal", "svc", "svc.go"), `package svc

import (
	"github.com/acme/app"
	"github.com/acme/app/internal/foo"
	"github.com/acme/app/internal/foo/bar"
	"github.com/acme/app/internal/sub/mock"
	"github.com/acme/app/pkg"
	"github.com/acme/app/pkg/sub"
)
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "svc",
					Path: filepath.Join(root, "internal", "svc"),
					AllowImports: config.ImportRule{
						Imports: []string{
							".",
							"internal/foo/*",
							"internal/*/mock",
							"pkg/...",
						},
					},
				},
			},
		}

		violations, err := Run(cfg, Options{RepoRoot: root})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		// Only internal/foo itself is not matched by internal/foo/* (which matches subpackages only).
		if len(violations) != 1 || violations[0].Subject != "github.com/acme/app/internal/foo" {
			t.Fatalf("got violations = %+v, want only github.com/acme/app/internal/foo", violations)
		}
	})

	t.Run("forbid_imports with /* works without go.mod and malformed go.mod returns error", func(t *testing.T) {
		noModRoot := t.TempDir()
		writeTestFile(t, filepath.Join(noModRoot, "pkg", "a.go"), `package pkg

import (
	"github.com/chromedp/cdproto/dom"
	"github.com/example/app/internal/secret/db"
)
`)
		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "pkg",
					Path: filepath.Join(noModRoot, "pkg"),
					ForbidImports: config.ImportRule{
						Imports: []string{"github.com/chromedp/*", "internal/*"},
					},
				},
			},
		}
		violations, err := Run(cfg, Options{RepoRoot: noModRoot})
		if err != nil {
			t.Fatalf("Run without go.mod: %v", err)
		}
		if len(violations) != 2 {
			t.Fatalf("expected 2 violations without go.mod, got %+v", violations)
		}

		badModRoot := t.TempDir()
		writeTestFile(t, filepath.Join(badModRoot, "go.mod"), "go 1.24\n")
		writeTestFile(t, filepath.Join(badModRoot, "pkg", "a.go"), "package pkg\n")
		if _, err := Run(cfg, Options{RepoRoot: badModRoot}); err == nil || !strings.Contains(err.Error(), "go.mod") {
			t.Fatalf("expected malformed go.mod error, got %v", err)
		}
	})
}

func TestAllowInternalImports(t *testing.T) {
	t.Run("empty allowlist rejects all internal imports while allowing stdlib and third-party", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "go.mod"), "module github.com/acme/accessible-mcp\n\ngo 1.24\n")
		writeTestFile(t, filepath.Join(root, "internal", "a11y", "tree.go"), `package a11y

import (
	"context"
	"fmt"
	"go.yaml.in/yaml/v4"
	"github.com/acme/accessible-mcp/internal/httpapi"
)
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "a11y",
					Path: filepath.Join(root, "internal", "a11y"),
					AllowInternalImports: config.ImportRule{
						Imports: []string{},
						FixHint: "internal/a11y must not import other internal packages.",
					},
				},
			},
		}

		violations, err := Run(cfg, Options{RepoRoot: root})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(violations) != 1 {
			t.Fatalf("expected 1 violation, got %+v", violations)
		}
		v := violations[0]
		if v.Rule != RuleAllowInternalImports || v.Subject != "github.com/acme/accessible-mcp/internal/httpapi" || v.FixHint != "internal/a11y must not import other internal packages." {
			t.Fatalf("unexpected violation: %+v", v)
		}
	})

	t.Run("module-relative and glob entries block newly added internal packages", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "go.mod"), "module github.com/acme/accessible-mcp\n\ngo 1.24\n")
		writeTestFile(t, filepath.Join(root, "internal", "config", "config.go"), `package config

import (
	"os"
	"github.com/acme/accessible-mcp/internal/a11y"
	"github.com/acme/accessible-mcp/internal/shared/types"
	"github.com/acme/accessible-mcp/internal/httpapi"
)
`)

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name: "config",
					Path: filepath.Join(root, "internal", "config"),
					AllowInternalImports: config.ImportRule{
						Imports: []string{"internal/a11y", "internal/shared/*"},
					},
				},
			},
		}

		violations, err := Run(cfg, Options{RepoRoot: root})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(violations) != 1 || violations[0].Subject != "github.com/acme/accessible-mcp/internal/httpapi" {
			t.Fatalf("expected only internal/httpapi violation, got %+v", violations)
		}
	})

	t.Run("returns error when allow_internal_imports is active without go.mod", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "internal", "a11y", "a11y.go"), "package a11y\n")

		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:                 "a11y",
					Path:                 filepath.Join(root, "internal", "a11y"),
					AllowInternalImports: config.ImportRule{Imports: []string{}},
				},
			},
		}

		_, err := Run(cfg, Options{RepoRoot: root})
		if err == nil || !strings.Contains(err.Error(), "allow_internal_imports") {
			t.Fatalf("expected error for missing go.mod with allow_internal_imports, got %v", err)
		}
	})
}

func TestIgnoreTestsScoping(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "internal", "domain", "domain.go"), "package domain\n\nimport \"context\"\n")
	writeTestFile(t, filepath.Join(root, "internal", "domain", "domain_test.go"), "package domain\n\nimport \"net/http/httptest\"\n")
	writeTestFile(t, filepath.Join(root, "internal", "strict", "strict.go"), "package strict\n\nimport \"context\"\n")
	writeTestFile(t, filepath.Join(root, "internal", "strict", "strict_test.go"), "package strict\n\nimport \"net/http/httptest\"\n")

	t.Run("default skips test files", func(t *testing.T) {
		cfg := &config.Config{
			Version: 1,
			Layers: []config.Layer{
				{
					Name:          "domain",
					Path:          filepath.Join(root, "internal", "domain"),
					ForbidImports: config.ImportRule{Imports: []string{"net/http"}},
				},
			},
		}
		violations, err := Run(cfg, Options{RepoRoot: root})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(violations) != 0 {
			t.Fatalf("expected no violations by default, got %+v", violations)
		}
	})

	t.Run("global ignore_tests false checks test files while per-layer true overrides", func(t *testing.T) {
		cfg := &config.Config{
			Version:     1,
			IgnoreTests: boolPtr(false),
			Layers: []config.Layer{
				{
					Name:          "domain",
					Path:          filepath.Join(root, "internal", "domain"),
					IgnoreTests:   boolPtr(true),
					ForbidImports: config.ImportRule{Imports: []string{"net/http"}},
				},
				{
					Name:          "strict",
					Path:          filepath.Join(root, "internal", "strict"),
					ForbidImports: config.ImportRule{Imports: []string{"net/http"}},
				},
			},
		}

		violations, err := Run(cfg, Options{RepoRoot: root})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(violations) != 1 || violations[0].Scope != "strict" || !strings.HasSuffix(violations[0].File, "strict_test.go") {
			t.Fatalf("expected single violation in strict_test.go, got %+v", violations)
		}

		// Also verify in filtered mode.
		violations, err = Run(cfg, Options{
			RepoRoot: root,
			Files: []string{
				filepath.Join(root, "internal", "domain", "domain_test.go"),
				filepath.Join(root, "internal", "strict", "strict_test.go"),
			},
		})
		if err != nil {
			t.Fatalf("Run filtered: %v", err)
		}
		if len(violations) != 1 || violations[0].Scope != "strict" {
			t.Fatalf("expected single violation in filtered mode, got %+v", violations)
		}
	})

	t.Run("per-layer ignore_tests false overrides global true", func(t *testing.T) {
		cfg := &config.Config{
			Version:     1,
			IgnoreTests: boolPtr(true),
			Layers: []config.Layer{
				{
					Name:          "domain",
					Path:          filepath.Join(root, "internal", "domain"),
					ForbidImports: config.ImportRule{Imports: []string{"net/http"}},
				},
				{
					Name:          "strict",
					Path:          filepath.Join(root, "internal", "strict"),
					IgnoreTests:   boolPtr(false),
					ForbidImports: config.ImportRule{Imports: []string{"net/http"}},
				},
			},
		}

		violations, err := Run(cfg, Options{RepoRoot: root})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(violations) != 1 || violations[0].Scope != "strict" {
			t.Fatalf("expected single violation in strict, got %+v", violations)
		}
	})
}

type mockLangAnalyzer struct {
	modulePath string
	imports    map[string][]lang.Import
}

func (m mockLangAnalyzer) Name() string       { return "mock" }
func (m mockLangAnalyzer) ModulePath() string { return m.modulePath }
func (m mockLangAnalyzer) SkipDirs() []string { return []string{"node_modules", ".*"} }
func (m mockLangAnalyzer) IsSourceFile(p string) bool {
	return strings.HasSuffix(p, ".mock")
}
func (m mockLangAnalyzer) IsTestFile(p string) bool {
	return strings.HasSuffix(p, ".test.mock")
}
func (m mockLangAnalyzer) ParseImports(p string) ([]lang.Import, error) {
	return m.imports[filepath.Base(p)], nil
}

func TestPluggableLangAnalyzerSeam(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "src", "app.mock"), "mock source")
	writeTestFile(t, filepath.Join(root, "src", "app.test.mock"), "mock test")
	writeTestFile(t, filepath.Join(root, "src", "node_modules", "dep.mock"), "ignored")

	analyzer := mockLangAnalyzer{
		modulePath: "@acme/app",
		imports: map[string][]lang.Import{
			"app.mock":      {{Path: "@acme/app/internal/secret", Line: 2, Col: 1}},
			"app.test.mock": {{Path: "forbidden/pkg", Line: 1, Col: 1}},
			"dep.mock":      {{Path: "forbidden/pkg", Line: 1, Col: 1}},
		},
	}

	cfg := &config.Config{
		Version: 1,
		Layers: []config.Layer{
			{
				Name:                 "src",
				Path:                 filepath.Join(root, "src"),
				ForbidImports:        config.ImportRule{Imports: []string{"forbidden/pkg"}},
				AllowInternalImports: config.ImportRule{Imports: []string{}},
				RequireFiles:         config.FileRule{Files: []string{"README.md"}},
			},
		},
	}

	violations, err := Run(cfg, Options{Analyzer: analyzer})
	if err != nil {
		t.Fatalf("Run with mock analyzer: %v", err)
	}
	if len(violations) != 2 {
		t.Fatalf("expected 2 violations (allow_internal_imports + require_files), got %+v", violations)
	}
	if violations[0].Rule != RuleAllowInternalImports || violations[0].Subject != "@acme/app/internal/secret" {
		t.Errorf("violation[0] = %+v, want allow_internal_imports", violations[0])
	}
	if violations[1].Rule != RuleRequireFiles || violations[1].Subject != "README.md" {
		t.Errorf("violation[1] = %+v, want require_files", violations[1])
	}
}
