package importer

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// sheet is one CSV file: a header and its data rows.
type sheet struct {
	name   string
	header map[string]bool
	rows   []map[string]string
	lines  []int // CSV line number of each row, for error messages
}

func readSheet(dir, name string) (*sheet, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("%s: empty file", name)
	}

	s := &sheet{name: name, header: map[string]bool{}}
	head := records[0]
	if len(head) > 0 {
		head[0] = strings.TrimPrefix(head[0], "\ufeff")
	}
	for i := range head {
		head[i] = strings.TrimSpace(head[i])
		s.header[head[i]] = true
	}
	for i, rec := range records[1:] {
		row := make(map[string]string, len(head))
		for j, col := range head {
			row[col] = strings.TrimSpace(rec[j])
		}
		s.rows = append(s.rows, row)
		s.lines = append(s.lines, i+2)
	}
	return s, nil
}

// rowCtx reads values from one row. The first problem is kept in err and later
// reads become no-ops, so a loader can read every field and check err once.
type rowCtx struct {
	im   *Importer
	sh   *sheet
	line int
	vals map[string]string
	err  error
}

func (rc *rowCtx) fail(col, format string, args ...any) {
	if rc.err == nil {
		rc.err = fmt.Errorf("%s: %s", col, fmt.Sprintf(format, args...))
	}
}

func (rc *rowCtx) get(col string) string { return rc.vals[col] }

// photo reads the five photo cells. They are all blank or all filled in: an
// image is never published without its author, licence and source page.
func (rc *rowCtx) photo() []any {
	cols := []string{"photo_url", "photo_credit", "photo_license", "photo_source_url", "photo_retrieved_on"}
	filled := 0
	for _, c := range cols {
		if rc.vals[c] != "" {
			filled++
		}
	}
	if filled == 0 {
		return []any{nil, nil, nil, nil, nil}
	}
	for _, c := range cols {
		if rc.vals[c] == "" {
			rc.fail(c, "required when any photo column is filled in")
		}
	}
	return []any{rc.opt("photo_url"), rc.opt("photo_credit"), rc.opt("photo_license"),
		rc.opt("photo_source_url"), rc.fullDate("photo_retrieved_on", false)}
}

func (rc *rowCtx) req(col string) any {
	v := rc.vals[col]
	if v == "" {
		rc.fail(col, "required")
		return nil
	}
	return v
}

func (rc *rowCtx) opt(col string) any {
	if v := rc.vals[col]; v != "" {
		return v
	}
	return nil
}

// withDefault is opt, but a blank cell becomes def.
func (rc *rowCtx) withDefault(col, def string) any {
	if v := rc.vals[col]; v != "" {
		return v
	}
	return def
}

func (rc *rowCtx) optInt(col string) any {
	v := rc.vals[col]
	if v == "" {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		rc.fail(col, "%q is not a whole number", v)
		return nil
	}
	return n
}

func (rc *rowCtx) reqInt(col string) any {
	if rc.vals[col] == "" {
		rc.fail(col, "required")
		return nil
	}
	return rc.optInt(col)
}

// fullDate reads a complete YYYY-MM-DD date; blank gives nil.
func (rc *rowCtx) fullDate(col string, required bool) any {
	v := rc.vals[col]
	if v == "" {
		if required {
			rc.fail(col, "required")
		}
		return nil
	}
	d, p, err := parseDate(v)
	if err != nil || p != precDay {
		rc.fail(col, "%q must be a full date, YYYY-MM-DD", v)
		return nil
	}
	return d
}

// knownDate reads a date whose absence means "not known": blank and
// "unknown" both give (nil, "unknown").
func (rc *rowCtx) knownDate(col string) (date, prec any) {
	v := rc.vals[col]
	if v == "" || v == precUnknown {
		return nil, precUnknown
	}
	d, p, err := parseDate(v)
	if err != nil {
		rc.fail(col, "%v", err)
		return nil, precUnknown
	}
	return d, p
}

// endDate reads the end of something that may still be going: blank gives
// (nil, nil) for "still going", "unknown" gives (nil, "unknown") for "ended on
// an unknown date".
func (rc *rowCtx) endDate(col string) (date, prec any) {
	v := rc.vals[col]
	if v == "" {
		return nil, nil
	}
	if v == precUnknown {
		return nil, precUnknown
	}
	d, p, err := parseDate(v)
	if err != nil {
		rc.fail(col, "%v", err)
		return nil, nil
	}
	return d, p
}

// ref looks up a record loaded earlier in this run by its sheet key.
func (rc *rowCtx) ref(col, table string, required bool) any {
	v := rc.vals[col]
	if v == "" {
		if required {
			rc.fail(col, "required")
		}
		return nil
	}
	id, ok := rc.im.ids[table][v]
	if !ok {
		rc.fail(col, "no %s with key %q", table, v)
		return nil
	}
	return id
}
