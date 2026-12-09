# swell-view-web — Design

Port of `surf-tui` (Python/Textual + surf-mcp's Surfline client) to a single Go binary
serving a web UI with two themes: **RAD!** (default, 2000s retro) and **Clean**.

## Goals

- Feature parity with surf-tui: default spots (Oceanside Pier N/S, Tamarack), find & add any
  spot (name, Surfline URL, or 24-hex id; trailing-`s` fallback), remove added spots
  (defaults protected), day tabs (★ for day-to-watch), best rating + updated time,
  headline/observation, tides & light panel, hourly table from 5am (rating, tide, surf,
  primary/secondary swell, wind, weather) with "now" highlight, stacked surf-height chart
  (secondary blue, rest green), refresh, 15-minute cache, `--days 1-16`.
- Keyboard shortcuts mirror the TUI: `1-9`, `s`, `/`, `[` `]` / `h` `l`, `r`, `x`/`Delete`.
- One static binary (`CGO_ENABLED=0`) with assets embedded; builds for linux/amd64,
  linux/arm64, darwin/arm64 via Makefile; Dockerfile for quick runs.

Non-goals: auth, multi-user spot lists, the extra "science" fields surf-mcp returns but the
TUI never displays (energy, consistency, tide pushes, pressure).

## Feasibility (spike)

Plain Go `net/http` with browser-like headers returns 200 from the forecast, search, and
taxonomy endpoints — no uTLS/Chrome impersonation needed. Go on macOS uses the system
keychain, so surf-tui's Zscaler CA-bundle workaround is unnecessary; Linux/Docker honour
`SSL_CERT_FILE`.

## Architecture

```
cmd/swell-view-web/main.go   flags, wiring, http.Server
internal/surfline            HTTP client + normalizers → Forecast (port of surfline_client.py)
internal/service             TTL cache, search resolution (id/url/name + fallbacks)
internal/spots               Spot model, defaults, JSON-file store
internal/web                 handlers, JSON API, embedded static assets (go:embed)
internal/web/static          index.html, app.js, rad.css, clean.css, base.css
```

Stdlib only. The `surfline` package takes a base URL + `*http.Client` so tests use
`httptest.Server` fixtures.

### API

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/spots` | `[{id,name,region,default}]` |
| POST | `/api/spots` | body `{id,name,region}` → add (409 if present) |
| DELETE | `/api/spots/{id}` | remove added spot (403 for defaults, 404 unknown) |
| GET | `/api/search?q=` | candidate spots |
| GET | `/api/forecast/{id}?refresh=1` | normalized forecast (pre-formatted display fields) |

Forecast JSON mirrors surf-mcp's shape (`daily[].hourly[]`, `tide_hourly`, `tide_extrema`,
`sunlight`, `fetched_at_utc`). Display formatting (rating labels, swell/wind text) is done
client-side in `app.js`, mirroring `formatting.py`, so the API stays data-only. Errors are
`{error: "..."}` with 4xx/502.

### Frontend

Single page, vanilla JS, no build step. Layout: header (title, theme toggle), collapsible
spots sidebar (hidden by default, like TUI), spot title, day tabs, summary, Tides & Light
box, hourly table, SVG stacked bar chart (every 2nd hour, value labels, now-hour highlight).
Search is a modal dialog. Theme stored in `localStorage` (`rad` default), applied as
`data-theme` on `<html>`; each theme is one CSS file over shared structural CSS.

- **RAD!**: tiled wave/star background, Win98-style beveled windows with gradient title
  bars, Verdana/Tahoma/Comic-ish headings, neon lime/cyan/hot-pink, marquee headline,
  blinking "NEW!" on day-to-watch, fake hit counter, "Best viewed at 1024×768" footer.
- **Clean**: paper off-white, near-black ink, single deep-teal accent, system sans with
  tabular numerals, thin rules, no shadows/gradients/glass.

## Config & runtime

Flags (env fallbacks): `--addr` (`SWELL_ADDR`, `:8080`), `--days` (`SWELL_DAYS`, 5),
`--data` spots file (`SWELL_DATA`, default `$XDG_CONFIG_HOME/swell-view/spots.json`),
`SURFLINE_TOKEN` passthrough. Docker: data at `/data/spots.json`, volume-mountable.

## Error handling

Upstream failures → 502 with message, shown in the summary area as in the TUI. Malformed
upstream fields are skipped (nil-safe normalizers). Store load errors → empty custom list.

## Testing

Go unit tests: normalizers + merge against fixture JSON (httptest), cardinal conversion,
id extraction, search fallback (trailing `s`, id → taxonomy region), cache TTL/force, store
persistence + default protection, API handler status codes. Manual smoke: run binary, hit
real Surfline, view both themes.

## Build

Makefile targets: `build` (host), `linux-amd64`, `linux-arm64`, `darwin-arm64`, `all`,
`test`, `run`, `docker`, `clean`. Output `dist/swell-view-web-<os>-<arch>`.
Dockerfile: multi-stage `golang` → `gcr.io/distroless/static` (has CA certs, non-root).
