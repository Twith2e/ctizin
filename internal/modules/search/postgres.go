package search

import (
	"context"
	"ctizin/internal/database"
	"ctizin/internal/domain"
	"database/sql"
	"strings"
	"time"

	"github.com/lib/pq"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }

// haystack is what a token is looked for in: the text with punctuation kept as
// spaces, then the same text with all of it squashed. So "Sanwo-Olu" is found
// by "sanwo", "olu" and "sanwoolu". expr must be code, never user input.
func haystack(expr string) string {
	return `(lower(regexp_replace(` + expr + `, '[^[:alnum:]]+', ' ', 'g')) || ' ' ||
	         lower(regexp_replace(` + expr + `, '[^[:alnum:]]+', '', 'g')))`
}

// hasAll is true when every token occurs in the haystack.
func hasAll(hay, tokensParam string) string {
	return `NOT EXISTS (SELECT 1 FROM unnest(` + tokensParam + `::text[]) AS t(w) WHERE position(t.w IN ` + hay + `) = 0)`
}

func (r *Postgres) Search(ctx context.Context, tokens []string) (*domain.SearchResults, error) {
	out := &domain.SearchResults{
		People: []domain.PersonHit{}, Offices: []domain.OfficeHit{}, Elections: []domain.ElectionHit{},
	}
	var err error
	if out.People, err = r.people(ctx, tokens); err != nil {
		return nil, err
	}
	if out.Offices, err = r.offices(ctx, tokens); err != nil {
		return nil, err
	}
	if out.Elections, err = r.elections(ctx, tokens); err != nil {
		return nil, err
	}
	return out, nil
}

// people matches the full name and every alias, ranks exact names first, then
// names starting with the query, then the rest. Merged duplicates and people
// with nothing published are left out.
func (r *Postgres) people(ctx context.Context, tokens []string) ([]domain.PersonHit, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT slug, full_name, name FROM (
			SELECT DISTINCT ON (p.id) p.id, p.slug, p.full_name, p.sort_name, n.name,
			       CASE WHEN lower(regexp_replace(n.name, '[^[:alnum:]]+', '', 'g')) = $2 THEN 0
			            WHEN lower(regexp_replace(n.name, '[^[:alnum:]]+', '', 'g')) LIKE $2 || '%' THEN 1
			            ELSE 2 END AS rank
			FROM people p
			CROSS JOIN LATERAL (
				SELECT p.full_name AS name
				UNION ALL SELECT pn.name FROM person_names pn WHERE pn.person_id = p.id
			) n
			WHERE p.merged_into_id IS NULL
			  AND (EXISTS (SELECT 1 FROM terms t WHERE t.person_id = p.id AND t.published)
			    OR EXISTS (SELECT 1 FROM candidacies c JOIN elections e ON e.id = c.election_id AND e.published
			               WHERE c.person_id = p.id AND c.published))
			  AND `+hasAll(haystack("n.name"), "$1")+`
			ORDER BY p.id, rank, (n.name = p.full_name) DESC
		) best
		ORDER BY rank, sort_name
		LIMIT $3`, pq.Array(tokens), strings.Join(tokens, ""), Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.PersonHit{}
	for rows.Next() {
		var h domain.PersonHit
		var matched string
		if err := rows.Scan(&h.Slug, &h.FullName, &matched); err != nil {
			return nil, err
		}
		if matched != h.FullName {
			h.MatchedName = matched
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *Postgres) offices(ctx context.Context, tokens []string) ([]domain.OfficeHit, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT o.slug, o.name, ot.level
		FROM offices o JOIN office_types ot ON ot.id = o.office_type_id
		WHERE `+hasAll(haystack("o.name"), "$1")+`
		ORDER BY o.name LIMIT $2`, pq.Array(tokens), Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.OfficeHit{}
	for rows.Next() {
		var h domain.OfficeHit
		if err := rows.Scan(&h.Slug, &h.Name, &h.Level); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// elections are matched on "<office name> <year>", so "lagos 2019" works.
func (r *Postgres) elections(ctx context.Context, tokens []string) ([]domain.ElectionHit, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT e.slug, o.name, e.cycle, e.held_on, e.status
		FROM elections e JOIN offices o ON o.id = e.office_id
		WHERE e.published AND `+hasAll(haystack("o.name || ' ' || e.cycle::text"), "$1")+`
		ORDER BY e.held_on DESC LIMIT $2`, pq.Array(tokens), Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.ElectionHit{}
	for rows.Next() {
		var h domain.ElectionHit
		var held time.Time
		if err := rows.Scan(&h.Slug, &h.OfficeName, &h.Cycle, &held, &h.Status); err != nil {
			return nil, err
		}
		h.HeldOn = database.DateString(held)
		out = append(out, h)
	}
	return out, rows.Err()
}
