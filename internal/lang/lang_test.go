package lang

import "testing"

type stubAnalyzer struct {
	skipDirs   []string
	modulePath string
}

func (s stubAnalyzer) Name() string                          { return "stub" }
func (s stubAnalyzer) IsSourceFile(string) bool              { return false }
func (s stubAnalyzer) IsTestFile(string) bool                { return false }
func (s stubAnalyzer) SkipDirs() []string                    { return s.skipDirs }
func (s stubAnalyzer) ParseImports(string) ([]Import, error) { return nil, nil }

type stubModuleAnalyzer struct {
	stubAnalyzer
}

func (s stubModuleAnalyzer) ModulePath() string { return s.modulePath }

func TestShouldSkipDir(t *testing.T) {
	a := stubAnalyzer{skipDirs: []string{"testdata", "vendor", ".*", "_*"}}

	cases := []struct {
		name string
		want bool
	}{
		{name: "testdata", want: true},
		{name: "vendor", want: true},
		{name: ".git", want: true},
		{name: ".hidden", want: true},
		{name: "_draft", want: true},
		{name: "internal", want: false},
		{name: "my_pkg", want: false},
		{name: "testdata2", want: false},
		{name: "", want: false},
	}

	for _, tc := range cases {
		if got := ShouldSkipDir(a, tc.name); got != tc.want {
			t.Errorf("ShouldSkipDir(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}

	if ShouldSkipDir(nil, "testdata") {
		t.Error("ShouldSkipDir(nil, ...) = true, want false")
	}
}

func TestModulePathOf(t *testing.T) {
	if got := ModulePathOf(nil); got != "" {
		t.Fatalf("ModulePathOf(nil) = %q, want empty", got)
	}
	if got := ModulePathOf(stubAnalyzer{}); got != "" {
		t.Fatalf("ModulePathOf(non-module) = %q, want empty", got)
	}
	ma := stubModuleAnalyzer{stubAnalyzer: stubAnalyzer{modulePath: "github.com/example/app"}}
	if got := ModulePathOf(ma); got != "github.com/example/app" {
		t.Fatalf("ModulePathOf(module) = %q, want %q", got, "github.com/example/app")
	}
}
