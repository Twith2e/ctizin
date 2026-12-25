package domain

// Review is what still needs checking: how many published records sit at each
// label, and the ones a reader could help with.
type Review struct {
	Counts []ReviewCount `json:"counts"`
	// Items lists disputed records first, then unverified ones, for terms,
	// elections and court rulings. Candidacies are counted but not listed:
	// there are too many, and each sits on an election page.
	Items []ReviewItem `json:"items"`
	// Limit is the most items listed for each kind; Counts has the true totals.
	Limit int `json:"limit"`
}

// ReviewCount is the published records of one kind at each label.
type ReviewCount struct {
	Kind         string `json:"kind"` // term, election, candidacy, court_ruling
	Verified     int    `json:"verified"`
	Corroborated int    `json:"corroborated"`
	Unverified   int    `json:"unverified"`
	Disputed     int    `json:"disputed"`
}

type ReviewItem struct {
	Kind     string `json:"kind"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Status   Status `json:"status"`
	// Sources is how many different non-reference publishers support the record.
	Sources int `json:"sources"`
	// Target is the page that shows the record: a person for a term, an
	// election for an election or a court ruling.
	Target ReviewTarget `json:"target"`
}

type ReviewTarget struct {
	Kind string `json:"kind"` // person or election
	Slug string `json:"slug"`
}
