package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

type Config struct {
	Version int     `yaml:"version"`
	Layers  []Layer `yaml:"layers"`
}

type Layer struct {
	Name          string     `yaml:"name"`
	Path          string     `yaml:"path"`
	ForbidImports ImportRule `yaml:"forbid_imports"`
	AllowImports  ImportRule `yaml:"allow_imports"`
	RequireFiles  FileRule   `yaml:"require_files"`
	FixHint       string     `yaml:"fix_hint"`
}

// ImportRule configures forbid_imports or allow_imports for a layer.
// In YAML it accepts either a shorthand list of import paths or a mapping
// with rule-specific fields (imports, fix_hint).
type ImportRule struct {
	Imports []string `yaml:"imports"`
	FixHint string   `yaml:"fix_hint"`
}

// IsActive reports whether the rule was explicitly configured (including an
// explicit empty slice such as allow_imports: []).
func (r ImportRule) IsActive() bool {
	return r.Imports != nil
}

// FixHintOr returns the rule's own fix_hint if set, otherwise fallback.
func (r ImportRule) FixHintOr(fallback string) string {
	if r.FixHint != "" {
		return r.FixHint
	}
	return fallback
}

func (r *ImportRule) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return nil
		}
		return fmt.Errorf("line %d: expected sequence or mapping for import rule", node.Line)
	case yaml.SequenceNode:
		var imports []string
		if err := node.Decode(&imports); err != nil {
			return err
		}
		if imports == nil {
			imports = []string{}
		}
		r.Imports = imports
		return nil
	case yaml.MappingNode:
		type rawImportRule ImportRule
		var raw rawImportRule
		if err := node.Load(&raw, yaml.WithKnownFields()); err != nil {
			return err
		}
		if raw.Imports == nil && hasMappingKey(node, "imports") && !isMappingValueNull(node, "imports") {
			raw.Imports = []string{}
		}
		*r = ImportRule(raw)
		return nil
	default:
		return fmt.Errorf("line %d: expected sequence or mapping for import rule", node.Line)
	}
}

// FileRule configures require_files for a layer.
// In YAML it accepts either a shorthand list of file patterns or a mapping
// with rule-specific fields (files, fix_hint).
type FileRule struct {
	Files   []string `yaml:"files"`
	FixHint string   `yaml:"fix_hint"`
}

// FixHintOr returns the rule's own fix_hint if set, otherwise fallback.
func (r FileRule) FixHintOr(fallback string) string {
	if r.FixHint != "" {
		return r.FixHint
	}
	return fallback
}

func (r *FileRule) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return nil
		}
		return fmt.Errorf("line %d: expected sequence or mapping for require_files rule", node.Line)
	case yaml.SequenceNode:
		var files []string
		if err := node.Decode(&files); err != nil {
			return err
		}
		if files == nil {
			files = []string{}
		}
		r.Files = files
		return nil
	case yaml.MappingNode:
		type rawFileRule FileRule
		var raw rawFileRule
		if err := node.Load(&raw, yaml.WithKnownFields()); err != nil {
			return err
		}
		if raw.Files == nil && hasMappingKey(node, "files") && !isMappingValueNull(node, "files") {
			raw.Files = []string{}
		}
		*r = FileRule(raw)
		return nil
	default:
		return fmt.Errorf("line %d: expected sequence or mapping for require_files rule", node.Line)
	}
}

func hasMappingKey(node *yaml.Node, key string) bool {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return true
		}
	}
	return false
}

func isMappingValueNull(node *yaml.Node, key string) bool {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			v := node.Content[i+1]
			return v.Kind == yaml.ScalarNode && v.Tag == "!!null"
		}
	}
	return false
}

// Validate checks that the configuration contains a supported version, valid
// layer definitions, and valid rule entries. It collects all problems into a
// single readable error message.
func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf("invalid config: config is nil")
	}

	var errs []string

	switch c.Version {
	case 0:
		errs = append(errs, "version is required and must be 1")
	case 1:
	default:
		errs = append(errs, fmt.Sprintf("unsupported version %d (supported: 1)", c.Version))
	}

	if len(c.Layers) == 0 {
		errs = append(errs, "layers must contain at least one entry")
	}

	seenNames := make(map[string]int, len(c.Layers))
	for i, layer := range c.Layers {
		name := strings.TrimSpace(layer.Name)
		label := fmt.Sprintf("layers[%d]", i)
		if name != "" {
			label = fmt.Sprintf("layers[%d] (%q)", i, name)
		}

		if name == "" {
			errs = append(errs, fmt.Sprintf("%s: name is required", label))
		} else if prev, exists := seenNames[name]; exists {
			errs = append(errs, fmt.Sprintf("%s: duplicate layer name %q (first defined at layers[%d])", label, name, prev))
		} else {
			seenNames[name] = i
		}

		if strings.TrimSpace(layer.Path) == "" {
			errs = append(errs, fmt.Sprintf("%s: path is required", label))
		}

		for j, imp := range layer.ForbidImports.Imports {
			if strings.TrimSpace(imp) == "" {
				errs = append(errs, fmt.Sprintf("%s: forbid_imports[%d] must not be empty", label, j))
			}
		}

		for j, imp := range layer.AllowImports.Imports {
			trimmed := strings.TrimSpace(imp)
			if trimmed == "" {
				errs = append(errs, fmt.Sprintf("%s: allow_imports[%d] must not be empty", label, j))
				continue
			}
			normalized := strings.TrimSuffix(trimmed, "/...")
			normalized = strings.TrimSuffix(normalized, "/")
			if normalized == "" || normalized == "..." {
				errs = append(errs, fmt.Sprintf("%s: allow_imports[%d] %q is not a valid import pattern", label, j, imp))
			}
		}

		for j, pattern := range layer.RequireFiles.Files {
			if strings.TrimSpace(pattern) == "" {
				errs = append(errs, fmt.Sprintf("%s: require_files[%d] must not be empty", label, j))
				continue
			}
			if _, err := filepath.Match(pattern, ""); err != nil {
				errs = append(errs, fmt.Sprintf("%s: require_files[%d] %q is not a valid glob pattern: %v", label, j, pattern, err))
			}
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid config:\n  - %s", strings.Join(errs, "\n  - "))
	}

	return nil
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Load(data, &cfg, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return &cfg, nil
}
