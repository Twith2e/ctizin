package offices

import (
	"context"
	"ctizin/internal/domain"
	"errors"
)

// ErrNotFound means no published record matched.
var ErrNotFound = errors.New("not found")

type Repository interface {
	// List returns every office, federal first and then by place name.
	List(ctx context.Context) ([]domain.Office, error)
	// FindBySlug returns one office.
	FindBySlug(ctx context.Context, slug string) (*domain.Office, error)
	// HolderOn returns who held the office on a date (YYYY-MM-DD).
	// Terms whose start date is not known to the day are never matched.
	HolderOn(ctx context.Context, officeSlug, date string) (*domain.Term, error)
	// Terms returns every published term of the office, oldest first.
	Terms(ctx context.Context, officeSlug string) ([]domain.Term, error)
}
