package search

import (
	"civora/internal/domain"
	"context"
)

// Limit is how many hits each group returns.
const Limit = 10

type Repository interface {
	// Search finds published people, offices and elections whose names contain
	// every token. Tokens come from Tokens.
	Search(ctx context.Context, tokens []string) (*domain.SearchResults, error)
}
