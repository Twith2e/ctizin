package people

import (
	"civora/internal/domain"
	"context"
	"errors"
)

// ErrNotFound means no person matched the slug.
var ErrNotFound = errors.New("not found")

type Repository interface {
	// Profile returns a person with their published terms (oldest first) and
	// published candidacies (newest first).
	Profile(ctx context.Context, slug string) (*domain.Profile, error)
}
