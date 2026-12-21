package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunValidate(t *testing.T) {
	configsDir := filepath.Join("..", "..", "testdata", "configs")

	t.Run("valid fixture config", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join(configsDir, "valid.yaml")

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", stderr.String())
		}
		if !strings.Contains(stdout.String(), "is valid (2 layers)") {
			t.Fatalf("unexpected stdout: %q", stdout.String())
		}
	})

	t.Run("repository curb.yaml is valid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join("..", "..", "curb.yaml")

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "is valid (") {
			t.Fatalf("unexpected stdout: %q", stdout.String())
		}
	})

	t.Run("invalid fixture config returns error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join(configsDir, "invalid_missing_layer_fields.yaml")

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if stdout.Len() != 0 {
			t.Fatalf("expected empty stdout, got %q", stdout.String())
		}
		out := stderr.String()
		if !strings.Contains(out, "name is required") || !strings.Contains(out, "path is required") {
			t.Fatalf("unexpected stderr: %q", out)
		}
	})

	t.Run("missing config file returns error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := filepath.Join(t.TempDir(), "missing.yaml")

		code := runValidate([]string{"--config", path}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "curb validate:") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})
}

func TestRunCheck(t *testing.T) {
	t.Run("valid fixture repo passes", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repos", "valid"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		var stderr bytes.Buffer
		code := runCheck([]string{"--config", "curb.yaml"}, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", stderr.String())
		}
	})

	t.Run("violations fixture repo respects exit-code and prints hints", func(t *testing.T) {
		repoDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repos", "violations"))
		if err != nil {
			t.Fatalf("abs path: %v", err)
		}
		t.Chdir(repoDir)

		var stderr bytes.Buffer
		code := runCheck([]string{"--config", "curb.yaml", "--exit-code", "2"}, &stderr)
		if code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		out := stderr.String()
		for _, want := range []string{
			`internal/domain/user.go:5:2: [domain] forbidden import "database/sql"`,
			`internal/domain/user.go:6:2: [domain] forbidden import "github.com/example/app/internal/store"`,
			`internal/domain/user.go:7:2: [domain] forbidden import "net/http/httptest"`,
			`internal/domain/user.go:6:2: [domain] import "github.com/example/app/internal/store" is not in allow_imports`,
			`internal/features/billing: [features] missing required file "doc.go"`,
			`internal/features/billing: [features] missing required file "*_test.go"`,
			"  Fix: Keep transport and database details out of internal/domain.",
			"  Fix: Domain packages may only import approved packages.",
			"  Fix: Add doc.go and unit tests to every feature package.",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("stderr missing %q\nfull output:\n%s", want, out)
			}
		}
	})

	t.Run("invalid config returns exit code 1", func(t *testing.T) {
		var stderr bytes.Buffer
		path := filepath.Join("..", "..", "testdata", "configs", "invalid_bad_version.yaml")

		code := runCheck([]string{"--config", path}, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "unsupported version 2") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})
}
