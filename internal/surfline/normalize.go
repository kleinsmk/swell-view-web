package surfline

import (
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

// rawPayload holds a KBYG response's `data` object; each key is decoded lazily so a
// malformed row is skipped instead of failing the whole forecast.
type rawPayload struct {
	Data map[string]json.RawMessage `json:"data"`
}

func (p *rawPayload) rows(key string) []json.RawMessage {
	var items []json.RawMessage
	if p == nil || p.Data == nil {
		return nil
	}
	_ = json.Unmarshal(p.Data[key], &items)
	return items
}

type rawPoint struct {
	Timestamp *int64   `json:"timestamp"`
	UTCOffset *float64 `json:"utcOffset"`
}

func (r rawPoint) offset() int {
	if r.UTCOffset == nil {
		return 0
	}
	return int(*r.UTCOffset)
}

func eachRow[T any](p *rawPayload, key string, fn func(T)) {
	for _, raw := range p.rows(key) {
		var v T
		if json.Unmarshal(raw, &v) == nil {
			fn(v)
		}
	}
}

func round(v *float64, places int) *float64 {
	if v == nil {
		return nil
	}
	p := math.Pow(10, float64(places))
	r := math.Round(*v*p) / p
	return &r
}

func mod(a, b float64) float64 {
	m := math.Mod(a, b)
	if m < 0 {
		m += b
	}
	return m
}

func localTime(ts int64, offsetHours int) time.Time {
	return time.Unix(ts, 0).In(time.FixedZone("", offsetHours*3600))
}

var (
	htmlTagRe = regexp.MustCompile(`<[^>]+>`)
	manyNLRe  = regexp.MustCompile(`\n{3,}`)
)

func stripHTML(s *string) *string {
	if s == nil {
		return nil
	}
	out := strings.TrimSpace(manyNLRe.ReplaceAllString(htmlTagRe.ReplaceAllString(*s, ""), "\n\n"))
	if out == "" {
		return nil
	}
	return &out
}

func assemble(spotID string, days int, cond, rating, surf, swells, wind, tides, weather *rawPayload) *Forecast {
	type surfRow struct {
		rawPoint
		Surf struct {
			Min   *float64 `json:"min"`
			Max   *float64 `json:"max"`
			Human *string  `json:"humanRelation"`
		} `json:"surf"`
	}
	surfByTs := map[int64]surfRow{}
	eachRow(surf, "surf", func(r surfRow) {
		if r.Timestamp != nil {
			surfByTs[*r.Timestamp] = r
		}
	})

	type swellRow struct {
		rawPoint
		Swells []struct {
			Height    *float64 `json:"height"`
			Period    *float64 `json:"period"`
			Direction *float64 `json:"direction"`
		} `json:"swells"`
	}
	swellsByTs := map[int64][]Swell{}
	eachRow(swells, "swells", func(r swellRow) {
		if r.Timestamp == nil {
			return
		}
		out := []Swell{}
		for i, s := range r.Swells {
			if i >= 6 {
				break
			}
			h := round(s.Height, 2)
			if h == nil || *h == 0 {
				continue
			}
			sw := Swell{HeightFt: h, PeriodS: round(s.Period, 2), DirectionDeg: round(s.Direction, 1)}
			if s.Direction != nil {
				sw.Cardinal = DegToCardinal(*s.Direction)
			}
			out = append(out, sw)
		}
		sort.SliceStable(out, func(i, j int) bool { return *out[i].HeightFt > *out[j].HeightFt })
		swellsByTs[*r.Timestamp] = out
	})

	type windRow struct {
		rawPoint
		Speed     *float64 `json:"speed"`
		Gust      *float64 `json:"gust"`
		Direction *float64 `json:"direction"`
	}
	windByTs := map[int64]windRow{}
	eachRow(wind, "wind", func(r windRow) {
		if r.Timestamp != nil {
			windByTs[*r.Timestamp] = r
		}
	})

	type ratingRow struct {
		rawPoint
		Rating struct {
			Key   *string  `json:"key"`
			Value *float64 `json:"value"`
		} `json:"rating"`
	}
	ratingByTs := map[int64]Rating{}
	eachRow(rating, "rating", func(r ratingRow) {
		if r.Timestamp != nil {
			ratingByTs[*r.Timestamp] = Rating{Key: r.Rating.Key, Value: round(r.Rating.Value, 1)}
		}
	})

	type weatherRow struct {
		rawPoint
		Temperature *float64 `json:"temperature"`
		Condition   *string  `json:"condition"`
	}
	weatherByTs := map[int64]*Weather{}
	eachRow(weather, "weather", func(r weatherRow) {
		if r.Timestamp != nil {
			weatherByTs[*r.Timestamp] = &Weather{TemperatureF: round(r.Temperature, 1), Condition: r.Condition}
		}
	})

	type sunRow struct {
		Midnight       *int64   `json:"midnight"`
		MidnightOffset *float64 `json:"midnightUTCOffset"`
		Dawn           *int64   `json:"dawn"`
		Sunrise        *int64   `json:"sunrise"`
		Sunset         *int64   `json:"sunset"`
		Dusk           *int64   `json:"dusk"`
	}
	sunByDay := map[string]*Sunlight{}
	eachRow(weather, "sunlightTimes", func(r sunRow) {
		if r.Midnight == nil || r.MidnightOffset == nil {
			return
		}
		off := int(*r.MidnightOffset)
		sunByDay[localTime(*r.Midnight, off).Format("2006-01-02")] = &Sunlight{
			UTCOffset: off, DawnTs: r.Dawn, SunriseTs: r.Sunrise, SunsetTs: r.Sunset, DuskTs: r.Dusk,
		}
	})

	type tideRow struct {
		rawPoint
		Type   string   `json:"type"`
		Height *float64 `json:"height"`
	}
	tideNormal := map[string][]Tide{}
	tideExtrema := map[string][]Tide{}
	eachRow(tides, "tides", func(r tideRow) {
		if r.Timestamp == nil || r.UTCOffset == nil {
			return
		}
		t := Tide{Timestamp: *r.Timestamp, UTCOffset: r.offset(), Type: r.Type, HeightFt: round(r.Height, 2)}
		day := localTime(t.Timestamp, t.UTCOffset).Format("2006-01-02")
		switch r.Type {
		case "NORMAL":
			tideNormal[day] = append(tideNormal[day], t)
		case "HIGH", "LOW":
			tideExtrema[day] = append(tideExtrema[day], t)
		}
	})

	timestamps := make([]int64, 0, len(surfByTs))
	for ts := range surfByTs {
		timestamps = append(timestamps, ts)
	}
	sort.Slice(timestamps, func(i, j int) bool { return timestamps[i] < timestamps[j] })
	hourlyByDay := map[string][]Hour{}
	for _, ts := range timestamps {
		s := surfByTs[ts]
		wi := windByTs[ts]
		off := s.offset()
		if off == 0 {
			off = wi.offset()
		}
		lt := localTime(ts, off)
		h := Hour{
			Timestamp: ts,
			LocalISO:  lt.Format(time.RFC3339),
			LocalDay:  lt.Format("2006-01-02"),
			LocalHour: lt.Hour(),
			UTCOffset: off,
			SurfMinFt: round(s.Surf.Min, 2),
			SurfMaxFt: round(s.Surf.Max, 2),
			SurfHuman: s.Surf.Human,
			Swells:    swellsByTs[ts],
			Wind:      Wind{SpeedKts: round(wi.Speed, 1), GustKts: round(wi.Gust, 1), DirectionDeg: round(wi.Direction, 1)},
			Rating:    ratingByTs[ts],
			Weather:   weatherByTs[ts],
		}
		if h.Swells == nil {
			h.Swells = []Swell{}
		}
		if wi.Direction != nil {
			h.Wind.Cardinal = DegToCardinal(*wi.Direction)
		}
		hourlyByDay[h.LocalDay] = append(hourlyByDay[h.LocalDay], h)
	}

	type condRow struct {
		ForecastDay *string `json:"forecastDay"`
		DayToWatch  *bool   `json:"dayToWatch"`
		Headline    *string `json:"headline"`
		Observation *string `json:"observation"`
	}
	daily := []Day{}
	eachRow(cond, "conditions", func(r condRow) {
		if r.ForecastDay == nil {
			return
		}
		day := *r.ForecastDay
		extrema := tideExtrema[day]
		sort.Slice(extrema, func(i, j int) bool { return extrema[i].Timestamp < extrema[j].Timestamp })
		daily = append(daily, Day{
			Date:        day,
			DayToWatch:  r.DayToWatch != nil && *r.DayToWatch,
			Headline:    r.Headline,
			Observation: stripHTML(r.Observation),
			Hourly:      orEmpty(hourlyByDay[day]),
			TideHourly:  orEmpty(tideNormal[day]),
			TideExtrema: orEmpty(extrema),
			Sunlight:    sunByDay[day],
		})
	})

	return &Forecast{
		SpotID:        spotID,
		DaysRequested: days,
		FetchedAtUTC:  time.Now().UTC().Format(time.RFC3339),
		Daily:         daily,
	}
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
