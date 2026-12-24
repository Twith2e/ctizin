package elections

import (
	"context"
	"ctizin/internal/database"
	"ctizin/internal/domain"
	"database/sql"
	"errors"
	"time"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }

const electionSelect = `
	SELECT e.id, e.slug, e.held_on, e.cycle, e.kind, e.status,
	       e.registered, e.accredited, e.valid_votes, e.rejected_votes,
	       o.slug, o.name, ot.slug, ot.name, ot.level, g.slug, g.name, g.kind,
	       COALESCE(rs.status, 'unverified')
	FROM elections e
	JOIN offices o ON o.id = e.office_id
	JOIN office_types ot ON ot.id = o.office_type_id
	JOIN geo_units g ON g.id = o.geo_unit_id
	LEFT JOIN record_status rs ON rs.record_type = 'election' AND rs.record_id = e.id
	WHERE e.published`

func scanElection(row interface{ Scan(...any) error }) (domain.Election, int64, error) {
	var (
		e                                       domain.Election
		id                                      int64
		held                                    time.Time
		registered, accredited, valid, rejected sql.NullInt64
	)
	err := row.Scan(&id, &e.Slug, &held, &e.Cycle, &e.Kind, &e.ElectionStatus,
		&registered, &accredited, &valid, &rejected,
		&e.Office.Slug, &e.Office.Name, &e.Office.Type.Slug, &e.Office.Type.Name, &e.Office.Type.Level,
		&e.Office.Place.Slug, &e.Office.Place.Name, &e.Office.Place.Kind,
		&e.Status)
	e.HeldOn = database.DateString(held)
	e.Registered, e.Accredited = nullInt(registered), nullInt(accredited)
	e.ValidVotes, e.RejectedVotes = nullInt(valid), nullInt(rejected)
	return e, id, err
}

func nullInt(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

func (r *Postgres) FindBySlug(ctx context.Context, slug string) (*domain.Election, error) {
	e, id, err := scanElection(r.db.QueryRowContext(ctx, electionSelect+` AND e.slug = $1`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	cands, ids, err := r.candidacies(ctx, id)
	if err != nil {
		return nil, err
	}
	candCites, err := database.Citations(ctx, r.db, "candidacy_id", ids)
	if err != nil {
		return nil, err
	}
	for i := range cands {
		cands[i].Citations = candCites[ids[i]]
	}
	e.Candidacies = cands

	if e.Rulings, err = r.rulings(ctx, id); err != nil {
		return nil, err
	}
	cites, err := database.Citations(ctx, r.db, "election_id", []int64{id})
	if err != nil {
		return nil, err
	}
	e.Citations = cites[id]
	return &e, nil
}

// candidacies returns the published candidacies of an election, winner first,
// then by votes. Candidates with no recorded votes come last.
func (r *Postgres) candidacies(ctx context.Context, electionID int64) ([]domain.Candidacy, []int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.slug, c.ballot_status, c.votes, c.outcome,
		       p.slug, p.full_name, p.sort_name,
		       `+database.PhotoColumns("p")+`,
		       pa.slug, pa.name, pa.acronym,
		       rm.slug, rm.full_name, rm.sort_name,
		       `+database.PhotoColumns("rm")+`,
		       COALESCE(rs.status, 'unverified')
		FROM candidacies c
		JOIN people p ON p.id = c.person_id
		LEFT JOIN parties pa ON pa.id = c.party_id
		LEFT JOIN people rm ON rm.id = c.running_mate_id
		LEFT JOIN record_status rs ON rs.record_type = 'candidacy' AND rs.record_id = c.id
		WHERE c.published AND c.election_id = $1
		ORDER BY (c.outcome IN ('won', 'won_by_court')) DESC, c.votes DESC NULLS LAST, p.sort_name`, electionID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var out []domain.Candidacy
	var ids []int64
	for rows.Next() {
		var (
			c                      domain.Candidacy
			id                     int64
			votes                  sql.NullInt64
			paSlug, paName, paAcr  sql.NullString
			rmSlug, rmName, rmSort sql.NullString
			photo, rmPhoto         database.PhotoScan
		)
		dest := []any{&id, &c.Slug, &c.BallotStatus, &votes, &c.Outcome,
			&c.Person.Slug, &c.Person.FullName, &c.Person.SortName}
		dest = append(dest, photo.Dest()...)
		dest = append(dest, &paSlug, &paName, &paAcr, &rmSlug, &rmName, &rmSort)
		dest = append(dest, rmPhoto.Dest()...)
		dest = append(dest, &c.Status)
		if err := rows.Scan(dest...); err != nil {
			return nil, nil, err
		}
		c.Person.Photo = photo.Photo()
		c.Votes = nullInt(votes)
		if paSlug.Valid {
			c.Party = &domain.Party{Slug: paSlug.String, Name: paName.String, Acronym: paAcr.String}
		}
		if rmSlug.Valid {
			c.RunningMate = &domain.Person{Slug: rmSlug.String, FullName: rmName.String, SortName: rmSort.String, Photo: rmPhoto.Photo()}
		}
		out = append(out, c)
		ids = append(ids, id)
	}
	return out, ids, rows.Err()
}

func (r *Postgres) rulings(ctx context.Context, electionID int64) ([]domain.CourtRuling, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT cr.id, cr.slug, cr.court, cr.decided_on, cr.summary, COALESCE(rs.status, 'unverified')
		FROM court_rulings cr
		LEFT JOIN record_status rs ON rs.record_type = 'court_ruling' AND rs.record_id = cr.id
		WHERE cr.election_id = $1 ORDER BY cr.decided_on, cr.id`, electionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CourtRuling
	for rows.Next() {
		var c domain.CourtRuling
		var on time.Time
		if err := rows.Scan(&c.ID, &c.Slug, &c.Court, &on, &c.Summary, &c.Status); err != nil {
			return nil, err
		}
		c.DecidedOn = database.DateString(on)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]int64, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	cites, err := database.Citations(ctx, r.db, "court_ruling_id", ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Citations = cites[out[i].ID]
	}
	return out, nil
}

func (r *Postgres) List(ctx context.Context, f Filter) ([]domain.Election, error) {
	rows, err := r.db.QueryContext(ctx, electionSelect+`
		AND ($1 = '' OR o.slug = $1) AND ($2 = 0 OR e.cycle = $2)
		ORDER BY e.held_on DESC, e.id`, f.OfficeSlug, f.Cycle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Election{}
	for rows.Next() {
		e, _, err := scanElection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
