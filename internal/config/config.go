package config

import (
	"fmt"
	"os"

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

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}
