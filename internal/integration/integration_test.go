// Package integration runs the API against a real Postgres that has the
// migrations applied and the research sheets imported.
//
// It is skipped unless TEST_DB_CONN_STR is set, so a plain `go test ./...`
// never needs a database. CI sets it. To run it locally:
//
//	TEST_DB_CONN_STR="$DB_CONN_STR" go test ./internal/integration -v
//
// The tests only read, apart from the publish-gate tests, which write inside a
// transaction that is always rolled back. They are still meant for a throwaway
// database; they assert facts that come from the sheets, so they also act as a
// check on the sheets.
package integration

import (
	"civora/internal/domain"
	"civora/internal/modules/elections"
	"civora/internal/modules/offices"
	"civora/internal/modules/people"
	"civora/internal/modules/review"
	"civora/internal/modules/search"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

const office = "governor-lagos"

var (
	testDB *sql.DB
	api    *gin.Engine
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DB_CONN_STR")
	if dsn == "" {
		fmt.Println("integration tests skipped: set TEST_DB_CONN_STR to run them")
		os.Exit(0)
	}
	db, err := sql.Open("postgres", dsn)
	if err == nil {
		err = db.PingContext(context.Background())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot reach TEST_DB_CONN_STR:", err)
		os.Exit(1)
	}
	testDB = db

	gin.SetMode(gin.TestMode)
	api = gin.New()
	v1 := api.Group("/api/v1")
	offices.NewHandler(offices.NewPostgres(db)).Register(v1)
	elections.NewHandler(elections.NewPostgres(db)).Register(v1)
	people.NewHandler(people.NewPostgres(db)).Register(v1)
	search.NewHandler(search.NewPostgres(db)).Register(v1)
	review.NewHandler(review.NewPostgres(db)).Register(v1)

	code := m.Run()
	db.Close()
	os.Exit(code)
}

// ---- helpers ----

type envelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
	Error  *struct {
		Code string `json:"code"`
	} `json:"error"`
}

// get calls the API and decodes data into out (when out is not nil and the call succeeded).
func get(t *testing.T, path string, out any) int {
	t.Helper()
	w := httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil))
	var env envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("GET %s: not JSON: %v: %s", path, err, w.Body)
	}
	if w.Code == 200 && out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			t.Fatalf("GET %s: cannot decode data: %v", path, err)
		}
	}
	return w.Code
}

func column(t *testing.T, query string, args ...any) []string {
	t.Helper()
	rows, err := testDB.Query(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func set(ss []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range ss {
		m[s] = true
	}
	return m
}

// expectedStatus restates the evidence rules independently of the SQL view:
// an unresolved contradiction makes a record disputed; otherwise a supporting
// primary source makes it verified; otherwise two supporting publishers that
// are not reference works make it corroborated.
func expectedStatus(cites []domain.Citation) domain.Status {
	publishers := map[string]bool{}
	primary := false
	for _, c := range cites {
		if c.Stance == "contradicts" && c.Resolution == "" {
			return domain.StatusDisputed
		}
		if c.Stance != "supports" {
			continue
		}
		if c.Source.Kind == domain.SourcePrimary {
			primary = true
		}
		if c.Source.Kind != domain.SourceReference {
			publishers[strings.ToLower(c.Source.Publisher)] = true
		}
	}
	switch {
	case primary:
		return domain.StatusVerified
	case len(publishers) >= 2:
		return domain.StatusCorroborated
	}
	return domain.StatusUnverified
}

func hasSupportNotReference(cites []domain.Citation) bool {
	for _, c := range cites {
		if c.Stance == "supports" && c.Source.Kind != domain.SourceReference {
			return true
		}
	}
	return false
}

// ---- publishing rules ----

// Nothing unpublished may reach a visitor, whichever endpoint they use.
func TestUnpublishedNeverLeaks(t *testing.T) {
	unpubTerms := set(column(t, `SELECT slug FROM terms WHERE NOT published`))
	unpubCands := set(column(t, `SELECT slug FROM candidacies WHERE NOT published`))
	unpubElections := column(t, `SELECT slug FROM elections WHERE NOT published`)
	t.Logf("unpublished: %d terms, %d candidacies, %d elections", len(unpubTerms), len(unpubCands), len(unpubElections))

	var terms []domain.Term
	if code := get(t, "/offices/"+office+"/terms", &terms); code != 200 {
		t.Fatalf("terms: %d", code)
	}
	for _, tm := range terms {
		if unpubTerms[tm.Slug] {
			t.Errorf("office terms list contains unpublished term %s", tm.Slug)
		}
	}

	for _, slug := range column(t, `SELECT slug FROM people`) {
		var p domain.Profile
		if code := get(t, "/people/"+slug, &p); code != 200 {
			t.Errorf("person %s: %d", slug, code)
			continue
		}
		for _, tm := range p.Terms {
			if unpubTerms[tm.Slug] {
				t.Errorf("profile %s contains unpublished term %s", slug, tm.Slug)
			}
		}
		for _, c := range p.Candidacies {
			if unpubCands[c.Slug] {
				t.Errorf("profile %s contains unpublished candidacy %s", slug, c.Slug)
			}
		}
	}

	for _, slug := range unpubElections {
		if code := get(t, "/elections/"+slug, nil); code != 404 {
			t.Errorf("unpublished election %s answered %d, want 404", slug, code)
		}
	}
	var list []domain.Election
	get(t, "/elections", &list)
	hidden := set(unpubElections)
	for _, e := range list {
		if hidden[e.Slug] {
			t.Errorf("election list contains unpublished election %s", e.Slug)
		}
		var full domain.Election
		get(t, "/elections/"+e.Slug, &full)
		for _, c := range full.Candidacies {
			if unpubCands[c.Slug] {
				t.Errorf("election %s contains unpublished candidacy %s", e.Slug, c.Slug)
			}
		}
	}

	// A holder lookup must not return an unpublished term, on any day it covers.
	rows, err := testDB.Query(`SELECT slug, start_date FROM terms WHERE NOT published AND start_precision = 'day'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		var start time.Time
		if err := rows.Scan(&slug, &start); err != nil {
			t.Fatal(err)
		}
		var h domain.Term
		if get(t, "/offices/"+office+"/holder?on="+start.Format("2006-01-02"), &h) == 200 && h.Slug == slug {
			t.Errorf("holder lookup returned unpublished term %s", slug)
		}
	}
}

// The status shown must follow from the sources shown.
func TestStatusFollowsEvidence(t *testing.T) {
	check := func(what string, got domain.Status, cites []domain.Citation) {
		t.Helper()
		if want := expectedStatus(cites); got != want {
			t.Errorf("%s: status %q, but its %d citations give %q", what, got, len(cites), want)
		}
		if !hasSupportNotReference(cites) {
			t.Errorf("%s is published with no supporting source beyond reference works", what)
		}
	}

	var terms []domain.Term
	get(t, "/offices/"+office+"/terms", &terms)
	if len(terms) == 0 {
		t.Fatal("no published terms to check")
	}
	for _, tm := range terms {
		check("term "+tm.Slug, tm.Status, tm.Citations)
	}

	var list []domain.Election
	get(t, "/elections", &list)
	for _, e := range list {
		var full domain.Election
		get(t, "/elections/"+e.Slug, &full)
		check("election "+e.Slug, full.Status, full.Citations)
		for _, c := range full.Candidacies {
			check("candidacy "+c.Slug, c.Status, c.Citations)
		}
		for _, r := range full.Rulings {
			if got, want := r.Status, expectedStatus(r.Citations); got != want {
				t.Errorf("ruling %s: status %q, but its citations give %q", r.Slug, got, want)
			}
		}
	}
}

// ---- who held office ----

func TestHolderOn(t *testing.T) {
	tests := []struct {
		on, want string // want is a person slug; "" means no published holder
	}{
		{"2012-01-01", "babatunde-fashola"},
		{"2015-05-28", "babatunde-fashola"}, // last day of his term: the end date is exclusive
		{"2015-05-29", "akinwunmi-ambode"},  // first day of the next
		{"2019-05-28", "akinwunmi-ambode"},
		{"2019-05-29", "babajide-sanwo-olu"},
		{"1990-01-01", ""}, // before any governor
	}
	for _, tt := range tests {
		t.Run(tt.on, func(t *testing.T) {
			var h domain.Term
			code := get(t, "/offices/"+office+"/holder?on="+tt.on, &h)
			switch {
			case tt.want == "" && code != 404:
				t.Errorf("code = %d, want 404", code)
			case tt.want != "" && code != 200:
				t.Errorf("code = %d, want 200", code)
			case tt.want != "" && h.Person.Slug != tt.want:
				t.Errorf("holder = %s, want %s", h.Person.Slug, tt.want)
			}
		})
	}
}

// A term whose start is only known to the year or month must never be matched
// by a day lookup.
func TestHolderIgnoresImpreciseStarts(t *testing.T) {
	slugs := column(t, `SELECT slug FROM terms WHERE published AND start_precision <> 'day'`)
	if len(slugs) == 0 {
		t.Skip("no published term with an imprecise start in the data")
	}
	for _, slug := range slugs {
		var start string
		if err := testDB.QueryRow(`SELECT start_date::text FROM terms WHERE slug = $1`, slug).Scan(&start); err != nil {
			t.Fatal(err)
		}
		var h domain.Term
		if get(t, "/offices/"+office+"/holder?on="+start, &h) == 200 && h.Slug == slug {
			t.Errorf("term %s has an imprecise start but was matched by day %s", slug, start)
		}
	}
}

func TestUnknownRecordsAre404(t *testing.T) {
	for _, path := range []string{"/offices/nope", "/offices/nope/terms", "/offices/nope/holder?on=2012-01-01", "/elections/nope", "/people/nope"} {
		if code := get(t, path, nil); code != 404 {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
}

// ---- offices grouped by place ----

func TestOfficesCarryTheirPlace(t *testing.T) {
	var list []domain.Office
	if code := get(t, "/offices", &list); code != 200 {
		t.Fatalf("GET /offices: %d", code)
	}
	if len(list) == 0 || list[0].Type.Level != domain.LevelFederal {
		t.Fatalf("federal offices should come first: %+v", list)
	}
	places := map[string]string{}
	for _, o := range list {
		places[o.Slug] = o.Place.Name
	}
	for slug, want := range map[string]string{"governor-ogun": "Ogun State", "governor-lagos": "Lagos State", "president-nigeria": "Nigeria"} {
		if places[slug] != want {
			t.Errorf("office %s place = %q, want %q", slug, places[slug], want)
		}
	}
	// A Senate seat belongs to its state, not to the district itself.
	for _, o := range list {
		if o.Slug == "senator-lagos-east" && (o.Place.Slug != "lagos" || o.Place.Kind != "state") {
			t.Errorf("senator-lagos-east place = %+v, want Lagos State", o.Place)
		}
	}
	var se domain.Election
	if code := get(t, "/elections/lagos-east-sen-2019", &se); code != 200 || se.Office.Place.Name != "Lagos State" {
		t.Errorf("senate election place = %q (HTTP %d), want Lagos State", se.Office.Place.Name, code)
	}
	var e domain.Election
	if code := get(t, "/elections/ogun-gov-2019", &e); code != 200 || e.Office.Place.Name != "Ogun State" {
		t.Errorf("election place = %q (HTTP %d), want Ogun State", e.Office.Place.Name, code)
	}
}

// ---- search ----

func TestSearch(t *testing.T) {
	find := func(q string) domain.SearchResults {
		t.Helper()
		var r domain.SearchResults
		if code := get(t, "/search?q="+url.QueryEscape(q), &r); code != 200 {
			t.Fatalf("search %q: %d", q, code)
		}
		return r
	}
	hasPerson := func(r domain.SearchResults, slug string) *domain.PersonHit {
		for i := range r.People {
			if r.People[i].Slug == slug {
				return &r.People[i]
			}
		}
		return nil
	}

	for _, q := range []string{"sanwo", "sanwoolu", "Sanwo-Olu", "SANWO OLU", "nwo-ol"} {
		if hasPerson(find(q), "babajide-sanwo-olu") == nil {
			t.Errorf("search %q did not find Sanwo-Olu", q)
		}
	}
	if h := hasPerson(find("adegboye"), "ade-dosunmu"); h == nil || h.MatchedName == "" {
		t.Errorf("search by alias should find Ade Dosunmu and say which name matched, got %+v", h)
	}
	// Every Lagos race of 2019, the governorship and the three Senate districts, and nothing else.
	{
		r := find("lagos 2019")
		got := map[string]bool{}
		for _, e := range r.Elections {
			got[e.Slug] = true
			if e.Cycle != 2019 || !strings.HasPrefix(e.Slug, "lagos-") {
				t.Errorf("search \"lagos 2019\" returned %s (cycle %d)", e.Slug, e.Cycle)
			}
		}
		if !got["lagos-gov-2019"] {
			t.Errorf("search \"lagos 2019\" = %+v, want to include lagos-gov-2019", r.Elections)
		}
	}
	// Search returns at most Limit hits, so a bare "governor" lists only the first few
	// states alphabetically: look for the state by name.
	hasOffice := func(r domain.SearchResults, slug string) bool {
		for _, o := range r.Offices {
			if o.Slug == slug {
				return true
			}
		}
		return false
	}
	if r := find("governor lagos"); !hasOffice(r, office) {
		t.Errorf("search \"governor lagos\" offices = %+v, want to include %s", r.Offices, office)
	}
	if r := find("ogun 2019"); len(r.Elections) != 1 || r.Elections[0].Slug != "ogun-gov-2019" {
		t.Errorf("search \"ogun 2019\" = %+v, want only ogun-gov-2019", r.Elections)
	}
	// The exact name ranks above a name that merely contains the query.
	if r := find("fashola"); len(r.People) == 0 || r.People[0].Slug != "babatunde-fashola" {
		t.Errorf("search \"fashola\" = %+v", r.People)
	}
	if r := find("'; DROP TABLE people;--"); len(r.People)+len(r.Offices)+len(r.Elections) != 0 {
		t.Errorf("injection string matched something: %+v", r)
	}
	if code := get(t, "/search?q=x", nil); code != 400 {
		t.Errorf("one-letter query = %d, want 400", code)
	}

	// Anyone with nothing published must stay out of search.
	for _, slug := range column(t, `
		SELECT p.slug FROM people p
		WHERE NOT EXISTS (SELECT 1 FROM terms t WHERE t.person_id = p.id AND t.published)
		  AND NOT EXISTS (SELECT 1 FROM candidacies c JOIN elections e ON e.id = c.election_id AND e.published
		                  WHERE c.person_id = p.id AND c.published)`) {
		var name string
		if err := testDB.QueryRow(`SELECT full_name FROM people WHERE slug = $1`, slug).Scan(&name); err != nil {
			t.Fatal(err)
		}
		if hasPerson(find(name), slug) != nil {
			t.Errorf("%s has nothing published but appears in search", slug)
		}
	}
}

// ---- the publish gate, in the database itself ----

func pqCode(err error) string {
	var pe *pq.Error
	if errors.As(err, &pe) {
		return string(pe.Code)
	}
	return ""
}

// inTx runs fn in a transaction that is always rolled back.
func inTx(t *testing.T, fn func(tx *sql.Tx)) {
	t.Helper()
	tx, err := testDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	fn(tx)
}

func mustExec(t *testing.T, tx *sql.Tx, q string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestPublishNeedsASupportingSource(t *testing.T) {
	var id int64
	err := testDB.QueryRow(`
		SELECT t.id FROM terms t
		WHERE NOT t.published AND NOT EXISTS (
			SELECT 1 FROM citations c JOIN sources s ON s.id = c.source_id
			WHERE c.term_id = t.id AND c.stance = 'supports' AND s.kind <> 'reference')
		LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		t.Skip("no unpublished term without a real source in the data")
	}
	if err != nil {
		t.Fatal(err)
	}

	t.Run("refused with only reference sources", func(t *testing.T) {
		inTx(t, func(tx *sql.Tx) {
			mustExec(t, tx, `UPDATE terms SET published = true WHERE id = $1`, id)
			_, err := tx.Exec(`SET CONSTRAINTS ALL IMMEDIATE`)
			if pqCode(err) != "23514" {
				t.Fatalf("publishing without a supporting source: err = %v, want check_violation", err)
			}
		})
	})

	t.Run("allowed once a supporting source is added", func(t *testing.T) {
		inTx(t, func(tx *sql.Tx) {
			slug := fmt.Sprintf("itest-%d", time.Now().UnixNano())
			var sid int64
			if err := tx.QueryRow(`
				INSERT INTO sources (slug, title, publisher, kind, url, retrieved_on)
				VALUES ($1, 'Integration test', 'Test Press', 'news', 'https://example.test/x', CURRENT_DATE)
				RETURNING id`, slug).Scan(&sid); err != nil {
				t.Fatal(err)
			}
			mustExec(t, tx, `INSERT INTO citations (source_id, stance, term_id) VALUES ($1, 'supports', $2)`, sid, id)
			mustExec(t, tx, `UPDATE terms SET published = true WHERE id = $1`, id)
			if _, err := tx.Exec(`SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
				t.Fatalf("publishing with a supporting source failed: %v", err)
			}
		})
	})

	t.Run("a reference work does not count, even as a second source", func(t *testing.T) {
		inTx(t, func(tx *sql.Tx) {
			slug := fmt.Sprintf("itest-ref-%d", time.Now().UnixNano())
			var sid int64
			if err := tx.QueryRow(`
				INSERT INTO sources (slug, title, publisher, kind, url, retrieved_on)
				VALUES ($1, 'Integration test', 'Test Encyclopaedia', 'reference', 'https://example.test/y', CURRENT_DATE)
				RETURNING id`, slug).Scan(&sid); err != nil {
				t.Fatal(err)
			}
			mustExec(t, tx, `INSERT INTO citations (source_id, stance, term_id) VALUES ($1, 'supports', $2)`, sid, id)
			mustExec(t, tx, `UPDATE terms SET published = true WHERE id = $1`, id)
			if _, err := tx.Exec(`SET CONSTRAINTS ALL IMMEDIATE`); pqCode(err) != "23514" {
				t.Fatalf("err = %v, want check_violation", err)
			}
		})
	})
}

// Removing the last real source from a published record must be refused too.
func TestCannotRemoveTheLastSource(t *testing.T) {
	var id int64
	err := testDB.QueryRow(`SELECT id FROM terms WHERE published LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		t.Skip("no published term")
	}
	if err != nil {
		t.Fatal(err)
	}
	inTx(t, func(tx *sql.Tx) {
		mustExec(t, tx, `
			DELETE FROM citations c USING sources s
			WHERE s.id = c.source_id AND c.term_id = $1 AND c.stance = 'supports' AND s.kind <> 'reference'`, id)
		if _, err := tx.Exec(`SET CONSTRAINTS ALL IMMEDIATE`); pqCode(err) != "23514" {
			t.Fatalf("deleting every real source of a published term: err = %v, want check_violation", err)
		}
	})
}

// While Yar'Adua was incapacitated Jonathan was acting president. The lookup
// must keep the substantive holder and report the acting one beside them.
func TestHolderReportsActingHolder(t *testing.T) {
	const president = "/offices/president-nigeria/holder?on="
	tests := []struct {
		on, holder, acting string // acting "" means none
	}{
		{"2010-02-08", "umaru-yaradua", ""},                  // day before the resolutions
		{"2010-02-09", "umaru-yaradua", "goodluck-jonathan"}, // first acting day
		{"2010-05-05", "umaru-yaradua", "goodluck-jonathan"}, // last day of both
		{"2010-05-06", "goodluck-jonathan", ""},              // Jonathan is now substantive
	}
	for _, tt := range tests {
		t.Run(tt.on, func(t *testing.T) {
			var h domain.Term
			if code := get(t, president+tt.on, &h); code == 404 {
				t.Skip("presidential data not loaded")
			} else if code != 200 {
				t.Fatalf("code = %d", code)
			}
			if h.Person.Slug != tt.holder {
				t.Errorf("holder = %s, want %s", h.Person.Slug, tt.holder)
			}
			switch {
			case tt.acting == "" && h.Acting != nil:
				t.Errorf("acting = %s, want none", h.Acting.Person.Slug)
			case tt.acting != "" && (h.Acting == nil || h.Acting.Person.Slug != tt.acting):
				t.Errorf("acting = %v, want %s", h.Acting, tt.acting)
			case h.Acting != nil && len(h.Acting.Citations) == 0:
				t.Error("acting holder has no citations")
			}
		})
	}
}

// ---- photos ----

func TestPhotosCarryTheirLicence(t *testing.T) {
	var prof domain.Profile
	if code := get(t, "/people/bola-tinubu", &prof); code != 200 {
		t.Fatalf("GET /people/bola-tinubu: %d", code)
	}
	ph := prof.Person.Photo
	if ph == nil {
		t.Fatal("bola-tinubu should have a photo")
	}
	if !strings.HasPrefix(ph.URL, "https://") || ph.Credit == "" || ph.License == "" || !strings.HasPrefix(ph.SourceURL, "https://") {
		t.Errorf("a photo must come with its credit, licence and source page: %+v", ph)
	}

	// The same photo rides along wherever the person appears.
	var h domain.Term
	if code := get(t, "/offices/president-nigeria/holder?on=2024-01-01", &h); code != 200 || h.Person.Photo == nil {
		t.Errorf("holder should carry the photo (HTTP %d): %+v", code, h.Person.Photo)
	}
	var e domain.Election
	if code := get(t, "/elections/lagos-gov-2023", &e); code != 200 {
		t.Fatalf("GET election: %d", code)
	}
	withPhoto := 0
	for _, c := range e.Candidacies {
		if c.Person.Photo != nil {
			withPhoto++
		}
	}
	if withPhoto == 0 {
		t.Error("no candidate in lagos-gov-2023 carries a photo; the election payload should")
	}

	// A person with no free image has no photo object, not an empty one.
	var none domain.Profile
	if code := get(t, "/people/valentine-ozigbo", &none); code != 200 || none.Person.Photo != nil {
		t.Errorf("a person without a photo should have none (HTTP %d): %+v", code, none.Person.Photo)
	}
}

func TestPhotoRulesAreEnforcedByTheDatabase(t *testing.T) {
	const ins = `INSERT INTO people (slug, full_name, sort_name, photo_path, photo_credit, photo_license, photo_source_url, photo_retrieved_on)
		VALUES ('photo-test', 'Photo Test', 'Test, Photo', $1, $2, $3, $4, $5)`
	ok := []any{"https://upload.wikimedia.org/x.jpg", "A. Author / Wikimedia Commons", "cc-by-sa-4.0", "https://commons.wikimedia.org/wiki/File:x.jpg", "2026-12-24"}
	for name, mut := range map[string]func([]any){
		"missing licence":      func(a []any) { a[2] = nil },
		"missing source page":  func(a []any) { a[3] = nil },
		"non-free licence":     func(a []any) { a[2] = "all-rights-reserved" },
		"unversioned licence":  func(a []any) { a[2] = "cc-by" },
		"non-https image":      func(a []any) { a[0] = "http://example.com/x.jpg" },
		"non-https source URL": func(a []any) { a[3] = "ftp://example.com/x" },
	} {
		args := append([]any(nil), ok...)
		mut(args)
		inTx(t, func(tx *sql.Tx) {
			_, err := tx.Exec(ins, args...)
			if pqCode(err) != "23514" {
				t.Errorf("%s: want a check violation (23514), got %v", name, err)
			}
		})
	}
	inTx(t, func(tx *sql.Tx) {
		mustExec(t, tx, ins, ok...)
	})
}

// The review list is what a reader can help check, so it must agree with the
// labels shown elsewhere and must never list a record that is already settled.
func TestReviewListsWhatNeedsChecking(t *testing.T) {
	var rv domain.Review
	if code := get(t, "/review", &rv); code != 200 {
		t.Fatalf("GET /review = %d", code)
	}
	published := map[string]string{
		"term":         `SELECT count(*) FROM terms WHERE published`,
		"election":     `SELECT count(*) FROM elections WHERE published`,
		"candidacy":    `SELECT count(*) FROM candidacies WHERE published`,
		"court_ruling": `SELECT count(*) FROM court_rulings cr JOIN elections e ON e.id = cr.election_id WHERE e.published`,
	}
	if len(rv.Counts) != len(published) {
		t.Fatalf("counts cover %d kinds, want %d", len(rv.Counts), len(published))
	}
	unlisted := map[string]int{}
	for _, c := range rv.Counts {
		q, ok := published[c.Kind]
		if !ok {
			t.Fatalf("unexpected kind %q", c.Kind)
		}
		var n int
		if err := testDB.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if got := c.Verified + c.Corroborated + c.Unverified + c.Disputed; got != n {
			t.Errorf("%s: counts add up to %d, but %d are published", c.Kind, got, n)
		}
		unlisted[c.Kind] = c.Unverified + c.Disputed
	}
	listed := map[string]int{}
	for _, it := range rv.Items {
		listed[it.Kind]++
		if it.Status != domain.StatusUnverified && it.Status != domain.StatusDisputed {
			t.Errorf("%s %s is listed as %q", it.Kind, it.Slug, it.Status)
		}
		if it.Status == domain.StatusUnverified && it.Sources >= 2 {
			t.Errorf("%s %s is unverified but has %d publishers", it.Kind, it.Slug, it.Sources)
		}
		if it.Target.Slug == "" || (it.Target.Kind != "person" && it.Target.Kind != "election") {
			t.Errorf("%s %s has no page to open: %+v", it.Kind, it.Slug, it.Target)
		}
	}
	for kind, n := range listed {
		want := unlisted[kind]
		if want > rv.Limit {
			want = rv.Limit
		}
		if n != want {
			t.Errorf("%s: %d listed, want %d", kind, n, want)
		}
	}
	if listed["candidacy"] != 0 {
		t.Errorf("candidacies are counted, not listed; got %d", listed["candidacy"])
	}
}
