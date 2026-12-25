package elections

import (
	"civora/internal/domain"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeRepo struct {
	election  *domain.Election
	list      []domain.Election
	err       error
	gotFilter Filter
}

func (f *fakeRepo) FindBySlug(_ context.Context, _ string) (*domain.Election, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.election == nil {
		return nil, ErrNotFound
	}
	return f.election, nil
}

func (f *fakeRepo) List(_ context.Context, fl Filter) ([]domain.Election, error) {
	f.gotFilter = fl
	return f.list, f.err
}

func serve(repo Repository, path string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(repo).Register(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestGetElection(t *testing.T) {
	tests := []struct {
		name string
		repo *fakeRepo
		want int
	}{
		{"found", &fakeRepo{election: &domain.Election{Slug: "lagos-gov-2007"}}, 200},
		{"missing", &fakeRepo{}, 404},
		{"database failure", &fakeRepo{err: errors.New("boom")}, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if w := serve(tt.repo, "/elections/lagos-gov-2007"); w.Code != tt.want {
				t.Fatalf("code = %d, want %d: %s", w.Code, tt.want, w.Body)
			}
		})
	}
}

func TestListFilters(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		want       int
		wantFilter Filter
	}{
		{"no filter", "", 200, Filter{}},
		{"office", "?office=governor-lagos", 200, Filter{OfficeSlug: "governor-lagos"}},
		{"cycle", "?cycle=2007", 200, Filter{Cycle: 2007}},
		{"both", "?office=governor-lagos&cycle=2019", 200, Filter{OfficeSlug: "governor-lagos", Cycle: 2019}},
		{"cycle not a number", "?cycle=abc", 400, Filter{}},
		{"cycle zero", "?cycle=0", 400, Filter{}},
		{"cycle negative", "?cycle=-5", 400, Filter{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{}
			w := serve(repo, "/elections"+tt.query)
			if w.Code != tt.want {
				t.Fatalf("code = %d, want %d: %s", w.Code, tt.want, w.Body)
			}
			if repo.gotFilter != tt.wantFilter {
				t.Errorf("filter = %+v, want %+v", repo.gotFilter, tt.wantFilter)
			}
		})
	}
}

func TestListResponse(t *testing.T) {
	repo := &fakeRepo{list: []domain.Election{{Slug: "a"}, {Slug: "b"}}}
	w := serve(repo, "/elections")
	var body struct {
		Status string           `json:"status"`
		Data   []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "success" || len(body.Data) != 2 {
		t.Errorf("got status %q with %d items, want success with 2", body.Status, len(body.Data))
	}
}

func TestListDatabaseFailure(t *testing.T) {
	if w := serve(&fakeRepo{err: errors.New("boom")}, "/elections"); w.Code != 500 {
		t.Fatalf("code = %d, want 500", w.Code)
	}
}
