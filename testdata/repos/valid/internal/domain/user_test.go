package domain

import (
	"context"
	"database/sql"
	"testing"
)

// Test files are skipped by forbid_imports and allow_imports.
func TestValidateUser(t *testing.T) {
	var _ *sql.DB
	if err := ValidateUser(context.Background(), "alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
