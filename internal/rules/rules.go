package rules

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/taylortyler-1/curb/internal/config"
)

type Violation struct {
	File        string
	Line        int
	Col         int
	Layer       string
	Rule        string
	Import      string
	MissingFile string
	FixHint     string
}

func CheckForbidImports(cfg *config.Config) ([]Violation, error) {
	var violations []Violation
	fset := token.NewFileSet()

	for _, layer := range cfg.Layers {
		if len(layer.ForbidImports.Imports) == 0 {
			continue
		}

		fixHint := layer.ForbidImports.FixHintOr(layer.FixHint)
		err := walkLayerImports(fset, layer.Path, func(path string, imp *ast.ImportSpec, impPath string) {
			if isForbidden(impPath, layer.ForbidImports.Imports) {
				pos := fset.Position(imp.Pos())
				violations = append(violations, Violation{
					File:    filepath.ToSlash(path),
					Line:    pos.Line,
					Col:     pos.Column,
					Layer:   layer.Name,
					Rule:    "forbid_imports",
					Import:  impPath,
					FixHint: fixHint,
				})
			}
		})
		if err != nil {
			return nil, err
		}
	}

	return violations, nil
}

// CheckAllowImports checks that every non-test Go file under each layer with
// an active allow_imports rule only imports packages matching the allowlist.
// Entries match exact import paths unless suffixed with "/...", which matches
// the package and all of its subpackages.
func CheckAllowImports(cfg *config.Config) ([]Violation, error) {
	var violations []Violation
	fset := token.NewFileSet()

	for _, layer := range cfg.Layers {
		if !layer.AllowImports.IsActive() {
			continue
		}

		fixHint := layer.AllowImports.FixHintOr(layer.FixHint)
		err := walkLayerImports(fset, layer.Path, func(path string, imp *ast.ImportSpec, impPath string) {
			if !isAllowed(impPath, layer.AllowImports.Imports) {
				pos := fset.Position(imp.Pos())
				violations = append(violations, Violation{
					File:    filepath.ToSlash(path),
					Line:    pos.Line,
					Col:     pos.Column,
					Layer:   layer.Name,
					Rule:    "allow_imports",
					Import:  impPath,
					FixHint: fixHint,
				})
			}
		})
		if err != nil {
			return nil, err
		}
	}

	return violations, nil
}

func walkLayerImports(fset *token.FileSet, root string, fn func(path string, imp *ast.ImportSpec, impPath string)) error {
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return nil
	}

	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", path, err)
		}

		for _, imp := range file.Imports {
			impPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			fn(path, imp, impPath)
		}

		return nil
	})
}

func isForbidden(impPath string, forbidden []string) bool {
	for _, f := range forbidden {
		f = strings.TrimSuffix(f, "/")
		if impPath == f || strings.HasPrefix(impPath, f+"/") {
			return true
		}
		if strings.Contains(impPath, "/"+f+"/") || strings.HasSuffix(impPath, "/"+f) {
			return true
		}
	}
	return false
}

func isAllowed(impPath string, allowed []string) bool {
	for _, a := range allowed {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if base, ok := strings.CutSuffix(a, "/..."); ok {
			base = strings.TrimSuffix(base, "/")
			if base != "" && (impPath == base || strings.HasPrefix(impPath, base+"/")) {
				return true
			}
			continue
		}
		if impPath == strings.TrimSuffix(a, "/") {
			return true
		}
	}
	return false
}

// CheckRequireFiles checks that every Go package directory under each layer
// contains files matching all configured require_files names or glob patterns.
// It inspects directory entries only and performs no AST parsing.
func CheckRequireFiles(cfg *config.Config) ([]Violation, error) {
	var violations []Violation

	for _, layer := range cfg.Layers {
		if len(layer.RequireFiles.Files) == 0 {
			continue
		}

		for _, pattern := range layer.RequireFiles.Files {
			if strings.TrimSpace(pattern) == "" {
				return nil, fmt.Errorf("layer %q has empty require_files pattern", layer.Name)
			}
			if _, err := filepath.Match(pattern, ""); err != nil {
				return nil, fmt.Errorf("layer %q invalid require_files pattern %q: %w", layer.Name, pattern, err)
			}
		}

		fixHint := layer.RequireFiles.FixHintOr(layer.FixHint)
		root := filepath.Clean(layer.Path)
		info, err := os.Stat(root)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("layer %q path %q is not a directory", layer.Name, layer.Path)
		}

		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			if path != root && shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}

			entries, err := os.ReadDir(path)
			if err != nil {
				return err
			}

			var files []string
			hasGoFile := false
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				name := entry.Name()
				files = append(files, name)
				if strings.HasSuffix(name, ".go") {
					hasGoFile = true
				}
			}
			if !hasGoFile {
				return nil
			}

			for _, pattern := range layer.RequireFiles.Files {
				matched, err := hasMatchingFile(files, pattern)
				if err != nil {
					return fmt.Errorf("layer %q matching %q in %s: %w", layer.Name, pattern, path, err)
				}
				if !matched {
					violations = append(violations, Violation{
						File:        filepath.ToSlash(path),
						Layer:       layer.Name,
						Rule:        "require_files",
						MissingFile: pattern,
						FixHint:     fixHint,
					})
				}
			}

			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	return violations, nil
}

func shouldSkipDir(name string) bool {
	return name == "testdata" ||
		name == "vendor" ||
		strings.HasPrefix(name, ".") ||
		strings.HasPrefix(name, "_")
}

func hasMatchingFile(files []string, pattern string) (bool, error) {
	for _, f := range files {
		ok, err := filepath.Match(pattern, f)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}
