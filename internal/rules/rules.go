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
	"sort"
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
	return checkForbidImports(cfg, nil)
}

// CheckForbidImportsForFiles behaves like CheckForbidImports, but only inspects
// the specified file paths instead of walking each layer directory.
func CheckForbidImportsForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	return checkForbidImports(cfg, newFileFilter(files))
}

func checkForbidImports(cfg *config.Config, filter *fileFilter) ([]Violation, error) {
	var violations []Violation
	fset := token.NewFileSet()

	for _, layer := range cfg.Layers {
		if len(layer.ForbidImports.Imports) == 0 {
			continue
		}

		fixHint := layer.ForbidImports.FixHintOr(layer.FixHint)
		err := walkLayerImports(fset, layer.Path, filter, func(path string, imp *ast.ImportSpec, impPath string) {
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
	return checkAllowImports(cfg, nil)
}

// CheckAllowImportsForFiles behaves like CheckAllowImports, but only inspects
// the specified file paths instead of walking each layer directory.
func CheckAllowImportsForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	return checkAllowImports(cfg, newFileFilter(files))
}

func checkAllowImports(cfg *config.Config, filter *fileFilter) ([]Violation, error) {
	var violations []Violation
	fset := token.NewFileSet()

	for _, layer := range cfg.Layers {
		if !layer.AllowImports.IsActive() {
			continue
		}

		fixHint := layer.AllowImports.FixHintOr(layer.FixHint)
		err := walkLayerImports(fset, layer.Path, filter, func(path string, imp *ast.ImportSpec, impPath string) {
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

// fileFilter holds a deduplicated, sorted list of normalized file paths.
// A nil *fileFilter disables filtering and walks entire layer directories.
type fileFilter struct {
	files []string
}

func newFileFilter(files []string) *fileFilter {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	seen := make(map[string]struct{}, len(files))
	normalized := make([]string, 0, len(files))
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		clean := normalizeFilterPath(f, cwd)
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		normalized = append(normalized, clean)
	}
	sort.Strings(normalized)
	return &fileFilter{files: normalized}
}

func normalizeFilterPath(path, cwd string) string {
	clean := filepath.Clean(filepath.FromSlash(path))
	if filepath.IsAbs(clean) && cwd != "" {
		if rel, err := filepath.Rel(cwd, clean); err == nil && isWithinRel(rel) {
			return rel
		}
	}
	return clean
}

func relUnderDir(path, root string) (string, bool) {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil || !isWithinRel(rel) {
		return "", false
	}
	return rel, true
}

func isWithinRel(rel string) bool {
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasSkippedSegment(rel string) bool {
	if rel == "." || rel == "" {
		return false
	}
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if shouldSkipDir(seg) {
			return true
		}
	}
	return false
}

func walkLayerImports(fset *token.FileSet, root string, filter *fileFilter, fn func(path string, imp *ast.ImportSpec, impPath string)) error {
	root = filepath.Clean(root)
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	checkFile := func(path string) error {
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
	}

	if filter != nil {
		for _, f := range filter.files {
			rel, ok := relUnderDir(f, root)
			if !ok || hasSkippedSegment(filepath.Dir(rel)) {
				continue
			}
			info, err := os.Stat(f)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if info.IsDir() {
				continue
			}
			if err := checkFile(f); err != nil {
				return err
			}
		}
		return nil
	}

	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		return checkFile(path)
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
	return checkRequireFiles(cfg, nil)
}

// CheckRequireFilesForFiles behaves like CheckRequireFiles, but only inspects
// package directories containing the specified files instead of walking each
// layer directory.
func CheckRequireFilesForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	return checkRequireFiles(cfg, newFileFilter(files))
}

func checkRequireFiles(cfg *config.Config, filter *fileFilter) ([]Violation, error) {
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

		checkDir := func(path string) error {
			entries, err := os.ReadDir(path)
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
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
		}

		if filter != nil {
			seenDirs := make(map[string]struct{})
			var dirs []string
			for _, f := range filter.files {
				dir := filepath.Dir(f)
				rel, ok := relUnderDir(dir, root)
				if !ok || hasSkippedSegment(rel) {
					continue
				}
				if _, seen := seenDirs[dir]; seen {
					continue
				}
				seenDirs[dir] = struct{}{}
				dirs = append(dirs, dir)
			}
			sort.Strings(dirs)
			for _, dir := range dirs {
				if err := checkDir(dir); err != nil {
					return nil, err
				}
			}
			continue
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
			return checkDir(path)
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
