package service

import (
	"context"
	"testing"
	"time"

	"github.com/kleinsmk/swell-view-web/internal/surfline"
)

type fakeBackend struct {
	forecasts int
	searches  []string
	results   map[string][]surfline.SearchResult
}

func (f *fakeBackend) Forecast(_ context.Context, id string, days int) (*surfline.Forecast, error) {
	f.forecasts++
	return &surfline.Forecast{SpotID: id, DaysRequested: days}, nil
}

func (f *fakeBackend) Search(_ context.Context, q string, _ int) ([]surfline.SearchResult, error) {
	f.searches = append(f.searches, q)
	return f.results[q], nil
}

func (f *fakeBackend) Lookup(_ context.Context, id string) (*surfline.SpotMeta, error) {
	return &surfline.SpotMeta{ID: id, Name: "Tamarack", Region: "US › CA"}, nil
}

func TestForecastCachesUntilTTLOrForce(t *testing.T) {
	fb := &fakeBackend{}
	s := New(fb, 7, time.Hour)
	ctx := context.Background()
	f, _ := s.Forecast(ctx, "a", false)
	s.Forecast(ctx, "a", false)
	if fb.forecasts != 1 || f.DaysRequested != 7 {
		t.Fatalf("cache miss: %d", fb.forecasts)
	}
	s.Forecast(ctx, "a", true)
	s.Forecast(ctx, "b", false)
	if fb.forecasts != 3 {
		t.Fatalf("force/other spot: %d", fb.forecasts)
	}
	s.ttl = 0
	s.Forecast(ctx, "a", false)
	if fb.forecasts != 4 {
		t.Fatalf("expired: %d", fb.forecasts)
	}
}

func TestSearchResolvesIDsAndFallsBack(t *testing.T) {
	fb := &fakeBackend{results: map[string][]surfline.SearchResult{
		"Swami": {{ID: "s1", Name: "Swami's", Breadcrumbs: []string{"US", "CA"}}, {ID: "", Name: "no id"}},
	}}
	s := New(fb, 5, time.Hour)
	ctx := context.Background()

	got, err := s.Search(ctx, "https://www.surfline.com/surf-report/t/5842041f4e65fad6a7708837")
	if err != nil || len(got) != 1 || got[0].Name != "Tamarack" || got[0].Region != "US › CA" {
		t.Fatalf("id lookup: %+v %v", got, err)
	}
	got, _ = s.Search(ctx, "Swamis")
	if len(got) != 1 || got[0].ID != "s1" || got[0].Region != "US › CA" {
		t.Fatalf("fallback: %+v", got)
	}
	if len(fb.searches) != 2 || fb.searches[1] != "Swami" {
		t.Fatalf("searches: %v", fb.searches)
	}
	fb.searches = nil
	s.Search(ctx, "abs")
	if len(fb.searches) != 1 {
		t.Fatalf("short queries should not retry: %v", fb.searches)
	}
}
