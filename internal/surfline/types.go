package surfline

// Forecast mirrors the subset of surf-mcp's fetch_full_forecast payload the UI uses.
type Forecast struct {
	SpotID        string `json:"spot_id"`
	DaysRequested int    `json:"days_requested"`
	FetchedAtUTC  string `json:"fetched_at_utc"`
	Daily         []Day  `json:"daily"`
}

type Day struct {
	Date        string    `json:"date"`
	DayToWatch  bool      `json:"day_to_watch"`
	Headline    *string   `json:"headline"`
	Observation *string   `json:"observation"`
	Hourly      []Hour    `json:"hourly"`
	TideHourly  []Tide    `json:"tide_hourly"`
	TideExtrema []Tide    `json:"tide_extrema"`
	Sunlight    *Sunlight `json:"sunlight"`
}

type Hour struct {
	Timestamp int64    `json:"timestamp"`
	LocalISO  string   `json:"local_iso"`
	LocalDay  string   `json:"local_day"`
	LocalHour int      `json:"local_hour"`
	UTCOffset int      `json:"utc_offset"`
	SurfMinFt *float64 `json:"surf_min_ft"`
	SurfMaxFt *float64 `json:"surf_max_ft"`
	SurfHuman *string  `json:"surf_human"`
	Swells    []Swell  `json:"swells"`
	Wind      Wind     `json:"wind"`
	Rating    Rating   `json:"rating"`
	Weather   *Weather `json:"weather"`
}

type Swell struct {
	HeightFt     *float64 `json:"height_ft"`
	PeriodS      *float64 `json:"period_s"`
	DirectionDeg *float64 `json:"direction_deg"`
	Cardinal     string   `json:"cardinal,omitempty"`
}

type Wind struct {
	SpeedKts     *float64 `json:"speed_kts"`
	GustKts      *float64 `json:"gust_kts"`
	DirectionDeg *float64 `json:"direction_deg"`
	Cardinal     string   `json:"cardinal,omitempty"`
}

type Rating struct {
	Key   *string  `json:"key"`
	Value *float64 `json:"value"`
}

type Weather struct {
	TemperatureF *float64 `json:"temperature_f"`
	Condition    *string  `json:"condition"`
}

type Tide struct {
	Timestamp int64    `json:"timestamp"`
	UTCOffset int      `json:"utc_offset"`
	Type      string   `json:"type"`
	HeightFt  *float64 `json:"height_ft"`
}

type Sunlight struct {
	UTCOffset int    `json:"utc_offset"`
	DawnTs    *int64 `json:"dawn_ts"`
	SunriseTs *int64 `json:"sunrise_ts"`
	SunsetTs  *int64 `json:"sunset_ts"`
	DuskTs    *int64 `json:"dusk_ts"`
}

type SearchResult struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Breadcrumbs []string `json:"breadcrumbs"`
	Score       float64  `json:"score"`
}

type SpotMeta struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Region string `json:"region"`
}
