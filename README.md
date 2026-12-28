# ayvens-mcp

Read-only MCP server (stdio) for the Belgian used-car stock of Ayvens
(<https://usedcars.ayvens.com/nl-be>). Its main purpose is to show the
**reservation status** (Beschikbaar / Gereserveerd / Binnenkort beschikbaar),
which AutoScout24 does not show.

## Tools

| Tool | What it does |
|------|--------------|
| `search_cars` | Filters the full inventory. Filters: `merk`, `model`, `zoekterm`, `brandstof` (Dutch, e.g. `Elektrisch`), `prijs_min`/`prijs_max`, `bouwjaar_min`, `inschrijving_vanaf`/`inschrijving_tot` (YYYY-MM), `km_max`, `alleen_vrij`, `sorteer` (price/mileage/year), `limit`, `met_showroom`. Returns id, url, title, version, price, km, first registration, fuel, status, `reserved`/`available`, and the showroom when it is known. |
| `get_car` | Detail page by id (`390138` or `390138-mercedes-benz-eqa`) or URL: status, price, showroom ("Te zien in"), all specs, full equipment list, `heat_pump`/`tow_hitch`/`camera_360` flags, SoH, WLTP range, battery, warranty, what the price includes, and maintenance history. |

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
- Cache: inventory and detail pages are kept in memory for 10 minutes
  (`AYVENS_CACHE_TTL`, e.g. `5m`).
- Pages are untrusted data. They are only matched with regexes and never executed.
- Uses a plain desktop User-Agent and sends no personal data.

## Install

```bash
go install .
claude mcp add --scope user ayvens -- ~/go/bin/ayvens-mcp
```

## Test

```bash
go test ./...
```

The fixtures in `testdata/` are real pages saved on 2026-12-28.

Live smoke test against the current site (needs the network):

```bash
AYVENS_LIVE=1 go test -run TestLiveSmoke -v ./...
```

GitHub Actions runs gofmt, vet and the unit tests on every push and PR, and the live
smoke test every Monday (or by hand via "Run workflow").

## Limitations

- The showroom is only on the detail page. `search_cars` fills it in for cars whose
  detail page is already cached, or for the first 25 results with `met_showroom=true`.
- Equipment flags are derived from text. `null` means "not mentioned", not "absent".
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
