package domain

// Precision says how exactly a date is known. It matches the date_precision enum.
type Precision string

const (
	PrecisionDay     Precision = "day"
	PrecisionMonth   Precision = "month"
	PrecisionYear    Precision = "year"
	PrecisionUnknown Precision = "unknown"
)

// PartialDate is a date that may only be known to the month or year.
// Date is nil when Precision is unknown.
type PartialDate struct {
	Date      *string   `json:"date,omitempty"` // YYYY-MM-DD; first day of the period when month or year
	Precision Precision `json:"precision"`
}

// Status is how well a record is supported. It matches the record_status view.
// A record with no citations has no row there: treat it as StatusUnverified.
type Status string

const (
	StatusVerified     Status = "verified"
	StatusCorroborated Status = "corroborated"
	StatusUnverified   Status = "unverified"
	StatusDisputed     Status = "disputed"
)

type SourceKind string

const (
	SourcePrimary   SourceKind = "primary"
	SourceSecondary SourceKind = "secondary"
	SourceNews      SourceKind = "news"
	SourceReference SourceKind = "reference"
)

type Source struct {
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Publisher   string     `json:"publisher"`
	Kind        SourceKind `json:"kind"`
	URL         string     `json:"url,omitempty"`
	PublishedOn *string    `json:"published_on,omitempty"`
	RetrievedOn string     `json:"retrieved_on"`
}

// Citation links a source to one record. Stance is "supports" or "contradicts";
// Resolution explains why a contradiction no longer applies.
type Citation struct {
	Source     Source `json:"source"`
	Stance     string `json:"stance"`
	Locator    string `json:"locator,omitempty"`
	Resolution string `json:"resolution,omitempty"`
}
