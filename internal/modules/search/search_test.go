package search

import (
	"context"
	"ctizin/internal/domain"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTokens(t *testing.T) {
	tests := []struct {
		in     string
		want   []string
		wantOK bool
	}{
		{"Sanwo-Olu", []string{"sanwo", "olu"}, true},
		{"  Lagos   2019 ", []string{"lagos", "2019"}, true},
		{"SANWOOLU", []string{"sanwoolu"}, true},
		{"ab", []string{"ab"}, true},
		{"a", []string{"a"}, false},
		{"a b", []string{"a", "b"}, true}, // two characters in all is enough
		{"", nil, false},
		{"%_ -- ;", nil, false},
		{"'; drop table people;--", []string{"drop", "table", "people"}, true},
		{"one two three four five six seven", []string{"one", "two", "three", "four", "five"}, true},
		{"Ọlátúnjí", []string{"ọlátúnjí"}, true},
	}
	for _, tt := range tests {
		got, ok := Tokens(tt.in)
		if ok != tt.wantOK || !reflect.DeepEqual(got, tt.want) && !(len(got) == 0 && len(tt.want) == 0) {
			t.Errorf("Tokens(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestTokensCapsLength(t *testing.T) {
	got, ok := Tokens(strings.Repeat("a", 5000))
	if !ok || len(got) != 1 || len([]rune(got[0])) != maxRunes {
		t.Errorf("long input should be cut to %d runes, got %d tokens of %d", maxRunes, len(got), len([]rune(got[0])))
	}
}

type fakeRepo struct {
	res    *domain.SearchResults
	err    error
	tokens []string
	called bool
}

func (f *fakeRepo) Search(_ context.Context, tokens []string) (*domain.SearchResults, error) {
	f.called, f.tokens = true, tokens
	if f.err != nil {
		return nil, f.err
	}
	return f.res, nil
}

func get(repo Repository, q string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(repo).Register(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/search?q="+url.QueryEscape(q), nil))
	return w
}

func TestHandler(t *testing.T) {
	res := &domain.SearchResults{
		People:    []domain.PersonHit{{Slug: "babajide-sanwo-olu", FullName: "Babajide Sanwo-Olu"}},
		Offices:   []domain.OfficeHit{},
		Elections: []domain.ElectionHit{},
	}
	t.Run("returns results and echoes the query", func(t *testing.T) {
		repo := &fakeRepo{res: res}
		w := get(repo, "  Sanwo-Olu ")
		if w.Code != 200 {
			t.Fatalf("code = %d: %s", w.Code, w.Body)
		}
		var body struct {
			Data struct {
				Query  string
				People []struct{ Slug string }
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Data.Query != "Sanwo-Olu" || len(body.Data.People) != 1 {
			t.Errorf("unexpected body: %s", w.Body)
		}
		if !reflect.DeepEqual(repo.tokens, []string{"sanwo", "olu"}) {
			t.Errorf("repo got tokens %v", repo.tokens)
		}
	})
	for _, q := range []string{"", "x", "%", "  ", "-_-"} {
		t.Run("too short: "+q, func(t *testing.T) {
			repo := &fakeRepo{res: res}
			if w := get(repo, q); w.Code != 400 {
				t.Fatalf("code = %d, want 400", w.Code)
			}
			if repo.called {
				t.Error("the repository must not be asked about a query that is too short")
			}
		})
	}
	t.Run("database failure hides the cause", func(t *testing.T) {
		w := get(&fakeRepo{err: errors.New("pq: relation people does not exist")}, "sanwo")
		if w.Code != 500 || strings.Contains(w.Body.String(), "relation") {
			t.Fatalf("code = %d, body = %s", w.Code, w.Body)
		}
	})
}
