package people

import (
	"civora/internal/database"
	"civora/internal/domain"
	"context"
	"database/sql"
	"errors"
	"time"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }

func (r *Postgres) Profile(ctx context.Context, slug string) (*domain.Profile, error) {
	var (
		p        domain.Profile
		bd, dd   sql.NullTime
		bp, dp   sql.NullString
		gender   sql.NullString
		personID int64
		photo    database.PhotoScan
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT id, slug, full_name, sort_name, gender,
		       birth_date, birth_date_precision, death_date, death_date_precision,
		       `+database.PhotoColumns("people")+`
		FROM people WHERE slug = $1`, slug).
		Scan(append([]any{&personID, &p.Person.Slug, &p.Person.FullName, &p.Person.SortName, &gender, &bd, &bp, &dd, &dp}, photo.Dest()...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Person.Gender = gender.String
	p.Person.Photo = photo.Photo()
	if bp.Valid {
		b := database.Partial(bd, bp)
		p.Person.BirthDate = &b
	}
	p.Person.DeathDate = database.OptionalPartial(dd, dp)

	if p.Terms, err = r.terms(ctx, personID); err != nil {
		return nil, err
	}
	if p.Candidacies, err = r.candidacies(ctx, personID); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Postgres) terms(ctx context.Context, personID int64) ([]domain.Term, error) {
	rows, err := r.db.QueryContext(ctx, database.TermSelect+`
		WHERE t.published AND t.person_id = $1
		ORDER BY t.start_date NULLS FIRST, t.id`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Term{}
	var ids []int64
	for rows.Next() {
		t, id, err := database.ScanTerm(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	cites, err := database.Citations(ctx, r.db, "term_id", ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Citations = cites[ids[i]]
	}
	return out, nil
}

func (r *Postgres) candidacies(ctx context.Context, personID int64) ([]domain.PersonCandidacy, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.slug, e.slug, e.cycle, e.held_on, c.votes, c.outcome,
		       o.slug, o.name, ot.slug, ot.name, ot.level,
		       pa.slug, pa.name, pa.acronym,
		       COALESCE(rs.status, 'unverified')
		FROM candidacies c
		JOIN elections e ON e.id = c.election_id AND e.published
		JOIN offices o ON o.id = e.office_id
		JOIN office_types ot ON ot.id = o.office_type_id
		LEFT JOIN parties pa ON pa.id = c.party_id
		LEFT JOIN record_status rs ON rs.record_type = 'candidacy' AND rs.record_id = c.id
		WHERE c.published AND c.person_id = $1
		ORDER BY e.held_on DESC, c.id`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.PersonCandidacy{}
	var ids []int64
	for rows.Next() {
		var (
			c                       domain.PersonCandidacy
			id                      int64
			held                    time.Time
			votes                   sql.NullInt64
			paSlug, paName, paAcron sql.NullString
		)
		if err := rows.Scan(&id, &c.Slug, &c.Election, &c.Cycle, &held, &votes, &c.Outcome,
			&c.Office.Slug, &c.Office.Name, &c.Office.Type.Slug, &c.Office.Type.Name, &c.Office.Type.Level,
			&paSlug, &paName, &paAcron, &c.Status); err != nil {
			return nil, err
		}
		c.HeldOn = database.DateString(held)
		if votes.Valid {
			c.Votes = &votes.Int64
		}
		if paSlug.Valid {
			c.Party = &domain.Party{Slug: paSlug.String, Name: paName.String, Acronym: paAcron.String}
		}
		out = append(out, c)
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	cites, err := database.Citations(ctx, r.db, "candidacy_id", ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Citations = cites[ids[i]]
	}
	return out, nil
}
