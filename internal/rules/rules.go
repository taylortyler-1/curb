package rules

import (
	"fmt"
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
	File    string
	Line    int
	Col     int
	Layer   string
	Import  string
	FixHint string
}

func CheckForbidImports(cfg *config.Config) ([]Violation, error) {
	var violations []Violation
	fset := token.NewFileSet()

	for _, layer := range cfg.Layers {
		if len(layer.ForbidImports) == 0 {
			continue
		}

		if _, err := os.Stat(layer.Path); os.IsNotExist(err) {
			continue
		}

		err := filepath.WalkDir(layer.Path, func(path string, d fs.DirEntry, err error) error {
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

				if isForbidden(impPath, layer.ForbidImports) {
					pos := fset.Position(imp.Pos())
					violations = append(violations, Violation{
						File:    filepath.ToSlash(path),
						Line:    pos.Line,
						Col:     pos.Column,
						Layer:   layer.Name,
						Import:  impPath,
						FixHint: layer.FixHint,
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
