package offices

import (
	"context"
	"ctizin/internal/database"
	"ctizin/internal/domain"
	"database/sql"
	"errors"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }

func (r *Postgres) FindBySlug(ctx context.Context, slug string) (*domain.Office, error) {
	var o domain.Office
	var desc sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT o.slug, o.name, ot.slug, ot.name, ot.level, ot.description,
		       g.slug, g.name, g.kind
		FROM offices o
		JOIN office_types ot ON ot.id = o.office_type_id
		JOIN geo_units g ON g.id = o.geo_unit_id
		WHERE o.slug = $1`, slug).
		Scan(&o.Slug, &o.Name, &o.Type.Slug, &o.Type.Name, &o.Type.Level, &desc,
			&o.Place.Slug, &o.Place.Name, &o.Place.Kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	o.Type.Description = desc.String
	return &o, err
}

// List returns every office, federal first and then by place name.
func (r *Postgres) List(ctx context.Context) ([]domain.Office, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT o.slug, o.name, ot.slug, ot.name, ot.level, g.slug, g.name, g.kind
		FROM offices o
		JOIN office_types ot ON ot.id = o.office_type_id
		JOIN geo_units g ON g.id = o.geo_unit_id
		ORDER BY (ot.level = 'federal') DESC, g.name, o.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Office{}
	for rows.Next() {
		var o domain.Office
		if err := rows.Scan(&o.Slug, &o.Name, &o.Type.Slug, &o.Type.Name, &o.Type.Level,
			&o.Place.Slug, &o.Place.Name, &o.Place.Kind); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

const termSelect = database.TermSelect + `
	WHERE t.published AND o.slug = $1`

func scanTerm(row interface{ Scan(...any) error }) (domain.Term, int64, error) {
	return database.ScanTerm(row)
}

func (r *Postgres) HolderOn(ctx context.Context, officeSlug, date string) (*domain.Term, error) {
	t, err := r.termOn(ctx, officeSlug, date, "")
	if err != nil {
		return nil, err
	}
	// An acting holder can serve alongside the substantive one, for example
	// while the president is incapacitated. Report both, never swap them.
	if t.Capacity == domain.CapacitySubstantive {
		a, err := r.termOn(ctx, officeSlug, date, "AND t.capacity = 'acting'")
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		t.Acting = a
	}
	return t, nil
}

// termOn finds the best published term in force on a date; extra narrows it.
func (r *Postgres) termOn(ctx context.Context, officeSlug, date, extra string) (*domain.Term, error) {
	row := r.db.QueryRowContext(ctx, termSelect+`
		AND t.start_precision = 'day' AND t.start_date <= $2::date
		AND (t.end_date IS NULL OR $2::date < t.end_date) `+extra+`
		ORDER BY (t.capacity = 'substantive') DESC, t.start_date DESC
		LIMIT 1`, officeSlug, date)
	t, id, err := scanTerm(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	cites, err := database.Citations(ctx, r.db, "term_id", []int64{id})
	if err != nil {
		return nil, err
	}
	t.Citations = cites[id]
	return &t, nil
}

func (r *Postgres) Terms(ctx context.Context, officeSlug string) ([]domain.Term, error) {
	rows, err := r.db.QueryContext(ctx, termSelect+` ORDER BY t.start_date NULLS FIRST, t.id`, officeSlug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Term
	var ids []int64
	for rows.Next() {
		t, id, err := scanTerm(rows)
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
