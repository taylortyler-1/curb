package rules

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/taylortyler-1/curb/internal/config"
	"github.com/taylortyler-1/curb/internal/lang"
	"github.com/taylortyler-1/curb/internal/lang/golang"
)

const (
	RuleForbidImports        = "forbid_imports"
	RuleAllowImports         = "allow_imports"
	RuleAllowInternalImports = "allow_internal_imports"
	RuleRequireFiles         = "require_files"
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
	// RepoRoot is the repository root used to initialize the default language
	// analyzer (for example, to read go.mod once). Defaults to "." when empty.
	RepoRoot string
	// Analyzer overrides the default language analyzer when non-nil.
	Analyzer lang.Analyzer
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

func resolveAnalyzer(opts Options) (lang.Analyzer, error) {
	if opts.Analyzer != nil {
		return opts.Analyzer, nil
	}
	return golang.New(opts.RepoRoot)
}

// Run evaluates all configured rules in a single pass, parsing each touched
// source file at most once for AST/import rules and keeping directory-based
// file rules decoupled from language parsing.
func Run(cfg *config.Config, opts Options) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(opts)
	if err != nil {
		return nil, err
	}
	return runWithCache(cfg, opts, newImportCache(analyzer))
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

	importViolations, err := runImportRules(cfg, filter, cache, true, true, true)
	if err != nil {
		return nil, err
	}

	fileViolations, err := checkRequireFiles(cfg, filter, cache.analyzer)
	if err != nil {
		return nil, err
	}

	return slices.Concat(importViolations, fileViolations), nil
}

type parsedFile struct {
	path    string
	imports []lang.Import
}

type importCache struct {
	analyzer   lang.Analyzer
	files      map[string]*parsedFile
	parseCount int
}

func newImportCache(analyzer lang.Analyzer) *importCache {
	return &importCache{
		analyzer: analyzer,
		files:    make(map[string]*parsedFile),
	}
}

func (c *importCache) parse(filePath string) (*parsedFile, error) {
	clean := filepath.Clean(filePath)
	if pf, ok := c.files[clean]; ok {
		return pf, nil
	}

	c.parseCount++
	imports, err := c.analyzer.ParseImports(clean)
	if err != nil {
		return nil, err
	}

	pf := &parsedFile{
		path:    filepath.ToSlash(clean),
		imports: imports,
	}
	c.files[clean] = pf
	return pf, nil
}

func CheckForbidImports(cfg *config.Config) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return runImportRules(cfg, nil, newImportCache(analyzer), true, false, false)
}

// CheckForbidImportsForFiles behaves like CheckForbidImports, but only inspects
// the specified file paths instead of walking each layer directory.
func CheckForbidImportsForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return runImportRules(cfg, newFileFilter(files), newImportCache(analyzer), true, false, false)
}

// CheckAllowImports checks that every source file under each layer with an
// active allow_imports rule only imports packages matching the allowlist.
// Entries support exact paths, module-relative paths (from go.mod), "/*"
// subpackage wildcards, "/..." subtrees, and path.Match globs.
func CheckAllowImports(cfg *config.Config) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return runImportRules(cfg, nil, newImportCache(analyzer), false, true, false)
}

// CheckAllowImportsForFiles behaves like CheckAllowImports, but only inspects
// the specified file paths instead of walking each layer directory.
func CheckAllowImportsForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return runImportRules(cfg, newFileFilter(files), newImportCache(analyzer), false, true, false)
}

// CheckAllowInternalImports checks that module-internal imports under each
// layer with an active allow_internal_imports rule match the allowlist while
// leaving standard library and third-party imports unaffected.
func CheckAllowInternalImports(cfg *config.Config) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return runImportRules(cfg, nil, newImportCache(analyzer), false, false, true)
}

// CheckAllowInternalImportsForFiles behaves like CheckAllowInternalImports, but
// only inspects the specified file paths instead of walking each layer directory.
func CheckAllowInternalImportsForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return runImportRules(cfg, newFileFilter(files), newImportCache(analyzer), false, false, true)
}

func runImportRules(
	cfg *config.Config,
	filter *fileFilter,
	cache *importCache,
	checkForbid, checkAllow, checkAllowInternal bool,
) ([]Violation, error) {
	var (
		forbidViolations        []Violation
		allowViolations         []Violation
		allowInternalViolations []Violation
	)

	modulePath := lang.ModulePathOf(cache.analyzer)

	for _, layer := range cfg.Layers {
		forbidActive := checkForbid && len(layer.ForbidImports.Imports) > 0
		allowActive := checkAllow && layer.AllowImports.IsActive()
		allowInternalActive := checkAllowInternal && layer.AllowInternalImports.IsActive()
		if !forbidActive && !allowActive && !allowInternalActive {
			continue
		}
		if allowInternalActive && modulePath == "" {
			return nil, fmt.Errorf("layer %q: allow_internal_imports requires a module path (for example from go.mod) to resolve module-internal imports", layer.Name)
		}

		forbidMeta := layer.ForbidImports.Meta().WithDefaults(layer.Meta())
		allowMeta := layer.AllowImports.Meta().WithDefaults(layer.Meta())
		allowInternalMeta := layer.AllowInternalImports.Meta().WithDefaults(layer.Meta())
		ignoreTests := cfg.ShouldIgnoreTests(layer)

		err := walkLayerSourceFiles(layer.Path, filter, cache.analyzer, ignoreTests, func(filePath string) error {
			pf, err := cache.parse(filePath)
			if err != nil {
				return err
			}
			for _, imp := range pf.imports {
				if forbidActive && isForbidden(imp.Path, layer.ForbidImports.Imports, modulePath) {
					forbidViolations = append(forbidViolations, Violation{
						Scope:   layer.Name,
						Rule:    RuleForbidImports,
						Subject: imp.Path,
						Message: fmt.Sprintf("[%s] forbidden import %q", layer.Name, imp.Path),
						File:    pf.path,
						Line:    imp.Line,
						Col:     imp.Col,
						FixHint: forbidMeta.FixHint,
						Example: forbidMeta.Example,
					})
				}
				if allowActive && !isAllowed(imp.Path, layer.AllowImports.Imports, modulePath) {
					allowViolations = append(allowViolations, Violation{
						Scope:   layer.Name,
						Rule:    RuleAllowImports,
						Subject: imp.Path,
						Message: fmt.Sprintf("[%s] import %q is not in allow_imports", layer.Name, imp.Path),
						File:    pf.path,
						Line:    imp.Line,
						Col:     imp.Col,
						FixHint: allowMeta.FixHint,
						Example: allowMeta.Example,
					})
				}
				if allowInternalActive && isInternalImport(imp.Path, modulePath) && !isAllowed(imp.Path, layer.AllowInternalImports.Imports, modulePath) {
					allowInternalViolations = append(allowInternalViolations, Violation{
						Scope:   layer.Name,
						Rule:    RuleAllowInternalImports,
						Subject: imp.Path,
						Message: fmt.Sprintf("[%s] internal import %q is not in allow_internal_imports", layer.Name, imp.Path),
						File:    pf.path,
						Line:    imp.Line,
						Col:     imp.Col,
						FixHint: allowInternalMeta.FixHint,
						Example: allowInternalMeta.Example,
					})
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	return slices.Concat(forbidViolations, allowViolations, allowInternalViolations), nil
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

func normalizeFilterPath(filePath, cwd string) string {
	clean := filepath.Clean(filepath.FromSlash(filePath))
	if filepath.IsAbs(clean) && cwd != "" {
		if rel, err := filepath.Rel(cwd, clean); err == nil && isWithinRel(rel) {
			return rel
		}
	}
	return clean
}

func relUnderDir(filePath, root string) (string, bool) {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(filePath))
	if err != nil || !isWithinRel(rel) {
		return "", false
	}
	return rel, true
}

func isWithinRel(rel string) bool {
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasSkippedSegment(rel string, analyzer lang.Analyzer) bool {
	if rel == "." || rel == "" {
		return false
	}
	return slices.ContainsFunc(strings.Split(filepath.ToSlash(rel), "/"), func(seg string) bool {
		return lang.ShouldSkipDir(analyzer, seg)
	})
}

func walkLayerSourceFiles(
	root string,
	filter *fileFilter,
	analyzer lang.Analyzer,
	ignoreTests bool,
	fn func(path string) error,
) error {
	root = filepath.Clean(root)
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	visitFile := func(filePath string) error {
		if !analyzer.IsSourceFile(filePath) {
			return nil
		}
		if ignoreTests && analyzer.IsTestFile(filePath) {
			return nil
		}
		return fn(filePath)
	}

	if filter != nil {
		for _, f := range filter.files {
			rel, ok := relUnderDir(f, root)
			if !ok || hasSkippedSegment(filepath.Dir(rel), analyzer) {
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

	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && lang.ShouldSkipDir(analyzer, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		return visitFile(p)
	})
}

func isInternalImport(impPath, modulePath string) bool {
	if modulePath == "" {
		return false
	}
	return impPath == modulePath || strings.HasPrefix(impPath, modulePath+"/")
}

func expandImportPattern(raw, modulePath string) []string {
	pat := strings.TrimSpace(raw)
	if pat == "" {
		return nil
	}
	if pat != "." {
		pat = strings.TrimSuffix(pat, "/")
	}
	if pat == "" {
		return nil
	}
	if modulePath == "" {
		return []string{pat}
	}

	switch {
	case pat == ".":
		return []string{modulePath}
	case pat == "./...":
		return []string{modulePath + "/..."}
	case pat == "./*":
		return []string{modulePath + "/*"}
	case strings.HasPrefix(pat, "./"):
		return []string{modulePath + "/" + strings.TrimPrefix(pat, "./")}
	}

	if pat == modulePath || strings.HasPrefix(pat, modulePath+"/") || hasDomainPrefix(pat) {
		return []string{pat}
	}

	return []string{pat, modulePath + "/" + pat}
}

func hasDomainPrefix(pat string) bool {
	first, _, _ := strings.Cut(pat, "/")
	return strings.Contains(first, ".")
}

func matchSubtreeWildcard(impPath, base string) bool {
	if base == "" {
		return false
	}
	if !strings.ContainsAny(base, "*?[") {
		return strings.HasPrefix(impPath, base+"/")
	}
	for i := range len(impPath) {
		if impPath[i] == '/' {
			if ok, err := path.Match(base, impPath[:i]); err == nil && ok {
				return true
			}
		}
	}
	return false
}

func matchSubtreeEllipsis(impPath, base string) bool {
	if base == "" {
		return false
	}
	if !strings.ContainsAny(base, "*?[") {
		return impPath == base || strings.HasPrefix(impPath, base+"/")
	}
	if ok, err := path.Match(base, impPath); err == nil && ok {
		return true
	}
	return matchSubtreeWildcard(impPath, base)
}

func isForbidden(impPath string, forbidden []string, modulePath string) bool {
	allowSegmentFallback := modulePath == ""
	for _, raw := range forbidden {
		for _, cand := range expandImportPattern(raw, modulePath) {
			if matchForbidCandidate(impPath, cand, allowSegmentFallback) {
				return true
			}
		}
	}
	return false
}

func matchForbidCandidate(impPath, cand string, allowSegmentFallback bool) bool {
	if base, ok := strings.CutSuffix(cand, "/..."); ok {
		base = strings.TrimSuffix(base, "/")
		if matchSubtreeEllipsis(impPath, base) {
			return true
		}
		if allowSegmentFallback && !strings.ContainsAny(base, "*?[") && !hasDomainPrefix(base) {
			return strings.Contains(impPath, "/"+base+"/") || strings.HasSuffix(impPath, "/"+base)
		}
		return false
	}

	if base, ok := strings.CutSuffix(cand, "/*"); ok {
		base = strings.TrimSuffix(base, "/")
		if matchSubtreeWildcard(impPath, base) {
			return true
		}
		if allowSegmentFallback && !strings.ContainsAny(base, "*?[") && !hasDomainPrefix(base) {
			return strings.Contains(impPath, "/"+base+"/")
		}
		return false
	}

	if strings.ContainsAny(cand, "*?[") {
		if ok, err := path.Match(cand, impPath); err == nil && ok {
			return true
		}
		return matchSubtreeWildcard(impPath, cand)
	}

	return impPath == cand ||
		strings.HasPrefix(impPath, cand+"/") ||
		strings.Contains(impPath, "/"+cand+"/") ||
		strings.HasSuffix(impPath, "/"+cand)
}

func isAllowed(impPath string, allowed []string, modulePath string) bool {
	for _, raw := range allowed {
		for _, cand := range expandImportPattern(raw, modulePath) {
			if matchAllowCandidate(impPath, cand) {
				return true
			}
		}
	}
	return false
}

func matchAllowCandidate(impPath, cand string) bool {
	if base, ok := strings.CutSuffix(cand, "/..."); ok {
		return matchSubtreeEllipsis(impPath, strings.TrimSuffix(base, "/"))
	}
	if base, ok := strings.CutSuffix(cand, "/*"); ok {
		return matchSubtreeWildcard(impPath, strings.TrimSuffix(base, "/"))
	}
	if strings.ContainsAny(cand, "*?[") {
		ok, err := path.Match(cand, impPath)
		return err == nil && ok
	}
	return impPath == cand
}

// CheckRequireFiles checks that every package directory under each layer
// contains files matching all configured require_files names or glob patterns.
// It inspects directory entries only and performs no AST parsing.
func CheckRequireFiles(cfg *config.Config) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return checkRequireFiles(cfg, nil, analyzer)
}

// CheckRequireFilesForFiles behaves like CheckRequireFiles, but only inspects
// package directories containing the specified files instead of walking each
// layer directory.
func CheckRequireFilesForFiles(cfg *config.Config, files []string) ([]Violation, error) {
	analyzer, err := resolveAnalyzer(Options{})
	if err != nil {
		return nil, err
	}
	return checkRequireFiles(cfg, newFileFilter(files), analyzer)
}

func checkRequireFiles(cfg *config.Config, filter *fileFilter, analyzer lang.Analyzer) ([]Violation, error) {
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

		checkDir := func(dirPath string) error {
			entries, err := os.ReadDir(dirPath)
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}

			var files []string
			hasSourceFile := false
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				name := entry.Name()
				files = append(files, name)
				if analyzer.IsSourceFile(name) {
					hasSourceFile = true
				}
			}
			if !hasSourceFile {
				return nil
			}

			for _, pattern := range layer.RequireFiles.Files {
				matched, err := hasMatchingFile(files, pattern)
				if err != nil {
					return fmt.Errorf("layer %q matching %q in %s: %w", layer.Name, pattern, dirPath, err)
				}
				if !matched {
					violations = append(violations, Violation{
						Scope:   layer.Name,
						Rule:    RuleRequireFiles,
						Subject: pattern,
						Message: fmt.Sprintf("[%s] missing required file %q", layer.Name, pattern),
						File:    filepath.ToSlash(dirPath),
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
				if !ok || hasSkippedSegment(rel, analyzer) {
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

		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			if p != root && lang.ShouldSkipDir(analyzer, d.Name()) {
				return filepath.SkipDir
			}
			return checkDir(p)
		})
		if err != nil {
			return nil, err
		}
	}

	return violations, nil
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
