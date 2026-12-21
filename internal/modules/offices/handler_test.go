package offices

import (
	"context"
	"ctizin/internal/domain"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeRepo struct {
	office    *domain.Office
	term      *domain.Term
	terms     []domain.Term
	list      []domain.Office
	err       error
	gotOffice string
	gotDate   string
}

func (f *fakeRepo) FindBySlug(_ context.Context, slug string) (*domain.Office, error) {
	f.gotOffice = slug
	if f.err != nil {
		return nil, f.err
	}
	if f.office == nil {
		return nil, ErrNotFound
	}
	return f.office, nil
}

func (f *fakeRepo) HolderOn(_ context.Context, officeSlug, date string) (*domain.Term, error) {
	f.gotOffice, f.gotDate = officeSlug, date
	if f.err != nil {
		return nil, f.err
	}
	if f.term == nil {
		return nil, ErrNotFound
	}
	return f.term, nil
}

func (f *fakeRepo) List(_ context.Context) ([]domain.Office, error) {
	return f.list, f.err
}

func (f *fakeRepo) Terms(_ context.Context, _ string) ([]domain.Term, error) {
	return f.terms, f.err
}

func serve(repo Repository, path string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(repo).Register(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Status string `json:"status"`
		Error  struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, w.Body)
	}
	if body.Status != "error" {
		t.Fatalf("status = %q, want error", body.Status)
	}
	return body.Error.Code
}

func TestGetOffice(t *testing.T) {
	tests := []struct {
		name     string
		repo     *fakeRepo
		wantCode int
		wantErr  string
	}{
		{"found", &fakeRepo{office: &domain.Office{Slug: "governor-lagos"}}, 200, ""},
		{"missing", &fakeRepo{}, 404, "not_found"},
		{"database failure", &fakeRepo{err: errors.New("boom")}, 500, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(tt.repo, "/offices/governor-lagos")
			if w.Code != tt.wantCode {
				t.Fatalf("code = %d, want %d: %s", w.Code, tt.wantCode, w.Body)
			}
			if tt.wantErr != "" && errorCode(t, w) != tt.wantErr {
				t.Errorf("error code = %q, want %q", errorCode(t, w), tt.wantErr)
			}
		})
	}
}

func TestHolder(t *testing.T) {
	term := &domain.Term{Slug: "t1", Person: domain.Person{FullName: "Test Person"}}
	tests := []struct {
		name     string
		query    string
		repo     *fakeRepo
		wantCode int
		wantErr  string
		wantDate string
	}{
		{"given date", "?on=2012-01-01", &fakeRepo{term: term}, 200, "", "2012-01-01"},
		{"no published holder", "?on=2005-01-01", &fakeRepo{}, 404, "not_found", "2005-01-01"},
		{"not a date", "?on=yesterday", &fakeRepo{term: term}, 400, "bad_request", ""},
		{"wrong format", "?on=01-01-2012", &fakeRepo{term: term}, 400, "bad_request", ""},
		{"impossible date", "?on=2012-02-30", &fakeRepo{term: term}, 400, "bad_request", ""},
		{"database failure", "?on=2012-01-01", &fakeRepo{err: errors.New("boom")}, 500, "internal", "2012-01-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(tt.repo, "/offices/governor-lagos/holder"+tt.query)
			if w.Code != tt.wantCode {
				t.Fatalf("code = %d, want %d: %s", w.Code, tt.wantCode, w.Body)
			}
			if tt.wantErr != "" && errorCode(t, w) != tt.wantErr {
				t.Errorf("error code = %q, want %q", errorCode(t, w), tt.wantErr)
			}
			if tt.repo.gotDate != tt.wantDate {
				t.Errorf("repo got date %q, want %q", tt.repo.gotDate, tt.wantDate)
			}
		})
	}
}

// With no ?on= the handler asks about today, as an ISO date.
func TestHolderDefaultsToToday(t *testing.T) {
	repo := &fakeRepo{term: &domain.Term{}}
	if w := serve(repo, "/offices/governor-lagos/holder"); w.Code != 200 {
		t.Fatalf("code = %d: %s", w.Code, w.Body)
	}
	if len(repo.gotDate) != len("2006-01-02") || repo.gotDate[4] != '-' {
		t.Errorf("default date = %q, want YYYY-MM-DD", repo.gotDate)
	}
}

func TestTerms(t *testing.T) {
	t.Run("unknown office is 404, not an empty list", func(t *testing.T) {
		w := serve(&fakeRepo{}, "/offices/nope/terms")
		if w.Code != 404 {
			t.Fatalf("code = %d, want 404", w.Code)
		}
	})
	t.Run("known office with no published terms is an empty success", func(t *testing.T) {
		w := serve(&fakeRepo{office: &domain.Office{Slug: "x"}}, "/offices/x/terms")
		if w.Code != 200 {
			t.Fatalf("code = %d, want 200: %s", w.Code, w.Body)
		}
	})
	t.Run("returns terms", func(t *testing.T) {
		repo := &fakeRepo{office: &domain.Office{Slug: "x"}, terms: []domain.Term{{Slug: "a"}, {Slug: "b"}}}
		w := serve(repo, "/offices/x/terms")
		var body struct {
			Data []struct{ Slug string } `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Data) != 2 {
			t.Fatalf("want 2 terms, got %v (%v): %s", len(body.Data), err, w.Body)
		}
	})
	t.Run("database failure", func(t *testing.T) {
		w := serve(&fakeRepo{err: errors.New("boom")}, "/offices/x/terms")
		if w.Code != 500 {
			t.Fatalf("code = %d, want 500", w.Code)
		}
	})
}

func TestList(t *testing.T) {
	repo := &fakeRepo{list: []domain.Office{{Slug: "a", Place: domain.Place{Name: "Ogun"}}}}
	w := serve(repo, "/offices")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"place":{"slug":"","name":"Ogun"`) {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if w := serve(&fakeRepo{err: errors.New("db down")}, "/offices"); w.Code != 500 {
		t.Fatalf("db error: got %d, want 500", w.Code)
	}
}
