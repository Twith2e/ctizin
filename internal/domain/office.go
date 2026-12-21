package domain

type Level string

const (
	LevelFederal Level = "federal"
	LevelState   Level = "state"
	LevelLocal   Level = "local"
)

type OfficeType struct {
	ID          int64  `json:"-"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Level       Level  `json:"level"`
	Description string `json:"description,omitempty"`
}

// Place is the geographic unit an office belongs to: a state, or the country
// for federal offices. Clients group offices and elections by it.
type Place struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Office is one seat, such as the governorship of one state.
// It exists independently of whoever holds it.
type Office struct {
	ID        int64      `json:"-"`
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	Type      OfficeType `json:"type"`
	Place     Place      `json:"place"`
	GeoUnitID int64      `json:"-"`
}

type Capacity string

const (
	CapacitySubstantive Capacity = "substantive"
	CapacityActing      Capacity = "acting"
)

type HowSelected string

const (
	SelectedElected                  HowSelected = "elected"
	SelectedCourtDeclaration         HowSelected = "court_declaration"
	SelectedConstitutionalSuccession HowSelected = "constitutional_succession"
	SelectedChosenByParliament       HowSelected = "chosen_by_parliament"
	SelectedAppointed                HowSelected = "appointed"
	SelectedMilitaryAppointment      HowSelected = "military_appointment"
	SelectedMilitarySeizure          HowSelected = "military_seizure"
	SelectedUnknown                  HowSelected = "unknown"
)

type HowEnded string

const (
	EndedTermCompleted     HowEnded = "term_completed"
	EndedDied              HowEnded = "died"
	EndedResigned          HowEnded = "resigned"
	EndedImpeached         HowEnded = "impeached"
	EndedRemovedByCourt    HowEnded = "removed_by_court"
	EndedMilitaryCoup      HowEnded = "military_coup"
	EndedActingPeriodEnded HowEnded = "acting_period_ended"
	EndedOther             HowEnded = "other"
	EndedUnknown           HowEnded = "unknown"
)

// Term is one mandate: one person in one office, from one election and one oath.
// It covers [Start, End): End is the day the person left, nil while serving.
type Term struct {
	ID          int64        `json:"-"`
	Slug        string       `json:"slug"`
	Person      Person       `json:"person"`
	Office      Office       `json:"office"`
	Party       *Party       `json:"party,omitempty"` // party on taking office
	Title       string       `json:"title"`           // as held then: Governor, Military Governor...
	Capacity    Capacity     `json:"capacity"`
	Start       PartialDate  `json:"start"`
	End         *PartialDate `json:"end,omitempty"` // nil while serving
	HowSelected HowSelected  `json:"how_selected"`
	HowEnded    HowEnded     `json:"how_ended,omitempty"`
	Election    string       `json:"election,omitempty"` // slug of the election that produced it
	Status      Status       `json:"status"`
	Citations   []Citation   `json:"citations,omitempty"`
	// Acting is set only by the holder lookup: the acting holder in force on
	// that day alongside this substantive one.
	Acting *Term `json:"acting,omitempty"`
}
