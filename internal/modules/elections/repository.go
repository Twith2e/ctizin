package elections

import (
	"civora/internal/domain"
	"context"
	"errors"
)

var ErrNotFound = errors.New("not found")

// Filter narrows List. Empty fields match everything.
type Filter struct {
	OfficeSlug string
	Cycle      int
}

type Repository interface {
	// FindBySlug returns one published election with its published candidacies,
	// court rulings and citations.
	FindBySlug(ctx context.Context, slug string) (*domain.Election, error)
	// List returns published elections, newest first, without candidacies.
	List(ctx context.Context, f Filter) ([]domain.Election, error)
}
