package importer

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Date precisions, matching the date_precision enum.
const (
	precDay     = "day"
	precMonth   = "month"
	precYear    = "year"
	precUnknown = "unknown"
)

// parseDate reads "2006-01-02", "2006-01" or "2006". A month or year is stored
// as the first day of that period, which is what the database CHECKs expect.
func parseDate(s string) (date, precision string, err error) {
	var layout string
	switch len(s) {
	case 4:
		layout, precision = "2006", precYear
	case 7:
		layout, precision = "2006-01", precMonth
	case 10:
		layout, precision = "2006-01-02", precDay
	default:
		return "", "", fmt.Errorf("%q is not a date: use YYYY-MM-DD, YYYY-MM or YYYY", s)
	}
	t, err := time.Parse(layout, s)
	if err != nil {
		return "", "", fmt.Errorf("%q is not a valid date: use YYYY-MM-DD, YYYY-MM or YYYY", s)
	}
	return t.Format("2006-01-02"), precision, nil
}

// normalizeName lower-cases a name, strips accents and punctuation, and
// collapses whitespace, so "Ọlájídé  Adédìrán" matches "olajide adediran".
func normalizeName(s string) string {
	var b strings.Builder
	space := true
	for _, r := range norm.NFD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			space = false
		default:
			if !space {
				b.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// splitList splits "a;b; c" into ["a" "b" "c"], dropping blanks and repeats.
func splitList(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part != "" && !seen[part] {
			seen[part] = true
			out = append(out, part)
		}
	}
	return out
}
