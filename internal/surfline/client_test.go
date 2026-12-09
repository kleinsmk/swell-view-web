package surfline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// Day 1 = 2026-12-07 local (UTC-8). 1796630400 = 2026-12-07 08:00 UTC = 00:00 local.
const (
	mid1    = 1796630400
	h6      = mid1 + 6*3600
	h7      = mid1 + 7*3600
	nextDay = mid1 + 24*3600 + 5*3600
)

var fixtures = map[string]string{
	"/kbyg/spots/forecasts/conditions": `{"data":{"conditions":[
		{"forecastDay":"2026-12-07","dayToWatch":true,"headline":"Fun NW","observation":"<strong>Waist</strong> high.<br>\n\n\n\nClean."},
		{"forecastDay":"2026-12-08","dayToWatch":false,"headline":"","observation":null}]}}`,
	"/kbyg/spots/forecasts/rating": `{"data":{"rating":[
		{"timestamp":` + itoa(h6) + `,"utcOffset":-8,"rating":{"key":"FAIR","value":2.4}}]}}`,
	"/kbyg/spots/forecasts/surf": `{"data":{"surf":[
		{"timestamp":` + itoa(h7) + `,"utcOffset":-8,"surf":{"min":3,"max":4,"humanRelation":"Waist"}},
		{"timestamp":` + itoa(h6) + `,"utcOffset":-8,"surf":{"min":2,"max":3}},
		{"timestamp":` + itoa(nextDay) + `,"utcOffset":-8,"surf":{"min":1,"max":2}}]}}`,
	"/kbyg/spots/forecasts/swells": `{"data":{"swells":[
		{"timestamp":` + itoa(h6) + `,"utcOffset":-8,"swells":[
			{"height":0.8,"period":9,"direction":200},
			{"height":0,"period":5,"direction":10},
			{"height":2.12,"period":14,"direction":290}]}]}}`,
	"/kbyg/spots/forecasts/wind": `{"data":{"wind":[
		{"timestamp":` + itoa(h6) + `,"utcOffset":-8,"speed":8.04,"gust":13,"direction":45}]}}`,
	"/kbyg/spots/forecasts/tides": `{"data":{"tides":[
		{"timestamp":` + itoa(h6) + `,"utcOffset":-8,"type":"NORMAL","height":3.1},
		{"timestamp":` + itoa(h7) + `,"utcOffset":-8,"type":"HIGH","height":6.1}]}}`,
	"/kbyg/spots/forecasts/weather": `{"data":{"weather":[
		{"timestamp":` + itoa(h6) + `,"utcOffset":-8,"temperature":61.2,"condition":"MOSTLY_CLEAR"}],
		"sunlightTimes":[{"midnight":` + itoa(mid1) + `,"midnightUTCOffset":-8,"dawn":1,"sunrise":2,"sunset":3,"dusk":4}]}}`,
	"/search/site": `[{"hits":{"hits":[
		{"_index":"spots","_id":"aaaaaaaaaaaaaaaaaaaaaaaa","_score":1.5,"_source":{"name":"Low","breadCrumbs":["US","CA"]}},
		{"_index":"news","_id":"x","_score":9,"_source":{"name":"News"}},
		{"_index":"spots","_id":"bbbbbbbbbbbbbbbbbbbbbbbb","_score":8,"_source":{"name":"High","breadCrumbs":["US"]}}]}}]`,
	"/taxonomy": `{"name":"Tamarack","in":[
		{"type":"geoname","name":"Earth"},{"type":"spot","name":"skip"},
		{"type":"geoname","name":"United States"},{"type":"geoname","name":"California"},
		{"type":"geoname","name":"San Diego County"}]}`,
}

func itoa(n int) string { return strconv.Itoa(n) }

func testClient(t *testing.T) (*Client, *[]*http.Request) {
	t.Helper()
	var reqs []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs = append(reqs, r)
		body, ok := fixtures[r.URL.Path]
		if !ok {
			http.Error(w, "nope", http.StatusNotFound)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c := New()
	c.BaseURL = srv.URL
	return c, &reqs
}

func TestForecastMergesAndGroups(t *testing.T) {
	c, reqs := testClient(t)
	f, err := c.Forecast(context.Background(), "spot1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Daily) != 2 || f.Daily[0].Date != "2026-12-07" || !f.Daily[0].DayToWatch {
		t.Fatalf("daily: %+v", f.Daily)
	}
	d := f.Daily[0]
	if d.Observation == nil || *d.Observation != "Waist high.\n\nClean." {
		t.Fatalf("observation: %q", deref(d.Observation))
	}
	if len(d.Hourly) != 2 || d.Hourly[0].LocalHour != 6 || d.Hourly[1].LocalHour != 7 {
		t.Fatalf("hourly: %+v", d.Hourly)
	}
	h := d.Hourly[0]
	if *h.SurfMaxFt != 3 || h.Rating.Key == nil || *h.Rating.Key != "FAIR" {
		t.Fatalf("hour merge: %+v", h)
	}
	if len(h.Swells) != 2 || *h.Swells[0].HeightFt != 2.12 || h.Swells[0].Cardinal != "WNW" {
		t.Fatalf("swells: %+v", h.Swells)
	}
	if *h.Wind.SpeedKts != 8 || h.Wind.Cardinal != "NE" || h.Weather == nil || *h.Weather.TemperatureF != 61.2 {
		t.Fatalf("wind/weather: %+v %+v", h.Wind, h.Weather)
	}
	if len(d.TideHourly) != 1 || len(d.TideExtrema) != 1 || d.TideExtrema[0].Type != "HIGH" {
		t.Fatalf("tides: %+v / %+v", d.TideHourly, d.TideExtrema)
	}
	if d.Sunlight == nil || *d.Sunlight.SunriseTs != 2 {
		t.Fatalf("sunlight: %+v", d.Sunlight)
	}
	if len(f.Daily[1].Hourly) != 1 || f.Daily[1].Hourly[0].LocalHour != 5 {
		t.Fatalf("day2: %+v", f.Daily[1].Hourly)
	}
	for _, r := range *reqs {
		if r.URL.Path == "/kbyg/spots/forecasts/surf" && r.URL.Query().Get("units[waveHeight]") != "FT" {
			t.Errorf("surf units missing: %s", r.URL.RawQuery)
		}
		if r.URL.Path == "/kbyg/spots/forecasts/tides" && r.URL.Query().Has("intervalHours") {
			t.Errorf("tides should not send intervalHours")
		}
		if r.Header.Get("x-auth-accesstoken") != "" {
			t.Errorf("token sent without being configured")
		}
	}
}

func TestSearchFiltersAndSorts(t *testing.T) {
	c, _ := testClient(t)
	res, err := c.Search(context.Background(), "x", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Name != "High" || res[1].Breadcrumbs[1] != "CA" {
		t.Fatalf("search: %+v", res)
	}
}

func TestLookupRegionFromTaxonomy(t *testing.T) {
	c, _ := testClient(t)
	m, err := c.Lookup(context.Background(), "5842041f4e65fad6a7708837")
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Tamarack" || m.Region != "United States › California › San Diego County" {
		t.Fatalf("lookup: %+v", m)
	}
}

func TestErrorStatus(t *testing.T) {
	c, _ := testClient(t)
	c.BaseURL += "/missing"
	if _, err := c.Forecast(context.Background(), "x", 1); err == nil {
		t.Fatal("expected error")
	}
}

func TestHelpers(t *testing.T) {
	if got := ExtractSpotID("https://www.surfline.com/surf-report/x/5842041f4e65fad6a7708835?a=1"); got != "5842041f4e65fad6a7708835" {
		t.Fatal(got)
	}
	if ExtractSpotID("Swamis") != "" {
		t.Fatal("expected empty")
	}
	for deg, want := range map[float64]string{350: "N", 22.5: "NNE", 290: "WNW", 180: "S"} {
		if got := DegToCardinal(deg); got != want {
			t.Errorf("%v: %s want %s", deg, got, want)
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}
