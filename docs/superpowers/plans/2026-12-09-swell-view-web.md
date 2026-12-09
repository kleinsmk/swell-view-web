# swell-view-web Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Single Go binary serving a two-theme (RAD! default, Clean) web UI for Surfline forecasts, porting surf-tui.

**Architecture:** Stdlib `net/http` JSON API over a Go port of surf-mcp's Surfline client, with a TTL-caching service and JSON-file spot store; vanilla JS/CSS frontend embedded via `go:embed`.

**Tech Stack:** Go 1.22+ stdlib only (uses `http.ServeMux` method patterns), vanilla JS, CSS, SVG, Make, Docker (distroless/static).

**Spec:** `docs/superpowers/specs/2026-12-09-swell-view-web-design.md`

**Port sources (read-only reference):** `~/Documents/surf-tui/src/surf_tui/*.py` and
`~/Documents/surf-tui/.venv/lib/python3.11/site-packages/surf_mcp/surfline_client.py`.

## Global Constraints

- Module path `github.com/kleinsmk/swell-view-web`; binary `swell-view-web`.
- No third-party Go dependencies; `CGO_ENABLED=0`.
- Default theme `rad`; theme persisted in `localStorage["swell-theme"]`.
- Default spots: `5842041f4e65fad6a7708835` Oceanside Pier North, `6a91a7b5fa7606043429d89d` Oceanside Pier South, `5842041f4e65fad6a7708837` Tamarack — all region "San Diego, CA".
- Forecast cache TTL 15 minutes; `--days` 1–16 (default 5); hourly table starts at 5am.
- Targets: linux/amd64, linux/arm64, darwin/arm64 → `dist/swell-view-web-<os>-<arch>`.

---

### Task 1: Surfline client (`internal/surfline`)

**Files:** Create `go.mod`, `internal/surfline/{client.go,normalize.go,types.go}`, test `internal/surfline/client_test.go`.

**Interfaces — Produces:**
```go
type Client struct { BaseURL string; HTTP *http.Client; Token string }
func New() *Client // BaseURL "https://services.surfline.com"
func (c *Client) Forecast(ctx context.Context, spotID string, days int) (*Forecast, error)
func (c *Client) Search(ctx context.Context, q string, limit int) ([]SearchResult, error)
func (c *Client) Lookup(ctx context.Context, spotID string) (*SpotMeta, error)
func ExtractSpotID(s string) string        // first 24-hex match or ""
func DegToCardinal(deg float64) string
type SearchResult struct { ID, Name string; Breadcrumbs []string; Score float64 }
type SpotMeta struct { ID, Name, Region string } // Region derived from taxonomy `in` geonames (last 3, " › ")
```
`Forecast` JSON tags mirror surf-mcp keys used by the UI: `spot_id, fetched_at_utc, daily[]{date, day_to_watch, headline, observation, hourly[], tide_hourly[], tide_extrema[], sunlight}`; hourly `{timestamp, local_day, local_hour, surf_min_ft, surf_max_ft, swells[]{height_ft, period_s, direction_deg, cardinal}, wind{speed_kts,gust_kts,direction_deg,cardinal}, rating{key,value}, weather{temperature_f,condition}}`; tides `{timestamp, utc_offset, type, height_ft}`; sunlight `{dawn_ts, sunrise_ts, sunset_ts, dusk_ts, utc_offset}`. Nullable numbers are `*float64`.

- [ ] Step 1: Write tests using `httptest.Server` returning fixture JSON per path (`/kbyg/spots/forecasts/{conditions,rating,surf,swells,wind,tides,weather}`, `/search/site`, `/taxonomy`). Assert: hours merged by timestamp and grouped by local day using `utcOffset`; swells with height 0 dropped and sorted desc; HTML stripped from observation; tide NORMAL vs HIGH/LOW split per day; sunlight keyed by `midnight`; search keeps only `_index=="spots"` sorted by score; `ExtractSpotID("https://surfline.com/x/5842041f4e65fad6a7708835")`; `DegToCardinal(350)=="N"`, `(22.5)=="NNE"`; non-2xx → error.
- [ ] Step 2: `go test ./internal/surfline/` → FAIL (undefined).
- [ ] Step 3: Implement, porting `surfline_client.py` (`_endpoint` params incl. `units[...]`, browser headers, `x-auth-accesstoken` only when token set; endpoints fetched concurrently).
- [ ] Step 4: Tests PASS. Step 5: commit `feat: surfline client`.

### Task 2: Spot store (`internal/spots`)

**Files:** Create `internal/spots/store.go`, test `store_test.go`.

**Produces:** `type Spot struct{ID,Name,Region string; Default bool}`; `var Defaults []Spot`; `func DefaultPath() string` (`$XDG_CONFIG_HOME|~/.config` + `/swell-view/spots.json`); `func Open(path string) *Store`; `(*Store).All() []Spot`; `Add(Spot) (bool, error)` (false if id present); `Remove(id) error` returning `ErrDefault` / `ErrNotFound`. Mutex-guarded; persists only custom spots.

- [ ] Steps: tests (persist round-trip in `t.TempDir()`, defaults ignored in file, duplicate add false, remove default → ErrDefault) → fail → implement (port `spots.py`) → pass → commit.

### Task 3: Forecast service (`internal/service`)

**Files:** Create `internal/service/service.go`, test `service_test.go`.

**Consumes:** Task 1 types. **Produces:**
```go
type Backend interface {
  Forecast(ctx context.Context, id string, days int) (*surfline.Forecast, error)
  Search(ctx context.Context, q string, limit int) ([]surfline.SearchResult, error)
  Lookup(ctx context.Context, id string) (*surfline.SpotMeta, error)
}
func New(b Backend, days int, ttl time.Duration) *Service
func (s *Service) Forecast(ctx, id string, force bool) (*surfline.Forecast, error)
func (s *Service) Search(ctx, q string) ([]spots.Spot, error)
```
- [ ] Steps: tests with fake backend (cache hit within TTL, force bypass, id/URL → Lookup, empty name result + trailing `s` retry, breadcrumbs joined " › ") → fail → implement (port `service.py`) → pass → commit.

### Task 4: HTTP API + embedded static shell (`internal/web`, `cmd/swell-view-web`)

**Files:** Create `internal/web/server.go`, `internal/web/static/index.html` (stub), test `server_test.go`, `cmd/swell-view-web/main.go`.

**Produces:** `func NewServer(svc *service.Service, store *spots.Store) http.Handler` with routes from the spec API table plus `GET /` static. Errors JSON `{"error":msg}`: bad body 400, duplicate 409, default delete 403, unknown 404, upstream 502.
main flags: `--addr`/`SWELL_ADDR` `:8080`, `--days`/`SWELL_DAYS` 5 (validate 1–16), `--data`/`SWELL_DATA`, token from `SURFLINE_TOKEN`; graceful shutdown on SIGINT/SIGTERM.

- [ ] Steps: handler tests via `httptest` with fake backend (list, add, dup 409, delete default 403, search, forecast 502 on backend error, `/` serves HTML) → fail → implement → pass → `go run ./cmd/swell-view-web` smoke with curl against real Surfline → commit.

### Task 5: Frontend — structure, behaviour, both themes

**Files:** `internal/web/static/{index.html,app.js,base.css,rad.css,clean.css}`.

Behaviour (port of `app.py` + `formatting.py` + `chart.py`):
- Formatters: `ratingLabel` (`FAIR_TO_GOOD`→"Fair To Good"), rating colour classes `r-<KEY>`, `hourLabel`, `surfRange` ("3-4ft"), `swellText` ("2.1ft @ 14s WNW 290°"), `windText` ("8kt NE (g13)"), `localTime(ts, offset)` ("6:41am"), `tideByHour`, `bestRating` (5am–7pm), `dayTabLabel` ("★ Tue 12/8").
- Sidebar hidden by default (`s` toggles); `1`–`9` select spot; `/` opens search dialog (Enter searches; click result adds via POST then selects); `x`/`Delete` removes current custom spot (defaults → toast warning); `[`/`]`/`h`/`l` change day; `r` refresh (`?refresh=1`). Keys ignored while typing in inputs.
- Summary: Best rating, "updated h:mmam", headline (marquee in RAD), observation. Tides & Light box. Hourly table from 5am with now-row highlight. SVG chart: every 2nd hour, stacked secondary (blue) under primary (green), value label above, y ticks, now label highlighted.
- Loading + error states in summary; toasts for add/remove.
- Theme toggle button in header swaps `data-theme` and persists.
- RAD!: Win98 bevels, navy→blue gradient title bars with fake ▁□✕ buttons, tiled wave background, Verdana/Tahoma + Comic Sans headings, lime/cyan/hot-pink accents, blinking NEW! on day-to-watch, hit counter (localStorage), "Best viewed in 1024×768" footer, "RAD!" wordart logo.
- Clean: `#f6f4ef` paper, `#1d1d1b` ink, `#0f5e63` accent, system-ui, tabular-nums, 1px rules, no shadows.

- [ ] Steps: implement → run server → verify in browser (screenshot both themes with headless Chrome if available) → commit.

### Task 6: Build, Docker, docs

**Files:** `Makefile`, `Dockerfile`, `.dockerignore`, `.gitignore`, `README.md`.

- Makefile: `VERSION ?= $(shell git describe --tags --always --dirty)`, `LDFLAGS=-s -w -X main.version=$(VERSION)`, targets `build test run linux-amd64 linux-arm64 darwin-arm64 all docker clean`.
- Dockerfile: `golang:1.23-alpine` build stage with `TARGETOS/TARGETARCH` → `gcr.io/distroless/static-debian12:nonroot`, `ENV SWELL_DATA=/data/spots.json SWELL_ADDR=:8080`, `VOLUME /data`, `EXPOSE 8080`.
- [ ] Steps: `make all` → `file dist/*` shows 3 correct arches → `make docker` and `docker run` smoke (if docker available) → README → commit.
