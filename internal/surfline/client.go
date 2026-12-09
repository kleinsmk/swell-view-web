package surfline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const DefaultBaseURL = "https://services.surfline.com"

var browserHeaders = map[string]string{
	"Accept":             "*/*",
	"Accept-Language":    "en-US,en;q=0.9",
	"Origin":             "https://www.surfline.com",
	"Referer":            "https://www.surfline.com/",
	"User-Agent":         "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/152.0.0.0 Safari/537.36",
	"sec-ch-ua":          `"Chromium";v="152", "Not?A_Brand";v="24", "Google Chrome";v="152"`,
	"sec-ch-ua-mobile":   "?0",
	"sec-ch-ua-platform": `"macOS"`,
	"sec-fetch-dest":     "empty",
	"sec-fetch-mode":     "cors",
	"sec-fetch-site":     "same-site",
}

// Client talks to Surfline's public KBYG, search, and taxonomy endpoints.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	// Token is sent as x-auth-accesstoken only when set; a stale token causes 401s.
	Token string
}

func New() *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 25 * time.Second}}
}

func (c *Client) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	u := c.BaseURL + path + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	for k, v := range browserHeaders {
		req.Header.Set(k, v)
	}
	if c.Token != "" {
		req.Header.Set("x-auth-accesstoken", c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return fmt.Errorf("surfline %s: HTTP %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("surfline %s: %w", path, err)
	}
	return nil
}

type endpoint struct {
	name         string
	units        map[string]string
	withInterval bool
	out          *rawPayload
}

// Forecast fetches all forecast endpoints concurrently and merges them by local hour.
func (c *Client) Forecast(ctx context.Context, spotID string, days int) (*Forecast, error) {
	if days < 1 {
		return nil, fmt.Errorf("days must be >= 1")
	}
	var cond, rating, surf, swells, wind, tides, weather rawPayload
	eps := []endpoint{
		{"conditions", nil, false, &cond},
		{"rating", nil, true, &rating},
		{"surf", map[string]string{"waveHeight": "FT"}, true, &surf},
		{"swells", map[string]string{"swellHeight": "FT"}, true, &swells},
		{"wind", map[string]string{"windSpeed": "KTS"}, true, &wind},
		{"tides", map[string]string{"tideHeight": "FT"}, false, &tides},
		{"weather", map[string]string{"temperature": "F"}, true, &weather},
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	errs := make([]error, len(eps))
	for i, ep := range eps {
		wg.Add(1)
		go func(i int, ep endpoint) {
			defer wg.Done()
			q := url.Values{"spotId": {spotID}, "days": {fmt.Sprint(days)}, "cacheEnabled": {"true"}}
			if ep.withInterval {
				q.Set("intervalHours", "1")
			}
			for k, v := range ep.units {
				q.Set("units["+k+"]", v)
			}
			if err := c.getJSON(ctx, "/kbyg/spots/forecasts/"+ep.name, q, ep.out); err != nil {
				errs[i] = err
				cancel()
			}
		}(i, ep)
	}
	wg.Wait()
	// Report the root cause rather than a sibling request's cancellation.
	var first error
	for _, err := range errs {
		if err == nil {
			continue
		}
		if !errors.Is(err, context.Canceled) {
			return nil, err
		}
		if first == nil {
			first = err
		}
	}
	if first != nil {
		return nil, first
	}
	return assemble(spotID, days, &cond, &rating, &surf, &swells, &wind, &tides, &weather), nil
}

// Search queries Surfline's site index, keeping only spot hits ordered by score.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	q := url.Values{"q": {query}, "querySize": {fmt.Sprint(limit)}, "suggestionSize": {fmt.Sprint(limit)}}
	var payload []struct {
		Hits struct {
			Hits []struct {
				Index  string  `json:"_index"`
				ID     string  `json:"_id"`
				Score  float64 `json:"_score"`
				Source struct {
					Name        string   `json:"name"`
					BreadCrumbs []string `json:"breadCrumbs"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := c.getJSON(ctx, "/search/site", q, &payload); err != nil {
		return nil, err
	}
	var out []SearchResult
	for _, chunk := range payload {
		for _, h := range chunk.Hits.Hits {
			if h.Index != "spots" || h.ID == "" {
				continue
			}
			out = append(out, SearchResult{ID: h.ID, Name: h.Source.Name, Breadcrumbs: h.Source.BreadCrumbs, Score: h.Score})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Lookup fetches a spot's name and derives its region from the taxonomy `in` chain.
func (c *Client) Lookup(ctx context.Context, spotID string) (*SpotMeta, error) {
	q := url.Values{"type": {"spot"}, "id": {spotID}, "maxDepth": {"0"}}
	var payload struct {
		Name string `json:"name"`
		In   []struct {
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"in"`
	}
	if err := c.getJSON(ctx, "/taxonomy", q, &payload); err != nil {
		return nil, err
	}
	var names []string
	for _, i := range payload.In {
		if i.Type == "geoname" && i.Name != "" {
			names = append(names, i.Name)
		}
	}
	if len(names) > 3 {
		names = names[len(names)-3:]
	}
	name := payload.Name
	if name == "" {
		name = spotID
	}
	return &SpotMeta{ID: spotID, Name: name, Region: strings.Join(names, " › ")}, nil
}

var spotIDRe = regexp.MustCompile(`[0-9a-f]{24}`)

// ExtractSpotID pulls a 24-hex Surfline spot id from a URL, id, or arbitrary text.
func ExtractSpotID(s string) string {
	return spotIDRe.FindString(strings.TrimSpace(s))
}

var cardinals = []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE",
	"S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}

func DegToCardinal(deg float64) string {
	d := mod(deg, 360)
	return cardinals[int(d/22.5+0.5)%16]
}
