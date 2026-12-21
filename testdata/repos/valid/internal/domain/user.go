package domain

import (
	"context"
	"errors"
)

var ErrInvalidUser = errors.New("invalid user")

func ValidateUser(_ context.Context, name string) error {
	if name == "" {
		return ErrInvalidUser
	}
	return nil
}
