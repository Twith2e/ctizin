package database

import (
	"civora/internal/domain"
	"database/sql"
)

// TermSelect is the shared SELECT for terms; callers append their own WHERE.
const TermSelect = `
	SELECT t.id, t.slug, t.title, t.capacity,
	       t.start_date, t.start_precision, t.end_date, t.end_precision,
	       t.how_selected, t.how_ended,
	       p.slug, p.full_name, p.sort_name, p.gender,
	       p.photo_path, p.photo_credit, p.photo_license, p.photo_source_url,
	       p.birth_date, p.birth_date_precision, p.death_date, p.death_date_precision,
	       pa.slug, pa.name, pa.acronym,
	       e.slug,
	       o.slug, o.name, ot.slug, ot.name, ot.level,
	       COALESCE(rs.status, 'unverified')
	FROM terms t
	JOIN offices o ON o.id = t.office_id
	JOIN office_types ot ON ot.id = o.office_type_id
	JOIN people p ON p.id = t.person_id
	LEFT JOIN parties pa ON pa.id = t.party_id
	LEFT JOIN candidacies c ON c.id = t.candidacy_id
	LEFT JOIN elections e ON e.id = c.election_id
	LEFT JOIN record_status rs ON rs.record_type = 'term' AND rs.record_id = t.id
`

// ScanTerm reads one row of TermSelect.
func ScanTerm(rows interface{ Scan(...any) error }) (domain.Term, int64, error) {
	var (
		t                                domain.Term
		id                               int64
		sd, ed, bd, dd                   sql.NullTime
		sp, ep, howEnded, gender, bp, dp sql.NullString
		paSlug, paName, paAcr, election  sql.NullString
		photo                            PhotoScan
	)
	dest := []any{&id, &t.Slug, &t.Title, &t.Capacity,
		&sd, &sp, &ed, &ep, &t.HowSelected, &howEnded,
		&t.Person.Slug, &t.Person.FullName, &t.Person.SortName, &gender}
	dest = append(dest, photo.Dest()...)
	dest = append(dest, &bd, &bp, &dd, &dp,
		&paSlug, &paName, &paAcr, &election,
		&t.Office.Slug, &t.Office.Name, &t.Office.Type.Slug, &t.Office.Type.Name, &t.Office.Type.Level,
		&t.Status)
	err := rows.Scan(dest...)
	if err != nil {
		return t, 0, err
	}
	t.Start = Partial(sd, sp)
	t.End = OptionalPartial(ed, ep)
	t.HowEnded = domain.HowEnded(howEnded.String)
	t.Person.Gender = gender.String
	t.Person.Photo = photo.Photo()
	birth := Partial(bd, bp)
	t.Person.BirthDate = &birth
	t.Person.DeathDate = OptionalPartial(dd, dp)
	if paSlug.Valid {
		t.Party = &domain.Party{Slug: paSlug.String, Name: paName.String, Acronym: paAcr.String}
	}
	t.Election = election.String
	return t, id, nil
}
