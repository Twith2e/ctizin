package review

import (
	"civora/internal/domain"
	"context"
)

// Limit is the most items listed for each kind of record.
const Limit = 300

type Repository interface {
	// Review counts published records by label and lists the disputed and
	// unverified terms, elections and court rulings.
	Review(ctx context.Context) (*domain.Review, error)
}
