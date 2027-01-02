package golang

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/taylortyler-1/curb/internal/lang"
)

var (
	_ lang.Analyzer       = (*Analyzer)(nil)
	_ lang.ModuleAnalyzer = (*Analyzer)(nil)
)

// Analyzer implements lang.Analyzer and lang.ModuleAnalyzer for Go repositories
// using the standard library go/parser and go/ast packages.
type Analyzer struct {
	modulePath string
}

// New initializes a Go analyzer for repoRoot, reading go.mod once when present.
// A missing go.mod is allowed and results in an empty ModulePath; a malformed
// go.mod returns an error.
func New(repoRoot string) (*Analyzer, error) {
	if strings.TrimSpace(repoRoot) == "" {
		repoRoot = "."
	}

	modFile := filepath.Join(repoRoot, "go.mod")
	data, err := os.ReadFile(modFile)
	if errors.Is(err, os.ErrNotExist) {
		return &Analyzer{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", modFile, err)
	}

	modPath, err := parseGoModModulePath(data)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", modFile, err)
	}

	return &Analyzer{modulePath: modPath}, nil
}

// Name returns "go".
func (*Analyzer) Name() string {
	return "go"
}

// ModulePath returns the module path parsed from go.mod, or "" if no go.mod
// was present in the repository root.
func (a *Analyzer) ModulePath() string {
	return a.modulePath
}

// IsSourceFile reports whether path is a Go source file (.go).
func (*Analyzer) IsSourceFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, ".go") && base != ".go"
}

// IsTestFile reports whether path is a Go test file (*_test.go).
func (*Analyzer) IsTestFile(path string) bool {
	return strings.HasSuffix(filepath.Base(path), "_test.go")
}

// SkipDirs returns Go build-ignored directory names and patterns.
func (*Analyzer) SkipDirs() []string {
	return []string{"testdata", "vendor", ".*", "_*"}
}

// ParseImports parses only the import declarations of a Go file using
// go/parser in ImportsOnly mode.
func (*Analyzer) ParseImports(path string) ([]lang.Import, error) {
	clean := filepath.Clean(path)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, clean, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", clean, err)
	}
	return extractImports(fset, file), nil
}

func extractImports(fset *token.FileSet, file *ast.File) []lang.Import {
	imports := make([]lang.Import, 0, len(file.Imports))
	for _, imp := range file.Imports {
		impPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		var alias string
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		pos := fset.Position(imp.Pos())
		imports = append(imports, lang.Import{
			Path:  impPath,
			Alias: alias,
			Line:  pos.Line,
			Col:   pos.Column,
		})
	}
	return imports
}

func parseGoModModulePath(data []byte) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	var (
		modPath string
		found   bool
		lineNum int
	)

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		if lineNum == 1 {
			line = strings.TrimPrefix(line, "\ufeff")
		}

		line = strings.TrimSpace(stripGoModComment(line))
		if line == "" {
			continue
		}

		rest, ok := cutModuleKeyword(line)
		if !ok {
			continue
		}
		if found {
			return "", fmt.Errorf("line %d: duplicate module directive", lineNum)
		}

		parsed, err := parseModuleToken(rest)
		if err != nil {
			return "", fmt.Errorf("line %d: %w", lineNum, err)
		}
		modPath = parsed
		found = true
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("missing module directive")
	}
	return modPath, nil
}

func cutModuleKeyword(line string) (string, bool) {
	if line == "module" {
		return "", true
	}
	if !strings.HasPrefix(line, "module") {
		return "", false
	}
	next := line[len("module")]
	if next != ' ' && next != '\t' {
		return "", false
	}
	return strings.TrimSpace(line[len("module"):]), true
}

func parseModuleToken(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("missing module path")
	}

	switch raw[0] {
	case '"', '`':
		quote := raw[0]
		end := -1
		for i := 1; i < len(raw); i++ {
			if quote == '"' && raw[i] == '\\' {
				i++
				continue
			}
			if raw[i] == quote {
				end = i
				break
			}
		}
		if end == -1 {
			return "", errors.New("unterminated quoted module path")
		}
		if strings.TrimSpace(raw[end+1:]) != "" {
			return "", errors.New("unexpected trailing tokens in module directive")
		}
		unquoted, err := strconv.Unquote(raw[:end+1])
		if err != nil {
			return "", fmt.Errorf("invalid quoted module path: %w", err)
		}
		if strings.TrimSpace(unquoted) == "" {
			return "", errors.New("empty module path")
		}
		return strings.TrimSuffix(unquoted, "/"), nil
	default:
		fields := strings.Fields(raw)
		if len(fields) != 1 {
			return "", errors.New("unexpected trailing tokens in module directive")
		}
		if fields[0] == "(" || fields[0] == ")" {
			return "", errors.New("invalid module path")
		}
		return strings.TrimSuffix(fields[0], "/"), nil
	}
}

func stripGoModComment(line string) string {
	var inQuote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inQuote != 0 {
			if inQuote == '"' && c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '`' {
			inQuote = c
			continue
		}
		if c == '/' && i+1 < len(line) && line[i+1] == '/' {
			return line[:i]
		}
	}
	return line
}
