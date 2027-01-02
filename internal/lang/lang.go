package lang

import (
	"path/filepath"
	"strings"
)

// Import represents a single import statement extracted from a source file.
type Import struct {
	Path  string
	Alias string
	Line  int
	Col   int
}

// Analyzer defines the minimal language-analyzer interface used by internal/rules
// for source discovery, test detection, directory skipping, and import parsing.
type Analyzer interface {
	// Name returns the canonical language identifier (for example, "go").
	Name() string
	// IsSourceFile reports whether path is a source file for this language
	// (including test files).
	IsSourceFile(path string) bool
	// IsTestFile reports whether path is a test file for this language.
	IsTestFile(path string) bool
	// SkipDirs returns directory names or filepath.Match patterns (such as
	// "testdata", "vendor", ".*", "_*") skipped while walking repositories.
	SkipDirs() []string
	// ParseImports parses a source file and returns its imports with positions.
	ParseImports(path string) ([]Import, error)
}

// ModuleAnalyzer is an optional capability for analyzers that resolve a
// repository's module or workspace root path (for example from go.mod or
// tsconfig.json).
type ModuleAnalyzer interface {
	// ModulePath returns the repository's base module path, or "" if none is
	// configured or discovered.
	ModulePath() string
}

// Call represents a function or method call expression extracted from a source file.
type Call struct {
	Pkg      string
	Func     string
	Selector string
	Line     int
	Col      int
}

// CallAnalyzer is an optional capability for analyzers that extract call
// expressions for syntax-only AST guardrails.
type CallAnalyzer interface {
	ParseCalls(path string) ([]Call, error)
}

// InitFunc represents an initialization hook (such as Go's func init()) in a
// source file.
type InitFunc struct {
	Line int
	Col  int
}

// InitAnalyzer is an optional capability for analyzers that detect package or
// module initialization functions.
type InitAnalyzer interface {
	FindInits(path string) ([]InitFunc, error)
}

// StructTag represents a field tag or annotation on a structured type.
type StructTag struct {
	StructName string
	FieldName  string
	Tag        string
	Line       int
	Col        int
}

// StructTagAnalyzer is an optional capability for analyzers that inspect
// struct field tags.
type StructTagAnalyzer interface {
	ParseStructTags(path string) ([]StructTag, error)
}

// ShouldSkipDir reports whether a directory with base name dirName matches any
// entry returned by a.SkipDirs().
func ShouldSkipDir(a Analyzer, dirName string) bool {
	if a == nil || dirName == "" {
		return false
	}
	for _, pattern := range a.SkipDirs() {
		if pattern == dirName {
			return true
		}
		if strings.ContainsAny(pattern, "*?[") {
			if matched, err := filepath.Match(pattern, dirName); err == nil && matched {
				return true
			}
		}
	}
	return false
}

// ModulePathOf returns the repository module path if a implements
// ModuleAnalyzer, or "" otherwise.
func ModulePathOf(a Analyzer) string {
	if ma, ok := a.(ModuleAnalyzer); ok {
		return ma.ModulePath()
	}
	return ""
}
