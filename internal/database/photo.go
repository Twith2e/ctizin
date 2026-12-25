package database

import (
	"civora/internal/domain"
	"database/sql"
)

// PhotoColumns lists the people photo columns for a table alias, in the order
// PhotoScan.Dest expects them.
func PhotoColumns(alias string) string {
	return alias + ".photo_path, " + alias + ".photo_credit, " + alias + ".photo_license, " + alias + ".photo_source_url"
}

// PhotoScan receives the photo columns, which are all NULL or all set.
type PhotoScan struct{ url, credit, license, source sql.NullString }

func (s *PhotoScan) Dest() []any { return []any{&s.url, &s.credit, &s.license, &s.source} }

// Photo returns nil when the person has no photo.
func (s *PhotoScan) Photo() *domain.Photo {
	if !s.url.Valid {
		return nil
	}
	return &domain.Photo{URL: s.url.String, Credit: s.credit.String, License: s.license.String, SourceURL: s.source.String}
}
