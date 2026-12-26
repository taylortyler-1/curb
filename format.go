package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/taylortyler-1/curb/internal/rules"
)

const (
	formatText            = "text"
	formatJSON            = "json"
	formatSARIF           = "sarif"
	formatAntigravityStop = "antigravity-stop"
	formatClaudeStop      = "claude-stop"

	sarifSchemaURL = "https://json.schemastore.org/sarif-2.1.0.json"
	sarifVersion   = "2.1.0"
	curbInfoURI    = "https://github.com/taylortyler-1/curb"
	jsonVersion    = 1
)

var supportedFormats = []string{
	formatText,
	formatJSON,
	formatSARIF,
	formatAntigravityStop,
	formatClaudeStop,
}

func parseOutputFormat(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	for _, f := range supportedFormats {
		if normalized == f {
			return f, nil
		}
	}
	return "", fmt.Errorf("unsupported format %q (valid: %s)", raw, strings.Join(supportedFormats, ", "))
}

func isHookJSONFormat(format string) bool {
	return format == formatAntigravityStop || format == formatClaudeStop
}

func writeFormattedViolations(format, toolVersion string, violations []rules.Violation, stdout, stderr io.Writer) error {
	switch format {
	case formatText:
		if len(violations) == 0 {
			return nil
		}
		_, err := io.WriteString(stderr, formatTextViolations(violations))
		return err
	case formatJSON:
		return writeJSONViolations(stdout, violations)
	case formatSARIF:
		return writeSARIFViolations(stdout, toolVersion, violations)
	case formatAntigravityStop:
		return writeStopHookJSON(stdout, "continue", violations)
	case formatClaudeStop:
		return writeStopHookJSON(stdout, "block", violations)
	default:
		return fmt.Errorf("unsupported format %q (valid: %s)", format, strings.Join(supportedFormats, ", "))
	}
}

func violationLocation(v rules.Violation) string {
	if v.Rule == "require_files" || v.Line <= 0 {
		return v.File
	}
	return fmt.Sprintf("%s:%d:%d", v.File, v.Line, v.Col)
}

func violationMessage(v rules.Violation) string {
	switch v.Rule {
	case "require_files":
		return fmt.Sprintf("[%s] missing required file %q", v.Layer, v.MissingFile)
	case "allow_imports":
		return fmt.Sprintf("[%s] import %q is not in allow_imports", v.Layer, v.Import)
	default:
		return fmt.Sprintf("[%s] forbidden import %q", v.Layer, v.Import)
	}
}

func formatTextViolations(violations []rules.Violation) string {
	var b strings.Builder
	for _, v := range violations {
		fmt.Fprintf(&b, "%s: %s\n", violationLocation(v), violationMessage(v))
		if v.FixHint != "" {
			fmt.Fprintf(&b, "  Fix: %s\n", v.FixHint)
		}
	}
	return b.String()
}

type jsonOutput struct {
	Version    int             `json:"version"`
	Violations []jsonViolation `json:"violations"`
}

type jsonViolation struct {
	File        string `json:"file"`
	Line        int    `json:"line,omitempty"`
	Col         int    `json:"col,omitempty"`
	Layer       string `json:"layer"`
	Rule        string `json:"rule"`
	Import      string `json:"import,omitempty"`
	MissingFile string `json:"missing_file,omitempty"`
	Message     string `json:"message"`
	FixHint     string `json:"fix_hint,omitempty"`
}

func writeJSONViolations(w io.Writer, violations []rules.Violation) error {
	items := make([]jsonViolation, 0, len(violations))
	for _, v := range violations {
		items = append(items, jsonViolation{
			File:        v.File,
			Line:        v.Line,
			Col:         v.Col,
			Layer:       v.Layer,
			Rule:        v.Rule,
			Import:      v.Import,
			MissingFile: v.MissingFile,
			Message:     violationMessage(v),
			FixHint:     v.FixHint,
		})
	}
	return writeJSON(w, jsonOutput{
		Version:    jsonVersion,
		Violations: items,
	}, true)
}

type stopHookOutput struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

func writeStopHookJSON(w io.Writer, decision string, violations []rules.Violation) error {
	if len(violations) == 0 {
		return writeJSON(w, stopHookOutput{}, false)
	}
	reason := "curb: architecture violations found:\n" + strings.TrimSuffix(formatTextViolations(violations), "\n")
	return writeJSON(w, stopHookOutput{
		Decision: decision,
		Reason:   reason,
	}, false)
}

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID                   string             `json:"id"`
	ShortDescription     sarifMessage       `json:"shortDescription"`
	DefaultConfiguration sarifConfiguration `json:"defaultConfiguration"`
}

type sarifConfiguration struct {
	Level string `json:"level"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           *sarifRegion          `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn,omitempty"`
}

func sarifRuleDescription(ruleID string) string {
	switch ruleID {
	case "forbid_imports":
		return "Disallows imports matching forbidden package patterns"
	case "allow_imports":
		return "Requires imports to match the configured allowlist"
	case "require_files":
		return "Requires Go package directories to contain matching files"
	default:
		return fmt.Sprintf("Curb architecture rule %s", ruleID)
	}
}

func writeSARIFViolations(w io.Writer, toolVersion string, violations []rules.Violation) error {
	seenRules := make(map[string]struct{})
	var ruleIDs []string
	results := make([]sarifResult, 0, len(violations))

	for _, v := range violations {
		if _, ok := seenRules[v.Rule]; !ok {
			seenRules[v.Rule] = struct{}{}
			ruleIDs = append(ruleIDs, v.Rule)
		}

		msg := violationMessage(v)
		if v.FixHint != "" {
			msg += "\nFix: " + v.FixHint
		}

		var region *sarifRegion
		if v.Line > 0 {
			region = &sarifRegion{
				StartLine:   v.Line,
				StartColumn: v.Col,
			}
		}

		results = append(results, sarifResult{
			RuleID:  v.Rule,
			Level:   "error",
			Message: sarifMessage{Text: msg},
			Locations: []sarifLocation{
				{
					PhysicalLocation: sarifPhysicalLocation{
						ArtifactLocation: sarifArtifactLocation{
							URI:       v.File,
							URIBaseID: "%SRCROOT%",
						},
						Region: region,
					},
				},
			},
		})
	}

	sort.Strings(ruleIDs)
	sarifRules := make([]sarifRule, 0, len(ruleIDs))
	for _, id := range ruleIDs {
		sarifRules = append(sarifRules, sarifRule{
			ID:                   id,
			ShortDescription:     sarifMessage{Text: sarifRuleDescription(id)},
			DefaultConfiguration: sarifConfiguration{Level: "error"},
		})
	}

	return writeJSON(w, sarifLog{
		Schema:  sarifSchemaURL,
		Version: sarifVersion,
		Runs: []sarifRun{
			{
				Tool: sarifTool{
					Driver: sarifDriver{
						Name:           "curb",
						Version:        toolVersion,
						InformationURI: curbInfoURI,
						Rules:          sarifRules,
					},
				},
				Results: results,
			},
		},
	}, true)
}

func writeJSON(w io.Writer, v any, indent bool) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if indent {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(v)
}
