package review

import (
	"civora/internal/domain"
	"context"
	"database/sql"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }

func (r *Postgres) Review(ctx context.Context) (*domain.Review, error) {
	counts, err := r.counts(ctx)
	if err != nil {
		return nil, err
	}
	items, err := r.items(ctx)
	if err != nil {
		return nil, err
	}
	return &domain.Review{Counts: counts, Items: items, Limit: Limit}, nil
}

func (r *Postgres) counts(ctx context.Context) ([]domain.ReviewCount, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT kind, status, count(*) FROM (
			SELECT 'term' AS kind, COALESCE(rs.status, 'unverified') AS status
			FROM terms t
			LEFT JOIN record_status rs ON rs.record_type = 'term' AND rs.record_id = t.id
			WHERE t.published
			UNION ALL
			SELECT 'election', COALESCE(rs.status, 'unverified')
			FROM elections e
			LEFT JOIN record_status rs ON rs.record_type = 'election' AND rs.record_id = e.id
			WHERE e.published
			UNION ALL
			SELECT 'candidacy', COALESCE(rs.status, 'unverified')
			FROM candidacies c
			LEFT JOIN record_status rs ON rs.record_type = 'candidacy' AND rs.record_id = c.id
			WHERE c.published
			UNION ALL
			SELECT 'court_ruling', COALESCE(rs.status, 'unverified')
			FROM court_rulings cr
			JOIN elections e ON e.id = cr.election_id AND e.published
			LEFT JOIN record_status rs ON rs.record_type = 'court_ruling' AND rs.record_id = cr.id
		) x GROUP BY kind, status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	by := map[string]*domain.ReviewCount{}
	order := []string{"term", "election", "candidacy", "court_ruling"}
	for _, k := range order {
		by[k] = &domain.ReviewCount{Kind: k}
	}
	for rows.Next() {
		var kind, status string
		var n int
		if err := rows.Scan(&kind, &status, &n); err != nil {
			return nil, err
		}
		c := by[kind]
		switch status {
		case "verified":
			c.Verified = n
		case "corroborated":
			c.Corroborated = n
		case "disputed":
			c.Disputed = n
		default:
			c.Unverified += n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]domain.ReviewCount, 0, len(order))
	for _, k := range order {
		out = append(out, *by[k])
	}
	return out, nil
}

// items lists, for each kind, the disputed records and then the unverified ones.
func (r *Postgres) items(ctx context.Context) ([]domain.ReviewItem, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT kind, slug, title, subtitle, status, sources, target_kind, target_slug FROM (
			SELECT x.*, row_number() OVER (PARTITION BY kind ORDER BY
				CASE status WHEN 'disputed' THEN 0 ELSE 1 END, title, slug) AS n
			FROM (
				SELECT 'term' AS kind, t.slug, p.full_name AS title,
				       o.name || ' (' || COALESCE(to_char(t.start_date, 'YYYY'), 'date unknown') || ')' AS subtitle,
				       COALESCE(rs.status, 'unverified') AS status,
				       (SELECT count(DISTINCT lower(s.publisher)) FROM citations c JOIN sources s ON s.id = c.source_id
				        WHERE c.term_id = t.id AND c.stance = 'supports' AND s.kind <> 'reference') AS sources,
				       'person' AS target_kind, p.slug AS target_slug
				FROM terms t
				JOIN people p ON p.id = t.person_id
				JOIN offices o ON o.id = t.office_id
				LEFT JOIN record_status rs ON rs.record_type = 'term' AND rs.record_id = t.id
				WHERE t.published
				UNION ALL
				SELECT 'election', e.slug, o.name || ' ' || e.cycle,
				       to_char(e.held_on, 'YYYY-MM-DD'),
				       COALESCE(rs.status, 'unverified'),
				       (SELECT count(DISTINCT lower(s.publisher)) FROM citations c JOIN sources s ON s.id = c.source_id
				        WHERE c.election_id = e.id AND c.stance = 'supports' AND s.kind <> 'reference'),
				       'election', e.slug
				FROM elections e
				JOIN offices o ON o.id = e.office_id
				LEFT JOIN record_status rs ON rs.record_type = 'election' AND rs.record_id = e.id
				WHERE e.published
				UNION ALL
				SELECT 'court_ruling', cr.slug, cr.court,
				       o.name || ' ' || e.cycle || ', ' || to_char(cr.decided_on, 'YYYY-MM-DD'),
				       COALESCE(rs.status, 'unverified'),
				       (SELECT count(DISTINCT lower(s.publisher)) FROM citations c JOIN sources s ON s.id = c.source_id
				        WHERE c.court_ruling_id = cr.id AND c.stance = 'supports' AND s.kind <> 'reference'),
				       'election', e.slug
				FROM court_rulings cr
				JOIN elections e ON e.id = cr.election_id AND e.published
				JOIN offices o ON o.id = e.office_id
				LEFT JOIN record_status rs ON rs.record_type = 'court_ruling' AND rs.record_id = cr.id
			) x
			WHERE x.status IN ('disputed', 'unverified')
		) y WHERE n <= $1
		ORDER BY kind, n`, Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ReviewItem{}
	for rows.Next() {
		var it domain.ReviewItem
		if err := rows.Scan(&it.Kind, &it.Slug, &it.Title, &it.Subtitle, &it.Status, &it.Sources,
			&it.Target.Kind, &it.Target.Slug); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
