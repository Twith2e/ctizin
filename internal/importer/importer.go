// Package importer loads the research sheets in data/sheets into Postgres.
//
// A run is one transaction. It is safe to repeat: rows are matched on their
// sheet key (stored in the slug column), unchanged rows are left alone, and
// citations are only ever added. Nothing is published unless the database's own
// evidence rules accept it.
package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/lib/pq"
)

type Options struct {
	Dir    string    // folder holding the CSV sheets
	Reason string    // recorded in data_revisions for every change
	DryRun bool      // do everything, then roll back
	Out    io.Writer // progress and summary
}

// ErrInvalidSheets means one or more rows were rejected. Nothing was saved.
var ErrInvalidSheets = errors.New("sheets contain errors; nothing was imported")

type stats struct {
	file                         string
	rows, added, changed, same   int
	citationsAdded, citationsOld int
	citationsResolved            int
}

type Importer struct {
	tx       *sql.Tx
	dir      string
	out      io.Writer
	ids      map[string]map[string]int64 // table -> sheet key -> row id
	stats    []*stats
	errs     []string
	blocked  []string
	warnings []string
	released int
}

// Run imports every sheet.
func Run(ctx context.Context, db *sql.DB, opt Options) error {
	if opt.Out == nil {
		opt.Out = io.Discard
	}
	if opt.Reason == "" {
		opt.Reason = "sheet import " + time.Now().Format("2006-01-02 15:04")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	im := &Importer{tx: tx, dir: opt.Dir, out: opt.Out, ids: map[string]map[string]int64{}}

	// Only one import at a time, and every change carries the reason.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('civora-sheet-import'))`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SELECT set_config('app.reason', $1, true)`, opt.Reason); err != nil {
		return err
	}
	// Check the publish rules as soon as a row is published, so a refusal can be
	// caught per record instead of failing the whole commit.
	if _, err := tx.ExecContext(ctx, `SET CONSTRAINTS evidence_required IMMEDIATE`); err != nil {
		return err
	}

	for _, sp := range specs() {
		if err := im.loadSheet(ctx, sp); err != nil {
			return err
		}
		if len(im.errs) > 0 {
			break // later sheets depend on this one
		}
	}

	if len(im.errs) > 0 {
		im.reportErrors()
		return ErrInvalidSheets
	}
	im.reportSummary(opt.DryRun)
	if opt.DryRun {
		return nil
	}
	return tx.Commit()
}

func (im *Importer) fail(rc *rowCtx) {
	im.errs = append(im.errs, fmt.Sprintf("%s line %d: %v", rc.sh.name, rc.line, rc.err))
}

func (im *Importer) warn(format string, args ...any) {
	im.warnings = append(im.warnings, fmt.Sprintf(format, args...))
}

// column is one data column an upsert manages. cast is appended to its
// placeholder, e.g. "date" gives $3::date.
type column struct {
	name string
	cast string
}

// spec describes how one sheet maps onto one table.
type spec struct {
	file      string
	table     string
	columns   []column
	updatedAt bool                // table has an updated_at column
	cite      string              // citations column pointing at this table; "" for none
	gated     bool                // has published + evidence trigger
	build     func(*rowCtx) []any // values for columns, in order
	needs     []string            // header columns that must exist
}

func (sp *spec) upsertSQL() string {
	var cols, vals, sets, theirs, ours []string
	cols = append(cols, "slug")
	vals = append(vals, "$1")
	for i, c := range sp.columns {
		cols = append(cols, c.name)
		ph := fmt.Sprintf("$%d", i+2)
		if c.cast != "" {
			ph += "::" + c.cast
		}
		vals = append(vals, ph)
		sets = append(sets, fmt.Sprintf("%s = EXCLUDED.%s", c.name, c.name))
		theirs = append(theirs, "EXCLUDED."+c.name)
		ours = append(ours, sp.table+"."+c.name)
	}
	if sp.updatedAt {
		sets = append(sets, "updated_at = CURRENT_TIMESTAMP")
	}
	return fmt.Sprintf(
		`INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (slug) DO UPDATE SET %s
		 WHERE (%s) IS DISTINCT FROM (%s) RETURNING id, (xmax = 0)`,
		sp.table, strings.Join(cols, ", "), strings.Join(vals, ", "),
		strings.Join(sets, ", "), strings.Join(ours, ", "), strings.Join(theirs, ", "))
}

func (im *Importer) loadSheet(ctx context.Context, sp spec) error {
	sh, err := readSheet(im.dir, sp.file)
	if err != nil {
		return err
	}
	if !sh.header["key"] {
		return fmt.Errorf("%s: no key column", sp.file)
	}
	for _, c := range sp.needs {
		if !sh.header[c] {
			return fmt.Errorf("%s: missing column %q", sp.file, c)
		}
	}

	st := &stats{file: sp.file}
	im.stats = append(im.stats, st)
	if im.ids[sp.table] == nil {
		im.ids[sp.table] = map[string]int64{}
	}
	upsert := sp.upsertSQL()
	seen := map[string]bool{}

	for i, vals := range sh.rows {
		rc := &rowCtx{im: im, sh: sh, line: sh.lines[i], vals: vals}
		st.rows++

		key := vals["key"]
		if key == "" {
			rc.fail("key", "required")
		} else if seen[key] {
			rc.fail("key", "%q appears twice", key)
		}
		seen[key] = true
		args := append([]any{key}, sp.build(rc)...)
		if rc.err != nil {
			im.fail(rc)
			continue
		}

		if _, err := im.tx.ExecContext(ctx, "SAVEPOINT r"); err != nil {
			return err
		}
		id, err := im.saveRow(ctx, sp, st, rc, upsert, args)
		if err != nil {
			if _, e := im.tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT r"); e != nil {
				return e
			}
			rc.err = err
			im.fail(rc)
			continue
		}
		if _, err := im.tx.ExecContext(ctx, "RELEASE SAVEPOINT r"); err != nil {
			return err
		}
		im.ids[sp.table][key] = id

		if sp.gated {
			if err := im.publish(ctx, sp, rc, id, key); err != nil {
				return err
			}
		}
	}
	return nil
}

// saveRow upserts one row and syncs its citations.
func (im *Importer) saveRow(ctx context.Context, sp spec, st *stats, rc *rowCtx, upsert string, args []any) (int64, error) {
	var id int64
	var inserted bool
	err := im.tx.QueryRowContext(ctx, upsert, args...).Scan(&id, &inserted)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// Row exists and nothing differs.
		st.same++
		if err := im.tx.QueryRowContext(ctx,
			fmt.Sprintf(`SELECT id FROM %s WHERE slug = $1`, sp.table), args[0]).Scan(&id); err != nil {
			return 0, err
		}
	case err != nil:
		return 0, cleanDBError(err)
	case inserted:
		st.added++
	default:
		st.changed++
	}

	if sp.cite != "" && rc.sh.header["sources"] {
		if err := im.syncCitations(ctx, st, sp, rc, id); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// syncCitations adds a citation for every source named in the sheet. It never
// removes one: evidence only goes away through a deliberate edit.
func (im *Importer) syncCitations(ctx context.Context, st *stats, sp spec, rc *rowCtx, id int64) error {
	type want struct{ stance, key string }
	var wants []want
	supports := map[string]bool{}
	for _, k := range splitList(rc.get("sources")) {
		wants = append(wants, want{"supports", k})
		supports[k] = true
	}
	for _, k := range splitList(rc.get("contradicted_by")) {
		if supports[k] {
			return fmt.Errorf("source %q is listed as both supporting and contradicting", k)
		}
		wants = append(wants, want{"contradicts", k})
	}

	have := map[string]bool{}
	rows, err := im.tx.QueryContext(ctx,
		fmt.Sprintf(`SELECT source_id, stance FROM citations WHERE %s = $1`, sp.cite), id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sid int64
		var stance string
		if err := rows.Scan(&sid, &stance); err != nil {
			rows.Close()
			return err
		}
		have[fmt.Sprintf("%d/%s", sid, stance)] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	listed := map[string]bool{}
	for _, w := range wants {
		sid, ok := im.ids["sources"][w.key]
		if !ok {
			return fmt.Errorf("sources: no source with key %q", w.key)
		}
		k := fmt.Sprintf("%d/%s", sid, w.stance)
		listed[k] = true

		// A contradiction can be marked resolved: the sheet's resolution text
		// says why it no longer applies, and the record stops showing as disputed.
		var resolution any
		if w.stance == "contradicts" {
			resolution = rc.opt("resolution")
		}
		if have[k] {
			if w.stance == "contradicts" {
				res, err := im.tx.ExecContext(ctx, fmt.Sprintf(
					`UPDATE citations SET resolution = $1::text
					 WHERE source_id = $2 AND stance = 'contradicts' AND %s = $3
					   AND resolution IS DISTINCT FROM $1::text`, sp.cite), resolution, sid, id)
				if err != nil {
					return err
				}
				n, _ := res.RowsAffected()
				st.citationsResolved += int(n)
			}
			continue
		}
		if _, err := im.tx.ExecContext(ctx,
			fmt.Sprintf(`INSERT INTO citations (source_id, stance, resolution, %s) VALUES ($1, $2, $3::text, $4)`, sp.cite),
			sid, w.stance, resolution, id); err != nil {
			return err
		}
		st.citationsAdded++
	}
	for k := range have {
		if !listed[k] {
			st.citationsOld++
		}
	}
	return nil
}

// publish tries to make a record public. The database refuses unless the
// record has a supporting source that is not just a reference work.
func (im *Importer) publish(ctx context.Context, sp spec, rc *rowCtx, id int64, key string) error {
	if _, err := im.tx.ExecContext(ctx, "SAVEPOINT pub"); err != nil {
		return err
	}
	res, err := im.tx.ExecContext(ctx,
		fmt.Sprintf(`UPDATE %s SET published = true WHERE id = $1 AND NOT published`, sp.table), id)
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23514" { // check_violation: not enough evidence
			if _, e := im.tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT pub"); e != nil {
				return e
			}
			im.blocked = append(im.blocked, fmt.Sprintf("%s %s", sp.table, key))
			return nil
		}
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		im.released++
	}
	_, err = im.tx.ExecContext(ctx, "RELEASE SAVEPOINT pub")
	return err
}

// cleanDBError keeps what the person fixing the sheet needs: what was violated,
// and for key and overlap problems which values clashed. It leaves out the
// dump of the whole failing row that Postgres adds to check violations.
func cleanDBError(err error) error {
	var pe *pq.Error
	if !errors.As(err, &pe) {
		return err
	}
	msg := pe.Message
	if pe.Constraint != "" && !strings.Contains(msg, pe.Constraint) {
		msg += " (" + pe.Constraint + ")"
	}
	switch pe.Code {
	case "23514", "23502": // check / not null: the detail is a row dump
	default:
		if pe.Detail != "" {
			msg += ": " + pe.Detail
		}
	}
	return errors.New(msg)
}

func (im *Importer) reportErrors() {
	fmt.Fprintf(im.out, "%d problem(s); nothing was imported:\n", len(im.errs))
	for _, e := range im.errs {
		fmt.Fprintln(im.out, "  "+e)
	}
}

func (im *Importer) reportSummary(dry bool) {
	tw := tabwriter.NewWriter(im.out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "sheet\trows\tnew\tchanged\tsame\tcitations added")
	for _, s := range im.stats {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\n", s.file, s.rows, s.added, s.changed, s.same, s.citationsAdded)
	}
	tw.Flush()

	fmt.Fprintf(im.out, "\npublished this run: %d\n", im.released)
	if len(im.blocked) > 0 {
		fmt.Fprintf(im.out, "not published, no supporting source beyond reference works (%d):\n", len(im.blocked))
		for _, b := range im.blocked {
			fmt.Fprintln(im.out, "  "+b)
		}
	}
	old, resolved := 0, 0
	for _, s := range im.stats {
		old += s.citationsOld
		resolved += s.citationsResolved
	}
	if resolved > 0 {
		fmt.Fprintf(im.out, "contradictions marked resolved or re-worded: %d\n", resolved)
	}
	if old > 0 {
		fmt.Fprintf(im.out, "\n%d citation(s) are in the database but not in the sheets; they were kept\n", old)
	}
	if dry {
		fmt.Fprintln(im.out, "\ndry run: nothing was saved")
	}
}
