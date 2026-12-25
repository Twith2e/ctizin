package people

import (
	"civora/internal/domain"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeRepo struct {
	profile *domain.Profile
	err     error
}

func (f fakeRepo) Profile(_ context.Context, _ string) (*domain.Profile, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.profile == nil {
		return nil, ErrNotFound
	}
	return f.profile, nil
}

func serve(repo Repository, path string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(repo).Register(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestGetProfile(t *testing.T) {
	p := &domain.Profile{
		Person: domain.Person{Slug: "babatunde-fashola", FullName: "Babatunde Fashola"},
		Terms:  []domain.Term{{Slug: "t1"}},
	}
	tests := []struct {
		name string
		repo fakeRepo
		want int
	}{
		{"found", fakeRepo{profile: p}, 200},
		{"missing", fakeRepo{}, 404},
		{"database failure", fakeRepo{err: errors.New("boom")}, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if w := serve(tt.repo, "/people/babatunde-fashola"); w.Code != tt.want {
				t.Fatalf("code = %d, want %d: %s", w.Code, tt.want, w.Body)
			}
		})
	}
}

func TestProfileBody(t *testing.T) {
	p := &domain.Profile{
		Person:      domain.Person{ID: 42, Slug: "x", FullName: "X Y"},
		Terms:       []domain.Term{},
		Candidacies: []domain.PersonCandidacy{},
	}
	w := serve(fakeRepo{profile: p}, "/people/x")
	var body struct {
		Data struct {
			Person      map[string]any `json:"person"`
			Terms       []any          `json:"terms"`
			Candidacies []any          `json:"candidacies"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Person["full_name"] != "X Y" {
		t.Errorf("full_name = %v", body.Data.Person["full_name"])
	}
	// Empty lists must serialise as [] so the UI can map over them.
	if body.Data.Terms == nil || body.Data.Candidacies == nil {
		t.Error("empty terms or candidacies came back null, want []")
	}
	// Database ids are internal and must never reach the client.
	if strings.Contains(w.Body.String(), "42") {
		t.Errorf("response leaks the internal id: %s", w.Body)
	}
}

func TestErrorDoesNotLeakCause(t *testing.T) {
	w := serve(fakeRepo{err: errors.New("pq: password authentication failed")}, "/people/x")
	if strings.Contains(w.Body.String(), "password") {
		t.Errorf("500 body exposes the cause: %s", w.Body)
	}
}
