package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/taylortyler-1/curb/internal/rules"
)

func goldenViolations() []rules.Violation {
	return []rules.Violation{
		{
			Scope:   "domain",
			Rule:    rules.RuleForbidImports,
			Subject: "database/sql",
			Message: `[domain] forbidden import "database/sql"`,
			File:    "internal/domain/user.go",
			Line:    5,
			Col:     2,
			FixHint: "Move DB code out of \"domain\" (use store\\repo) — never pass <raw> & \"untrusted\"\nlines\t→ see docs.",
		},
		{
			Scope:   "domain",
			Rule:    rules.RuleAllowImports,
			Subject: "github.com/example/app/internal/store",
			Message: `[domain] import "github.com/example/app/internal/store" is not in allow_imports`,
			File:    "internal/domain/user.go",
			Line:    6,
			Col:     2,
			FixHint: "",
		},
		{
			Scope:   "features",
			Rule:    rules.RuleRequireFiles,
			Subject: "*_test.go",
			Message: `[features] missing required file "*_test.go"`,
			File:    "internal/features/billing",
			FixHint: "Add unit tests for every package.",
		},
	}
}

func TestParseOutputFormat(t *testing.T) {
	t.Run("accepts all supported formats case-insensitively", func(t *testing.T) {
		for _, want := range []string{"text", "json", "sarif", "antigravity-stop", "claude-stop"} {
			got, err := parseOutputFormat(" " + strings.ToUpper(want) + " ")
			if err != nil {
				t.Errorf("parseOutputFormat(%q): unexpected error: %v", want, err)
			}
			if got != want {
				t.Errorf("parseOutputFormat(%q) = %q, want %q", want, got, want)
			}
		}
	})

	t.Run("rejects unknown and empty formats", func(t *testing.T) {
		for _, raw := range []string{"", "   ", "xml", "yaml", "sarif2", "antigravity"} {
			_, err := parseOutputFormat(raw)
			if err == nil {
				t.Errorf("parseOutputFormat(%q): expected error, got nil", raw)
				continue
			}
			if !strings.Contains(err.Error(), "unsupported format") {
				t.Errorf("parseOutputFormat(%q): unexpected error %q", raw, err.Error())
			}
		}
	})
}

func TestFormatGolden(t *testing.T) {
	violations := goldenViolations()

	for _, format := range supportedFormats {
		t.Run(format, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := writeFormattedViolations(format, "0.1.4-test", violations, &stdout, &stderr); err != nil {
				t.Fatalf("writeFormattedViolations(%q): %v", format, err)
			}

			var got string
			if format == formatText {
				if stdout.Len() != 0 {
					t.Fatalf("expected empty stdout for text format, got %q", stdout.String())
				}
				got = stderr.String()
			} else {
				if stderr.Len() != 0 {
					t.Fatalf("expected empty stderr for %s format, got %q", format, stderr.String())
				}
				got = stdout.String()
				if !json.Valid([]byte(got)) {
					t.Fatalf("%s output is not valid JSON:\n%s", format, got)
				}
				if strings.Contains(got, `\u003c`) || strings.Contains(got, `\u003e`) || strings.Contains(got, `\u0026`) {
					t.Fatalf("%s output unnecessarily HTML-escaped <, >, or &:\n%s", format, got)
				}
			}

			goldenPath := filepath.Join("testdata", "formats", format+".golden")
			wantBytes, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden %s: %v", goldenPath, err)
			}
			want := string(wantBytes)
			if got != want {
				t.Fatalf("output mismatch for %s\n--- got ---\n%s\n--- want ---\n%s", format, got, want)
			}
		})
	}
}

func TestFormatCleanOutputs(t *testing.T) {
	t.Run("text produces no output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if err := writeFormattedViolations(formatText, "0.1.4-test", nil, &stdout, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if stdout.Len() != 0 || stderr.Len() != 0 {
			t.Fatalf("expected silent output, got stdout=%q stderr=%q", stdout.String(), stderr.String())
		}
	})

	t.Run("json emits empty array not null", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if err := writeFormattedViolations(formatJSON, "0.1.4-test", nil, &stdout, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", stderr.String())
		}
		var parsed jsonOutput
		if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if parsed.Version != 1 || parsed.Violations == nil || len(parsed.Violations) != 0 {
			t.Fatalf("unexpected json payload: %s", stdout.String())
		}
	})

	t.Run("sarif emits empty rules and results arrays", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if err := writeFormattedViolations(formatSARIF, "0.1.4-test", nil, &stdout, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", stderr.String())
		}
		var parsed sarifLog
		if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if parsed.Version != "2.1.0" || len(parsed.Runs) != 1 {
			t.Fatalf("unexpected sarif header: %s", stdout.String())
		}
		run := parsed.Runs[0]
		if run.Tool.Driver.Name != "curb" || run.Tool.Driver.Rules == nil || len(run.Tool.Driver.Rules) != 0 {
			t.Fatalf("unexpected sarif driver: %s", stdout.String())
		}
		if run.Results == nil || len(run.Results) != 0 {
			t.Fatalf("unexpected sarif results: %s", stdout.String())
		}
	})

	for _, format := range []string{formatAntigravityStop, formatClaudeStop} {
		t.Run(format+" emits empty object", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := writeFormattedViolations(format, "0.1.4-test", nil, &stdout, &stderr); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if stderr.Len() != 0 {
				t.Fatalf("expected empty stderr, got %q", stderr.String())
			}
			if stdout.String() != "{}\n" {
				t.Fatalf("got %q, want %q", stdout.String(), "{}\n")
			}
		})
	}
}

func TestFormatRoundTripSchema(t *testing.T) {
	violations := goldenViolations()

	t.Run("json preserves escaped fix hint and omits empty line/col", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if err := writeFormattedViolations(formatJSON, "dev", violations, &stdout, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var parsed jsonOutput
		if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(parsed.Violations) != 3 {
			t.Fatalf("got %d violations, want 3", len(parsed.Violations))
		}
		if parsed.Violations[0].FixHint != violations[0].FixHint {
			t.Fatalf("fix_hint round-trip mismatch:\ngot:  %q\nwant: %q", parsed.Violations[0].FixHint, violations[0].FixHint)
		}
		if parsed.Violations[2].Line != 0 || parsed.Violations[2].Col != 0 {
			t.Fatalf("expected zero line/col for require_files, got %d:%d", parsed.Violations[2].Line, parsed.Violations[2].Col)
		}
	})

	t.Run("sarif omits region for require_files and sorts rules", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if err := writeFormattedViolations(formatSARIF, "dev", violations, &stdout, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var parsed sarifLog
		if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		run := parsed.Runs[0]
		if len(run.Tool.Driver.Rules) != 3 {
			t.Fatalf("got %d rules, want 3", len(run.Tool.Driver.Rules))
		}
		wantRuleOrder := []string{"allow_imports", "forbid_imports", "require_files"}
		for i, wantID := range wantRuleOrder {
			if run.Tool.Driver.Rules[i].ID != wantID {
				t.Errorf("rule[%d].id = %q, want %q", i, run.Tool.Driver.Rules[i].ID, wantID)
			}
		}
		if run.Results[0].Locations[0].PhysicalLocation.Region == nil {
			t.Fatal("expected region for forbid_imports violation")
		}
		if run.Results[2].Locations[0].PhysicalLocation.Region != nil {
			t.Fatal("expected nil region for require_files violation")
		}
	})

	for _, tc := range []struct {
		format       string
		wantDecision string
	}{
		{format: formatAntigravityStop, wantDecision: "continue"},
		{format: formatClaudeStop, wantDecision: "block"},
	} {
		t.Run(tc.format+" round-trips decision and reason", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := writeFormattedViolations(tc.format, "dev", violations, &stdout, &stderr); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			var parsed stopHookOutput
			if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if parsed.Decision != tc.wantDecision {
				t.Fatalf("decision = %q, want %q", parsed.Decision, tc.wantDecision)
			}
			if !strings.Contains(parsed.Reason, violations[0].FixHint) {
				t.Fatalf("reason missing round-tripped fix hint:\ngot:  %q\nwant substring: %q", parsed.Reason, violations[0].FixHint)
			}
		})
	}
}

func TestResolveToolVersion(t *testing.T) {
	if got := resolveToolVersion("1.2.3", nil); got != "1.2.3" {
		t.Fatalf("got %q, want 1.2.3", got)
	}
	readInfo := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "v0.1.4"}}, true
	}
	if got := resolveToolVersion("", readInfo); got != "v0.1.4" {
		t.Fatalf("got %q, want v0.1.4", got)
	}
	readDevel := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true
	}
	if got := resolveToolVersion("", readDevel); got != "dev" {
		t.Fatalf("got %q, want dev", got)
	}
}

func TestFormatAllowInternalImports(t *testing.T) {
	violations := []rules.Violation{
		{
			Scope:   "config",
			Rule:    rules.RuleAllowInternalImports,
			Subject: "github.com/example/app/internal/httpapi",
			Message: `[config] internal import "github.com/example/app/internal/httpapi" is not in allow_internal_imports`,
			File:    "internal/config/config.go",
			Line:    4,
			Col:     2,
			FixHint: "Keep config independent of httpapi.",
		},
	}

	var jsonOut, errBuf bytes.Buffer
	if err := writeFormattedViolations(formatJSON, "0.2.0-test", violations, &jsonOut, &errBuf); err != nil {
		t.Fatalf("json format: %v", err)
	}
	var parsed jsonOutput
	if err := json.Unmarshal(jsonOut.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if len(parsed.Violations) != 1 || parsed.Violations[0].Import != "github.com/example/app/internal/httpapi" || parsed.Violations[0].Rule != rules.RuleAllowInternalImports {
		t.Fatalf("unexpected json violations: %+v", parsed.Violations)
	}

	var sarifOut bytes.Buffer
	if err := writeFormattedViolations(formatSARIF, "0.2.0-test", violations, &sarifOut, &errBuf); err != nil {
		t.Fatalf("sarif format: %v", err)
	}
	var sarif sarifLog
	if err := json.Unmarshal(sarifOut.Bytes(), &sarif); err != nil {
		t.Fatalf("unmarshal sarif: %v", err)
	}
	if len(sarif.Runs) != 1 || len(sarif.Runs[0].Tool.Driver.Rules) != 1 {
		t.Fatalf("unexpected sarif rules: %+v", sarif)
	}
	if got := sarif.Runs[0].Tool.Driver.Rules[0].ShortDescription.Text; !strings.Contains(got, "module-internal") {
		t.Fatalf("unexpected sarif description: %q", got)
	}
}
