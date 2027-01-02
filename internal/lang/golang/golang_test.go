package golang

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/taylortyler-1/curb/internal/lang"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestAnalyzerFileAndDirClassification(t *testing.T) {
	a, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if a.Name() != "go" {
		t.Fatalf("Name() = %q, want %q", a.Name(), "go")
	}

	sourceCases := []struct {
		path   string
		source bool
		test   bool
	}{
		{path: "main.go", source: true, test: false},
		{path: "internal/domain/user.go", source: true, test: false},
		{path: "internal/domain/user_test.go", source: true, test: true},
		{path: "README.md", source: false, test: false},
		{path: "file.go.bak", source: false, test: false},
		{path: ".go", source: false, test: false},
	}
	for _, tc := range sourceCases {
		if got := a.IsSourceFile(tc.path); got != tc.source {
			t.Errorf("IsSourceFile(%q) = %v, want %v", tc.path, got, tc.source)
		}
		if got := a.IsTestFile(tc.path); got != tc.test {
			t.Errorf("IsTestFile(%q) = %v, want %v", tc.path, got, tc.test)
		}
	}

	dirCases := []struct {
		dir  string
		skip bool
	}{
		{dir: "testdata", skip: true},
		{dir: "vendor", skip: true},
		{dir: ".git", skip: true},
		{dir: ".hidden", skip: true},
		{dir: "_draft", skip: true},
		{dir: "internal", skip: false},
		{dir: "pkg_v2", skip: false},
	}
	for _, tc := range dirCases {
		if got := lang.ShouldSkipDir(a, tc.dir); got != tc.skip {
			t.Errorf("ShouldSkipDir(%q) = %v, want %v", tc.dir, got, tc.skip)
		}
	}
}

func TestAnalyzerParseImports(t *testing.T) {
	t.Run("extracts standard, aliased, blank, and dot imports with positions", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "sample.go")
		writeFile(t, src, `package sample

import (
	"context"
	alias "net/http"
	_ "database/sql"
	. "fmt"
	"github.com/example/app/internal/domain"
)
`)
		a, err := New(root)
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		got, err := a.ParseImports(src)
		if err != nil {
			t.Fatalf("ParseImports: %v", err)
		}

		want := []lang.Import{
			{Path: "context", Alias: "", Line: 4, Col: 2},
			{Path: "net/http", Alias: "alias", Line: 5, Col: 2},
			{Path: "database/sql", Alias: "_", Line: 6, Col: 2},
			{Path: "fmt", Alias: ".", Line: 7, Col: 2},
			{Path: "github.com/example/app/internal/domain", Alias: "", Line: 8, Col: 2},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ParseImports = %+v, want %+v", got, want)
		}
	})

	t.Run("returns error on invalid syntax", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "broken.go")
		writeFile(t, src, "not valid go {{{")

		a, err := New(root)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if _, err := a.ParseImports(src); err == nil {
			t.Fatal("expected parse error, got nil")
		}
	})
}

func TestNewGoModParsing(t *testing.T) {
	t.Run("missing go.mod succeeds with empty module path", func(t *testing.T) {
		a, err := New(t.TempDir())
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if a.ModulePath() != "" {
			t.Fatalf("ModulePath() = %q, want empty", a.ModulePath())
		}
		if lang.ModulePathOf(a) != "" {
			t.Fatalf("ModulePathOf = %q, want empty", lang.ModulePathOf(a))
		}
	})

	validCases := []struct {
		name  string
		goMod string
		want  string
	}{
		{
			name:  "standard module directive",
			goMod: "module github.com/taylortyler-1/curb\n\ngo 1.24\n",
			want:  "github.com/taylortyler-1/curb",
		},
		{
			name:  "comments, blank lines, tabs, and inline comment",
			goMod: "// header comment\n\n\tmodule\texample.com/acme/service // comment\n\ngo 1.24\n",
			want:  "example.com/acme/service",
		},
		{
			name:  "double-quoted module path with comment",
			goMod: "module \"example.com/acme/service\" // comment\n",
			want:  "example.com/acme/service",
		},
		{
			name:  "raw-quoted module path",
			goMod: "module `example.com/raw/mod`\n",
			want:  "example.com/raw/mod",
		},
		{
			name:  "utf8 bom prefix",
			goMod: "\ufeffmodule example.com/bom\n",
			want:  "example.com/bom",
		},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "go.mod"), tc.goMod)
			a, err := New(root)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			if a.ModulePath() != tc.want {
				t.Fatalf("ModulePath() = %q, want %q", a.ModulePath(), tc.want)
			}
		})
	}

	invalidCases := []struct {
		name    string
		goMod   string
		wantErr string
	}{
		{
			name:    "empty go.mod",
			goMod:   "\n// just a comment\n",
			wantErr: "missing module directive",
		},
		{
			name:    "missing module path",
			goMod:   "module   // missing\n",
			wantErr: "missing module path",
		},
		{
			name:    "empty quoted module path",
			goMod:   "module \"\"\n",
			wantErr: "empty module path",
		},
		{
			name:    "unterminated quote",
			goMod:   "module \"example.com/app\n",
			wantErr: "unterminated quoted module path",
		},
		{
			name:    "extra tokens",
			goMod:   "module example.com/app extra\n",
			wantErr: "unexpected trailing tokens",
		},
		{
			name:    "duplicate module directive",
			goMod:   "module example.com/a\nmodule example.com/b\n",
			wantErr: "duplicate module directive",
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "go.mod"), tc.goMod)
			_, err := New(root)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}
