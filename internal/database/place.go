package database

// PlaceColumns and PlaceJoin give an office its place for grouping and display:
// the state, for a district office such as a Senate seat, and otherwise the
// unit the office is attached to. Use them together, with the offices table
// aliased as o.
const (
	PlaceColumns = `COALESCE(ps.slug, g.slug), COALESCE(ps.name, g.name), COALESCE(ps.kind, g.kind)`
	PlaceJoin    = `
	JOIN geo_units g ON g.id = o.geo_unit_id
	LEFT JOIN geo_links gl ON gl.from_id = g.id AND gl.kind = 'part_of' AND gl.valid_to IS NULL
	LEFT JOIN geo_units ps ON ps.id = gl.to_id AND ps.kind = 'state'`
)
