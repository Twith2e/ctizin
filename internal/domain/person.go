package domain

type Person struct {
	ID        int64        `json:"-"`
	Slug      string       `json:"slug"`
	FullName  string       `json:"full_name"`
	SortName  string       `json:"sort_name"`
	Gender    string       `json:"gender,omitempty"`
	BirthDate *PartialDate `json:"birth_date,omitempty"`
	DeathDate *PartialDate `json:"death_date,omitempty"`
	Photo     *Photo       `json:"photo,omitempty"`
}

// Photo is an openly licensed image we link to. It is only ever published with
// its author, its licence and the page that shows the licence.
type Photo struct {
	URL       string `json:"url"`
	Credit    string `json:"credit"`
	License   string `json:"license"`
	SourceURL string `json:"source_url"`
}

type Party struct {
	ID        int64        `json:"-"`
	Slug      string       `json:"slug"`
	Name      string       `json:"name"`
	Acronym   string       `json:"acronym"`
	Founded   *PartialDate `json:"founded,omitempty"`
	Dissolved *PartialDate `json:"dissolved,omitempty"`
}

// PersonCandidacy is one election a person stood in, as shown on their profile.
type PersonCandidacy struct {
	Slug      string     `json:"slug"`
	Election  string     `json:"election"` // election slug
	Office    Office     `json:"office"`
	Cycle     int        `json:"cycle"`
	HeldOn    string     `json:"held_on"`
	Party     *Party     `json:"party,omitempty"`
	Votes     *int64     `json:"votes,omitempty"`
	Outcome   Outcome    `json:"outcome"`
	Status    Status     `json:"status"`
	Citations []Citation `json:"citations,omitempty"`
}

// Profile is a person with the published offices they held and elections they stood in.
type Profile struct {
	Person      Person            `json:"person"`
	Terms       []Term            `json:"terms"`
	Candidacies []PersonCandidacy `json:"candidacies"`
}
