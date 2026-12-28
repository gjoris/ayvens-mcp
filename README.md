# ayvens-mcp

[![ci](https://github.com/gjoris/ayvens-mcp/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/gjoris/ayvens-mcp/actions/workflows/ci.yml?query=branch%3Amain)
[![release](https://img.shields.io/github/v/release/gjoris/ayvens-mcp)](https://github.com/gjoris/ayvens-mcp/releases/latest)
[![coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)](https://github.com/gjoris/ayvens-mcp/blob/main/scripts/coverage.sh)
[![go](https://img.shields.io/github/go-mod/go-version/gjoris/ayvens-mcp)](https://github.com/gjoris/ayvens-mcp/blob/main/go.mod)
[![license](https://img.shields.io/github/license/gjoris/ayvens-mcp)](https://github.com/gjoris/ayvens-mcp/blob/main/LICENSE)

Read-only MCP server (stdio) for the Belgian used-car stock of Ayvens
(<https://usedcars.ayvens.com/nl-be>). Its main purpose is to show the
**reservation status** (Beschikbaar / Gereserveerd / Binnenkort beschikbaar),
which AutoScout24 does not show.

## Tools

| Tool | What it does |
|------|--------------|
| `search_cars` | Filters the full inventory. Filters: `merk`, `model`, `zoekterm`, `brandstof` (Dutch, e.g. `Elektrisch`), `prijs_min`/`prijs_max`, `bouwjaar_min`, `inschrijving_vanaf`/`inschrijving_tot` (YYYY-MM), `km_max`, `alleen_vrij`, `sorteer` (price/mileage/year), `limit`, `showroom` (Aartselaar, Luik). Returns id, url, title, version, price, km, first registration, fuel, status, `reserved`/`available`/`reserved_for_lease`, and the showroom. |
| `get_car` | Detail page by id (`390138` or `390138-mercedes-benz-eqa`) or URL: status, price, showroom ("Te zien in"), all specs, full equipment list, `heat_pump`/`tow_hitch`/`tow_hitch_prepared`/`camera_360` flags, SoH, WLTP range, battery, warranty, what the price includes, and maintenance history. |

Status `Gereserveerd voor Re-lease` (`reserved_for_lease: true`) is Ayvens' internal
status "Reserved for UCL": UCL is Used Car Lease, sold in Belgium as Re-lease for
professionals. The car is reserved for a lease customer rather than a buyer, so it cannot be bought now. The site
itself shows it as plain "Gereserveerd".

## How it works

- Inventory: `Search-UpdateGrid?cgid=cars&start=N&sz=200` (Salesforce Commerce
  Cloud), fetched page by page until a page comes back short or empty. Each tile is
  parsed from its HTML and from the `data-tracking-productclick` JSON, which holds
  brand, fuel, km, date and status. English values for fuel, gearbox, body
  and color are translated to the Dutch terms of the detail pages.
- Showroom: the location facet on `Search-Show` gives the locations (fallback:
  Aartselaar, Luik), and the grid filtered with `prefn1=location&prefv1=<location>` says
  which cars are where.
- Cache: inventory and detail pages are kept in memory for 10 minutes
  (`AYVENS_CACHE_TTL`, e.g. `5m`).
- Pages are untrusted data. They are only matched with regexes and never executed.
- Uses a plain desktop User-Agent and sends no personal data.

## Install

From a [release](https://github.com/gjoris/ayvens-mcp/releases) (macOS or Linux, arm64 or
amd64): unpack the archive, put `ayvens-mcp` on your `PATH`, and register it:

```bash
claude mcp add --scope user ayvens -- /path/to/ayvens-mcp
```

Or build it with Go:

```bash
go install github.com/gjoris/ayvens-mcp@latest
claude mcp add --scope user ayvens -- ~/go/bin/ayvens-mcp
```

The repository is private, so `go install` needs `GOPRIVATE=github.com/gjoris/*` and Git
access to it.

`AYVENS_CACHE_TTL` (e.g. `5m`) overrides the 10-minute cache. An invalid value stops the
server with an error.

## Test

```bash
go test ./...            # unit tests and BDD scenarios
./scripts/coverage.sh    # same, with -race and the 100% coverage gate CI uses
```

- **BDD:** the Gherkin scenarios in [`features/`](features) describe the behaviour of
  both tools. [godog](https://github.com/cucumber/godog) runs them in `go test` against
  the real server (`run` and `newServer`) over an in-memory MCP transport, with a fake
  Ayvens site (`httptest`) that serves the fixtures.
- **Unit tests** cover the parsers and the edge cases.
- **Coverage:** every line and function is covered. CI fails below 100%.

The fixtures in `testdata/` are real pages saved on 2026-12-28.

Live smoke test against the current site (needs the network):

```bash
AYVENS_LIVE=1 go test -run TestLiveSmoke -v ./...
```

GitHub Actions runs gofmt, vet and the unit tests on every push and PR, and the live
smoke test every Monday (or by hand via "Run workflow").

## Limitations

- The showroom comes from the site's "Te zien in" filter: one extra grid request per
  location on each refresh. A few cars are in no location; their showroom stays empty,
  and their detail page shows none either.
- Equipment flags are derived from the title and the equipment list. `null` means "not
  mentioned", not "absent". Wording seen across the full stock (2026-12-28): `Warmtepomp`
  and `Heat-Pump`, `Trekhaak`, `Vooruitrusting trekhaak` (only prepared, so
  `tow_hitch_prepared`, not `tow_hitch`), and `360° camera` and `360°CAM`.
- The parsers depend on CSS classes (`product-availability-status`, `detail-container`,
  `feature-section`) and on the tracking JSON. When Ayvens changes its templates, the
  tools return an error ("page structure changed") instead of empty or partial results:
  tiles that cannot be parsed, cars without a title or price, a large grid page without
  tiles, or a detail page without a specs table. The weekly live test catches this too.
- Data quality comes from Ayvens. `get_car` lists inconsistencies in `data_warnings`
  instead of hiding them. The title usually gives the gross battery capacity
  (`battery_kwh_title`) and the specs the net capacity (`battery_kwh`); a warning only
  appears when the gap cannot be gross versus net (specs higher, or more than 15 % lower).
  Implausible maintenance dates such as `01/01/1900` are flagged too.
  Those dates are replaced by `datum onbekend`; km and garage are kept.

## Contributing and releases

See [CONTRIBUTING.md](CONTRIBUTING.md) for the TDD/BDD workflow, the coverage gate and
the release procedure.

## License

[MIT](LICENSE)
