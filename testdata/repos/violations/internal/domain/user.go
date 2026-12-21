package domain

import (
	"context"
	"database/sql"
	"github.com/example/app/internal/store"
	"net/http/httptest"
)

var (
	_ = context.Background
	_ = sql.Open
	_ = store.ErrNotFound
	_ = httptest.NewRecorder
)
