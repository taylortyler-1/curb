package rules

import (
	"errors"
	"fmt"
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

const (
	RuleForbidImports = "forbid_imports"
	RuleAllowImports  = "allow_imports"
	RuleRequireFiles  = "require_files"
)

// Violation is the uniform, self-describing finding record emitted by all
// curb rules and shared across output formatters, baselines, and waivers.
type Violation struct {
	Scope   string
	Rule    string
	Subject string
	Message string
	File    string
	Line    int
	Col     int
	FixHint string
	Example string
}

// ChangeStatus classifies how a file changed in a diff.
type ChangeStatus string

const (
	ChangeAdded    ChangeStatus = "added"
	ChangeModified ChangeStatus = "modified"
	ChangeDeleted  ChangeStatus = "deleted"
	ChangeRenamed  ChangeStatus = "renamed"
)

// FileChange describes a single touched file in a diff or working tree.
// For renames, Path is the destination path and OldPath is the source path.
type FileChange struct {
	Path    string
	OldPath string
	Status  ChangeStatus
}

// Options configures a single rules.Run evaluation pass.
type Options struct {
	// FilterFiles limits rule evaluation to Files and non-deleted Changes
	// instead of walking entire layer directories. Filtering is also active
	// whenever Files or Changes is non-empty.
	FilterFiles bool
	// Files lists explicitly targeted file paths (for example from --files).
	Files []string
	// Changes lists structured diff changes (for example from --staged or
	// --changed). Deleted entries are skipped by import and file-layout rules
	// while remaining available to future diff-aware guards.
	Changes []FileChange
}

func (o Options) filterActive() bool {
	return o.FilterFiles || len(o.Files) > 0 || len(o.Changes) > 0
}

func (o Options) effectiveFiles() []string {
	if len(o.Files) == 0 && len(o.Changes) == 0 {
		return nil
	}
	files := make([]string, 0, len(o.Files)+len(o.Changes))
	files = append(files, o.Files...)
	for _, c := range o.Changes {
		if c.Status == ChangeDeleted {
			continue
		}
		files = append(files, c.Path)
	}
	return files
}

// Run evaluates all configured rules in a single pass, parsing each touched
// Go source file at most once for AST/import rules and keeping directory-based
// file rules decoupled from language parsing.
func Run(cfg *config.Config, opts Options) ([]Violation, error) {
	return runWithCache(cfg, opts, newImportCache())
}

func runWithCache(cfg *config.Config, opts Options, cache *importCache) ([]Violation, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}

	var filter *fileFilter
	if opts.filterActive() {
		files := opts.effectiveFiles()
		if len(files) == 0 {
			return nil, nil
		}
		filter = newFileFilter(files)
		if len(filter.files) == 0 {
			return nil, nil
		}
	}

	importViolations, err := runImportRules(cfg, filter, cache, true, true)
	if err != nil {
		return nil, err
	}

	fileViolations, err := checkRequireFiles(cfg, filter)
	if err != nil {
		return nil, err
	}

	violations := make([]Violation, 0, len(importViolations)+len(fileViolations))
	violations = append(violations, importViolations...)
	violations = append(violations, fileViolations...)
	return violations, nil
}

type parsedImport struct {
	path string
	line int
	col  int
}

type parsedFile struct {
	path    string
	imports []parsedImport
}

type importCache struct {
	fset       *token.FileSet
	files      map[string]*parsedFile
	parseCount int
}

func newImportCache() *importCache {
	return &importCache{
		fset:  token.NewFileSet(),
		files: make(map[string]*parsedFile),
	}
}

func (c *importCache) parse(path string) (*parsedFile, error) {
	clean := filepath.Clean(path)
	if pf, ok := c.files[clean]; ok {
		return pf, nil
	}

	c.parseCount++
	file, err := parser.ParseFile(c.fset, clean, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", clean, err)
	}

	imports := make([]parsedImport, 0, len(file.Imports))
	for _, imp := range file.Imports {
		impPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		pos := c.fset.Position(imp.Pos())
		imports = append(imports, parsedImport{
			path: impPath,
			line: pos.Line,
			col:  pos.Column,
		})
	}

	pf := &parsedFile{
		path:    filepath.ToSlash(clean),
		imports: imports,
	}
	c.files[clean] = pf
	return pf, nil
}

func CheckForbidImports(cfg *config.Config) ([]Violation, error) {
	return runImportRules(cfg, nil, newImportCache(), true, false)
}

// CheckForbidImportsForFiles behaves like CheckForbidImports, but only inspects
// the specified file paths instead of walking each layer directory.
func CheckForbidImportsForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	return runImportRules(cfg, newFileFilter(files), newImportCache(), true, false)
}

// CheckAllowImports checks that every non-test Go file under each layer with
// an active allow_imports rule only imports packages matching the allowlist.
// Entries match exact import paths unless suffixed with "/...", which matches
// the package and all of its subpackages.
func CheckAllowImports(cfg *config.Config) ([]Violation, error) {
	return runImportRules(cfg, nil, newImportCache(), false, true)
}

// CheckAllowImportsForFiles behaves like CheckAllowImports, but only inspects
// the specified file paths instead of walking each layer directory.
func CheckAllowImportsForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	return runImportRules(cfg, newFileFilter(files), newImportCache(), false, true)
}

func runImportRules(cfg *config.Config, filter *fileFilter, cache *importCache, checkForbid, checkAllow bool) ([]Violation, error) {
	var (
		forbidViolations []Violation
		allowViolations  []Violation
	)

	for _, layer := range cfg.Layers {
		forbidActive := checkForbid && len(layer.ForbidImports.Imports) > 0
		allowActive := checkAllow && layer.AllowImports.IsActive()
		if !forbidActive && !allowActive {
			continue
		}

		forbidMeta := layer.ForbidImports.Meta().WithDefaults(layer.Meta())
		allowMeta := layer.AllowImports.Meta().WithDefaults(layer.Meta())

		err := walkLayerGoFiles(layer.Path, filter, func(path string) error {
			pf, err := cache.parse(path)
			if err != nil {
				return err
			}
			for _, imp := range pf.imports {
				if forbidActive && isForbidden(imp.path, layer.ForbidImports.Imports) {
					forbidViolations = append(forbidViolations, Violation{
						Scope:   layer.Name,
						Rule:    RuleForbidImports,
						Subject: imp.path,
						Message: fmt.Sprintf("[%s] forbidden import %q", layer.Name, imp.path),
						File:    pf.path,
						Line:    imp.line,
						Col:     imp.col,
						FixHint: forbidMeta.FixHint,
						Example: forbidMeta.Example,
					})
				}
				if allowActive && !isAllowed(imp.path, layer.AllowImports.Imports) {
					allowViolations = append(allowViolations, Violation{
						Scope:   layer.Name,
						Rule:    RuleAllowImports,
						Subject: imp.path,
						Message: fmt.Sprintf("[%s] import %q is not in allow_imports", layer.Name, imp.path),
						File:    pf.path,
						Line:    imp.line,
						Col:     imp.col,
						FixHint: allowMeta.FixHint,
						Example: allowMeta.Example,
					})
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	violations := make([]Violation, 0, len(forbidViolations)+len(allowViolations))
	violations = append(violations, forbidViolations...)
	violations = append(violations, allowViolations...)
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

func walkLayerGoFiles(root string, filter *fileFilter, fn func(path string) error) error {
	root = filepath.Clean(root)
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	visitFile := func(path string) error {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		return fn(path)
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
			if err := visitFile(f); err != nil {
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
		return visitFile(path)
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

		meta := layer.RequireFiles.Meta().WithDefaults(layer.Meta())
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
						Scope:   layer.Name,
						Rule:    RuleRequireFiles,
						Subject: pattern,
						Message: fmt.Sprintf("[%s] missing required file %q", layer.Name, pattern),
						File:    filepath.ToSlash(path),
						FixHint: meta.FixHint,
						Example: meta.Example,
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
