package database

import (
	"civora/internal/domain"
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// Querier is satisfied by *sql.DB and *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func dateString(t time.Time) string { return t.Format("2006-01-02") }

// DateString formats a database date as YYYY-MM-DD.
func DateString(t time.Time) string { return dateString(t) }

// Partial builds a date that is always present: an unset precision reads as unknown.
func Partial(d sql.NullTime, p sql.NullString) domain.PartialDate {
	out := domain.PartialDate{Precision: domain.PrecisionUnknown}
	if p.Valid {
		out.Precision = domain.Precision(p.String)
	}
	if d.Valid {
		s := dateString(d.Time)
		out.Date = &s
	}
	return out
}

// OptionalPartial is nil when the precision is NULL, which the schema uses for
// "has not ended" or "not dissolved".
func OptionalPartial(d sql.NullTime, p sql.NullString) *domain.PartialDate {
	if !p.Valid {
		return nil
	}
	v := Partial(d, p)
	return &v
}

// Citations loads the citations of records in one table, keyed by record id.
// column must be a citations column name written in code, never user input.
func Citations(ctx context.Context, q Querier, column string, ids []int64) (map[int64][]domain.Citation, error) {
	out := map[int64][]domain.Citation{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, fmt.Sprintf(`
		SELECT c.%[1]s, c.stance, c.locator, c.resolution,
		       s.slug, s.title, s.publisher, s.kind, s.url, s.published_on, s.retrieved_on
		FROM citations c JOIN sources s ON s.id = c.source_id
		WHERE c.%[1]s = ANY($1)
		ORDER BY c.%[1]s, c.stance, s.kind, s.slug`, column), pqInt64Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id                       int64
			c                        domain.Citation
			locator, resolution, url sql.NullString
			published                sql.NullTime
			retrieved                time.Time
		)
		if err := rows.Scan(&id, &c.Stance, &locator, &resolution,
			&c.Source.Slug, &c.Source.Title, &c.Source.Publisher, &c.Source.Kind, &url, &published, &retrieved); err != nil {
			return nil, err
		}
		c.Locator, c.Resolution, c.Source.URL = locator.String, resolution.String, url.String
		if published.Valid {
			s := dateString(published.Time)
			c.Source.PublishedOn = &s
		}
		c.Source.RetrievedOn = dateString(retrieved)
		out[id] = append(out[id], c)
	}
	return out, rows.Err()
}

func pqInt64Array(ids []int64) any { return pq.Array(ids) }
