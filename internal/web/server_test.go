package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kleinsmk/swell-view-web/internal/service"
	"github.com/kleinsmk/swell-view-web/internal/spots"
	"github.com/kleinsmk/swell-view-web/internal/surfline"
)

const customID = "aaaaaaaaaaaaaaaaaaaaaaaa"

type fakeBackend struct{ fail bool }

func (f fakeBackend) Forecast(_ context.Context, id string, _ int) (*surfline.Forecast, error) {
	if f.fail {
		return nil, errors.New("upstream down")
	}
	return &surfline.Forecast{SpotID: id}, nil
}

func (f fakeBackend) Search(context.Context, string, int) ([]surfline.SearchResult, error) {
	return []surfline.SearchResult{{ID: customID, Name: "Swami's", Breadcrumbs: []string{"CA"}}}, nil
}

func (f fakeBackend) Lookup(context.Context, string) (*surfline.SpotMeta, error) {
	return &surfline.SpotMeta{}, nil
}

func newTestServer(t *testing.T, fail bool) http.Handler {
	t.Helper()
	store := spots.Open(filepath.Join(t.TempDir(), "spots.json"))
	return NewServer(service.New(fakeBackend{fail: fail}, 5, time.Minute), store)
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSpotsCRUD(t *testing.T) {
	h := newTestServer(t, false)
	var list []spots.Spot
	rec := do(t, h, "GET", "/api/spots", "")
	json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list) != 3 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	body := `{"id":"` + customID + `","name":"Swami's","region":"CA"}`
	if rec := do(t, h, "POST", "/api/spots", body); rec.Code != 201 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "POST", "/api/spots", body); rec.Code != 409 {
		t.Fatalf("dup: %d", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/spots", `{"id":"nope"}`); rec.Code != 400 {
		t.Fatalf("bad id: %d", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/spots/"+spots.Defaults[0].ID, ""); rec.Code != 403 {
		t.Fatalf("delete default: %d", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/spots/bbbbbbbbbbbbbbbbbbbbbbbb", ""); rec.Code != 404 {
		t.Fatalf("delete unknown: %d", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/spots/"+customID, ""); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
}

func TestSearchAndForecast(t *testing.T) {
	h := newTestServer(t, false)
	rec := do(t, h, "GET", "/api/search?q=swami", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"region":"CA"`) {
		t.Fatalf("search: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/api/search?q=", ""); rec.Code != 400 {
		t.Fatalf("empty search: %d", rec.Code)
	}
	rec = do(t, h, "GET", "/api/forecast/"+customID+"?refresh=1", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), customID) {
		t.Fatalf("forecast: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/api/forecast/bad", ""); rec.Code != 400 {
		t.Fatalf("bad forecast id: %d", rec.Code)
	}
}

func TestForecastUpstreamError(t *testing.T) {
	rec := do(t, newTestServer(t, true), "GET", "/api/forecast/"+customID, "")
	if rec.Code != 502 || !strings.Contains(rec.Body.String(), "upstream down") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestServesIndex(t *testing.T) {
	rec := do(t, newTestServer(t, false), "GET", "/", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
