package domain

// SearchResults groups what a query matched. Only published records appear.
type SearchResults struct {
	Query     string        `json:"query"`
	People    []PersonHit   `json:"people"`
	Offices   []OfficeHit   `json:"offices"`
	Elections []ElectionHit `json:"elections"`
}

// PersonHit is a person matched by their name or by an alias.
type PersonHit struct {
	Slug     string `json:"slug"`
	FullName string `json:"full_name"`
	// MatchedName is the alias that matched, when it is not the full name.
	MatchedName string `json:"matched_name,omitempty"`
}

type OfficeHit struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Level string `json:"level"`
}

type ElectionHit struct {
	Slug       string `json:"slug"`
	OfficeName string `json:"office_name"`
	Cycle      int    `json:"cycle"`
	HeldOn     string `json:"held_on"`
	Status     string `json:"election_status"`
}
