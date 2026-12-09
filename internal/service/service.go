// Package service adds caching and spot-search resolution on top of the Surfline client.
package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/kleinsmk/swell-view-web/internal/spots"
	"github.com/kleinsmk/swell-view-web/internal/surfline"
)

type Backend interface {
	Forecast(ctx context.Context, id string, days int) (*surfline.Forecast, error)
	Search(ctx context.Context, q string, limit int) ([]surfline.SearchResult, error)
	Lookup(ctx context.Context, id string) (*surfline.SpotMeta, error)
}

type entry struct {
	at   time.Time
	data *surfline.Forecast
}

type Service struct {
	backend Backend
	days    int
	ttl     time.Duration
	mu      sync.Mutex
	cache   map[string]entry
}

func New(b Backend, days int, ttl time.Duration) *Service {
	return &Service{backend: b, days: days, ttl: ttl, cache: map[string]entry{}}
}

func (s *Service) Forecast(ctx context.Context, id string, force bool) (*surfline.Forecast, error) {
	s.mu.Lock()
	hit, ok := s.cache[id]
	s.mu.Unlock()
	if ok && !force && time.Since(hit.at) < s.ttl {
		return hit.data, nil
	}
	data, err := s.backend.Forecast(ctx, id, s.days)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cache[id] = entry{time.Now(), data}
	s.mu.Unlock()
	return data, nil
}

// Search resolves a name, Surfline URL, or 24-hex spot id into candidate spots.
func (s *Service) Search(ctx context.Context, query string) ([]spots.Spot, error) {
	query = strings.TrimSpace(query)
	if id := surfline.ExtractSpotID(query); id != "" {
		meta, err := s.backend.Lookup(ctx, id)
		if err != nil {
			return nil, err
		}
		return []spots.Spot{{ID: id, Name: meta.Name, Region: meta.Region}}, nil
	}
	results, err := s.backend.Search(ctx, query, 10)
	if err != nil {
		return nil, err
	}
	// Surfline's index is literal: "Swamis" misses "Swami's" but "Swami" hits.
	if len(results) == 0 && len(query) > 3 && strings.HasSuffix(strings.ToLower(query), "s") {
		if results, err = s.backend.Search(ctx, query[:len(query)-1], 10); err != nil {
			return nil, err
		}
	}
	out := []spots.Spot{}
	for _, r := range results {
		if r.ID == "" {
			continue
		}
		name := r.Name
		if name == "" {
			name = r.ID
		}
		out = append(out, spots.Spot{ID: r.ID, Name: name, Region: strings.Join(r.Breadcrumbs, " › ")})
	}
	return out, nil
}
