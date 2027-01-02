package config

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Supported optional metadata values for severity, stage, and waiver fields.
const (
	SeverityError = "error"
	SeverityWarn  = "warn"
	SeverityAudit = "audit"

	StageEdit   = "edit"
	StageStop   = "stop"
	StageCI     = "ci"
	StageDeploy = "deploy"

	WaiverForbidden     = "forbidden"
	WaiverRequireReason = "require_reason"
	WaiverAudit         = "audit"
)

// RuleMeta holds optional metadata shared by layers, rules, and guards.
type RuleMeta struct {
	FixHint  string
	Example  string
	Severity string
	Stage    string
	Waiver   string
}

// WithDefaults returns a copy of m with empty fields filled from fallback.
func (m RuleMeta) WithDefaults(fallback RuleMeta) RuleMeta {
	if m.FixHint == "" {
		m.FixHint = fallback.FixHint
	}
	if m.Example == "" {
		m.Example = fallback.Example
	}
	if m.Severity == "" {
		m.Severity = fallback.Severity
	}
	if m.Stage == "" {
		m.Stage = fallback.Stage
	}
	if m.Waiver == "" {
		m.Waiver = fallback.Waiver
	}
	return m
}

type Config struct {
	Version     int     `yaml:"version"`
	IgnoreTests *bool   `yaml:"ignore_tests,omitempty"`
	Layers      []Layer `yaml:"layers"`
	Guards      []Guard `yaml:"guards,omitempty"`
}

// ShouldIgnoreTests reports whether test files should be skipped for layer.
// Per-layer ignore_tests overrides the global setting; when neither is set,
// test files are ignored by default.
func (c *Config) ShouldIgnoreTests(layer Layer) bool {
	if layer.IgnoreTests != nil {
		return *layer.IgnoreTests
	}
	if c != nil && c.IgnoreTests != nil {
		return *c.IgnoreTests
	}
	return true
}

// Guard reserves the top-level guards section for language-agnostic diff and
// content rules while preserving strict YAML decoding on version 1 configs.
type Guard struct {
	Name     string `yaml:"name"`
	FixHint  string `yaml:"fix_hint"`
	Example  string `yaml:"example"`
	Severity string `yaml:"severity"`
	Stage    string `yaml:"stage"`
	Waiver   string `yaml:"waiver"`
}

// Meta returns the guard's optional rule metadata.
func (g Guard) Meta() RuleMeta {
	return RuleMeta{
		FixHint:  g.FixHint,
		Example:  g.Example,
		Severity: g.Severity,
		Stage:    g.Stage,
		Waiver:   g.Waiver,
	}
}

type Layer struct {
	Name                 string     `yaml:"name"`
	Path                 string     `yaml:"path"`
	IgnoreTests          *bool      `yaml:"ignore_tests,omitempty"`
	ForbidImports        ImportRule `yaml:"forbid_imports"`
	AllowImports         ImportRule `yaml:"allow_imports"`
	AllowInternalImports ImportRule `yaml:"allow_internal_imports"`
	RequireFiles         FileRule   `yaml:"require_files"`
	FixHint              string     `yaml:"fix_hint"`
	Example              string     `yaml:"example"`
	Severity             string     `yaml:"severity"`
	Stage                string     `yaml:"stage"`
	Waiver               string     `yaml:"waiver"`
}

// Meta returns the layer's optional rule metadata.
func (l Layer) Meta() RuleMeta {
	return RuleMeta{
		FixHint:  l.FixHint,
		Example:  l.Example,
		Severity: l.Severity,
		Stage:    l.Stage,
		Waiver:   l.Waiver,
	}
}

// ImportRule configures forbid_imports, allow_imports, or allow_internal_imports
// for a layer. In YAML it accepts either a shorthand list of import paths or a
// mapping with rule-specific fields (imports, fix_hint, example, severity, stage, waiver).
type ImportRule struct {
	Imports  []string `yaml:"imports"`
	FixHint  string   `yaml:"fix_hint"`
	Example  string   `yaml:"example"`
	Severity string   `yaml:"severity"`
	Stage    string   `yaml:"stage"`
	Waiver   string   `yaml:"waiver"`
}

// Meta returns the rule's optional metadata.
func (r ImportRule) Meta() RuleMeta {
	return RuleMeta{
		FixHint:  r.FixHint,
		Example:  r.Example,
		Severity: r.Severity,
		Stage:    r.Stage,
		Waiver:   r.Waiver,
	}
}

// IsActive reports whether the rule was explicitly configured (including an
// explicit empty slice such as allow_imports: []).
func (r ImportRule) IsActive() bool {
	return r.Imports != nil
}

func (r *ImportRule) UnmarshalYAML(node *yaml.Node) error {
	type rawImportRule ImportRule
	var raw rawImportRule
	return unmarshalListRule(
		node,
		"import rule",
		"imports",
		&raw,
		func(x *rawImportRule) *[]string { return &x.Imports },
		func(x rawImportRule) { *r = ImportRule(x) },
	)
}

// FileRule configures require_files for a layer.
// In YAML it accepts either a shorthand list of file patterns or a mapping
// with rule-specific fields (files, fix_hint, example, severity, stage, waiver).
type FileRule struct {
	Files    []string `yaml:"files"`
	FixHint  string   `yaml:"fix_hint"`
	Example  string   `yaml:"example"`
	Severity string   `yaml:"severity"`
	Stage    string   `yaml:"stage"`
	Waiver   string   `yaml:"waiver"`
}

// Meta returns the rule's optional metadata.
func (r FileRule) Meta() RuleMeta {
	return RuleMeta{
		FixHint:  r.FixHint,
		Example:  r.Example,
		Severity: r.Severity,
		Stage:    r.Stage,
		Waiver:   r.Waiver,
	}
}

func (r *FileRule) UnmarshalYAML(node *yaml.Node) error {
	type rawFileRule FileRule
	var raw rawFileRule
	return unmarshalListRule(
		node,
		"require_files rule",
		"files",
		&raw,
		func(x *rawFileRule) *[]string { return &x.Files },
		func(x rawFileRule) { *r = FileRule(x) },
	)
}

func unmarshalListRule[T any](
	node *yaml.Node,
	ruleName string,
	listKey string,
	raw *T,
	listField func(*T) *[]string,
	assign func(T),
) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return nil
		}
		return fmt.Errorf("line %d: expected sequence or mapping for %s", node.Line, ruleName)
	case yaml.SequenceNode:
		var items []string
		if err := node.Decode(&items); err != nil {
			return err
		}
		if items == nil {
			items = []string{}
		}
		*listField(raw) = items
		assign(*raw)
		return nil
	case yaml.MappingNode:
		if err := node.Load(raw, yaml.WithKnownFields()); err != nil {
			return err
		}
		list := listField(raw)
		if *list == nil {
			if v, ok := findMappingValue(node, listKey); ok && (v.Kind != yaml.ScalarNode || v.Tag != "!!null") {
				*list = []string{}
			}
		}
		assign(*raw)
		return nil
	default:
		return fmt.Errorf("line %d: expected sequence or mapping for %s", node.Line, ruleName)
	}
}

func findMappingValue(node *yaml.Node, key string) (*yaml.Node, bool) {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1], true
		}
	}
	return nil, false
}

func validateRuleMeta(label string, meta RuleMeta, errs *[]string) {
	switch meta.Severity {
	case "", SeverityError, SeverityWarn, SeverityAudit:
	default:
		*errs = append(*errs, fmt.Sprintf("%s: invalid severity %q (valid: %s, %s, %s)", label, meta.Severity, SeverityError, SeverityWarn, SeverityAudit))
	}
	switch meta.Stage {
	case "", StageEdit, StageStop, StageCI, StageDeploy:
	default:
		*errs = append(*errs, fmt.Sprintf("%s: invalid stage %q (valid: %s, %s, %s, %s)", label, meta.Stage, StageEdit, StageStop, StageCI, StageDeploy))
	}
	switch meta.Waiver {
	case "", WaiverForbidden, WaiverRequireReason, WaiverAudit:
	default:
		*errs = append(*errs, fmt.Sprintf("%s: invalid waiver %q (valid: %s, %s, %s)", label, meta.Waiver, WaiverForbidden, WaiverRequireReason, WaiverAudit))
	}
}

func validateImportPatterns(label, ruleName string, imports []string, errs *[]string) {
	for j, imp := range imports {
		trimmed := strings.TrimSpace(imp)
		if trimmed == "" {
			*errs = append(*errs, fmt.Sprintf("%s: %s[%d] must not be empty", label, ruleName, j))
			continue
		}

		var base string
		switch {
		case strings.HasSuffix(trimmed, "/..."):
			base = strings.TrimSuffix(trimmed, "/...")
		case strings.HasSuffix(trimmed, "/*"):
			base = strings.TrimSuffix(trimmed, "/*")
		default:
			base = trimmed
		}
		base = strings.TrimSuffix(base, "/")

		if base == "" || base == "..." || base == "*" {
			*errs = append(*errs, fmt.Sprintf("%s: %s[%d] %q is not a valid import pattern", label, ruleName, j, imp))
			continue
		}
		if _, err := path.Match(base, ""); err != nil {
			*errs = append(*errs, fmt.Sprintf("%s: %s[%d] %q is not a valid import pattern: %v", label, ruleName, j, imp, err))
		}
	}
}

// Validate checks that the configuration contains a supported version, valid
// layer and guard definitions, and valid rule entries. It collects all problems
// into a single readable error message.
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

	if len(c.Layers) == 0 && len(c.Guards) == 0 {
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

		validateRuleMeta(label, layer.Meta(), &errs)
		validateRuleMeta(label+".forbid_imports", layer.ForbidImports.Meta(), &errs)
		validateRuleMeta(label+".allow_imports", layer.AllowImports.Meta(), &errs)
		validateRuleMeta(label+".allow_internal_imports", layer.AllowInternalImports.Meta(), &errs)
		validateRuleMeta(label+".require_files", layer.RequireFiles.Meta(), &errs)

		validateImportPatterns(label, "forbid_imports", layer.ForbidImports.Imports, &errs)
		validateImportPatterns(label, "allow_imports", layer.AllowImports.Imports, &errs)
		validateImportPatterns(label, "allow_internal_imports", layer.AllowInternalImports.Imports, &errs)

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

	seenGuards := make(map[string]int, len(c.Guards))
	for i, guard := range c.Guards {
		name := strings.TrimSpace(guard.Name)
		label := fmt.Sprintf("guards[%d]", i)
		if name != "" {
			label = fmt.Sprintf("guards[%d] (%q)", i, name)
		}

		if name == "" {
			errs = append(errs, fmt.Sprintf("%s: name is required", label))
		} else if prev, exists := seenGuards[name]; exists {
			errs = append(errs, fmt.Sprintf("%s: duplicate guard name %q (first defined at guards[%d])", label, name, prev))
		} else {
			seenGuards[name] = i
		}

		validateRuleMeta(label, guard.Meta(), &errs)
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
