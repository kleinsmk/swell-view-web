# swell-view-web

Surfline surf forecasts in your browser — a single Go binary port of
[surf-tui](../surf-tui). Two looks: **RAD!** (default, 2000s homepage energy) and **Clean**
(a printed tide table). Switch with the header button, the `t` key, or `?theme=clean|rad`.

Default spots: **Oceanside Pier North**, **Oceanside Pier South**, **Tamarack**. Add any other
Surfline spot by name, Surfline URL, or 24-hex spot id; added spots are saved server-side.

## Run

```bash
make run                     # http://localhost:8080
go run ./cmd/swell-view-web --days 10 --addr :9000
```

| Flag | Env | Default |
|------|-----|---------|
| `--addr` | `SWELL_ADDR` | `:8080` |
| `--days` (1–16) | `SWELL_DAYS` | `5` |
| `--data` | `SWELL_DATA` | `$XDG_CONFIG_HOME/swell-view/spots.json` (`~/.config/...`) |
| — | `SURFLINE_TOKEN` | unset (only needed for account-scoped data) |

## Build

```bash
make all            # dist/swell-view-web-{linux-amd64,linux-arm64,darwin-arm64}
make build          # host platform → dist/swell-view-web
make test
```

Binaries are static (`CGO_ENABLED=0`) with all web assets embedded.

> macOS note: some managed Macs block executing binaries from `~/Documents`
> (`Killed: 9`). Copy the binary elsewhere (e.g. `~/bin`) to run it.

## Docker

```bash
make docker && make docker-run      # http://localhost:8080
# or
docker build -t swell-view-web . && docker run --rm -p 8080:8080 -v swell-view-data:/data swell-view-web
```

Spots persist in the `/data` volume. Behind a TLS-intercepting proxy (Zscaler etc.), mount
your CA bundle and set `SSL_CERT_FILE`, e.g.
`-v /path/ca.pem:/ca.pem:ro -e SSL_CERT_FILE=/ca.pem`.

## Keys

| Key | Action |
|-----|--------|
| `1`–`9` | Select spot |
| `s` | Show / hide spots list (hidden by default) |
| `/` | Find & add a spot |
| `[` `]` (or `h` `l`) | Previous / next day |
| `r` | Refresh (forecasts cached 15 min) |
| `x` / `Delete` | Remove current added spot |
| `t` | Toggle theme |

## API

`GET /api/spots` · `POST /api/spots` `{id,name,region}` · `DELETE /api/spots/{id}` ·
`GET /api/search?q=` · `GET /api/forecast/{id}[?refresh=1]`
