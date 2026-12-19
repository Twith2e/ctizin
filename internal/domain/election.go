package domain

type ElectionKind string

const (
	ElectionGeneral       ElectionKind = "general"
	ElectionOffCycle      ElectionKind = "off_cycle"
	ElectionRerun         ElectionKind = "rerun"
	ElectionSupplementary ElectionKind = "supplementary"
	ElectionByElection    ElectionKind = "by_election"
)

type ElectionStatus string

const (
	ElectionScheduled        ElectionStatus = "scheduled"
	ElectionHeld             ElectionStatus = "held"
	ElectionPostponed        ElectionStatus = "postponed"
	ElectionAnnulled         ElectionStatus = "annulled"
	ElectionNullifiedByCourt ElectionStatus = "nullified_by_court"
)

type BallotStatus string

const (
	BallotOn           BallotStatus = "on_ballot"
	BallotWithdrawn    BallotStatus = "withdrawn"
	BallotDisqualified BallotStatus = "disqualified"
	BallotSubstituted  BallotStatus = "substituted"
)

type Outcome string

const (
	OutcomePending       Outcome = "pending"
	OutcomeWon           Outcome = "won"
	OutcomeLost          Outcome = "lost"
	OutcomeWonOverturned Outcome = "won_overturned"
	OutcomeWonByCourt    Outcome = "won_by_court"
	OutcomeUnknown       Outcome = "unknown"
)

// Candidacy is one person standing in one election. Votes is nil when not recorded.
type Candidacy struct {
	ID           int64        `json:"-"`
	Slug         string       `json:"slug"`
	Person       Person       `json:"person"`
	Party        *Party       `json:"party,omitempty"`
	RunningMate  *Person      `json:"running_mate,omitempty"`
	BallotStatus BallotStatus `json:"ballot_status"`
	Votes        *int64       `json:"votes,omitempty"`
	Outcome      Outcome      `json:"outcome"`
	Status       Status       `json:"status"`
	Citations    []Citation   `json:"citations,omitempty"`
}

type CourtRuling struct {
	ID        int64      `json:"-"`
	Slug      string     `json:"slug"`
	Court     string     `json:"court"`
	DecidedOn string     `json:"decided_on"`
	Summary   string     `json:"summary"`
	Status    Status     `json:"status"`
	Citations []Citation `json:"citations,omitempty"`
}

// Election is one contest for one office on one date. The totals are nil when unknown.
type Election struct {
	ID             int64          `json:"-"`
	Slug           string         `json:"slug"`
	Office         Office         `json:"office"`
	HeldOn         string         `json:"held_on"` // scheduled date if not yet held
	Cycle          int            `json:"cycle"`
	Kind           ElectionKind   `json:"kind"`
	ElectionStatus ElectionStatus `json:"election_status"`
	Registered     *int64         `json:"registered,omitempty"`
	Accredited     *int64         `json:"accredited,omitempty"`
	ValidVotes     *int64         `json:"valid_votes,omitempty"`
	RejectedVotes  *int64         `json:"rejected_votes,omitempty"`
	Status         Status         `json:"status"`
	Candidacies    []Candidacy    `json:"candidacies,omitempty"`
	Rulings        []CourtRuling  `json:"rulings,omitempty"`
	Citations      []Citation     `json:"citations,omitempty"`
}
