package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadRequireFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "curb.yaml")
	data := `version: 1
layers:
  - name: features
    path: internal/features
    require_files:
      - doc.go
      - "*_test.go"
    fix_hint: "Add doc.go and unit tests."
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(cfg.Layers) != 1 {
		t.Fatalf("expected 1 layer, got %d", len(cfg.Layers))
	}

	want := []string{"doc.go", "*_test.go"}
	if !reflect.DeepEqual(cfg.Layers[0].RequireFiles, want) {
		t.Fatalf("RequireFiles = %v, want %v", cfg.Layers[0].RequireFiles, want)
	}
}
