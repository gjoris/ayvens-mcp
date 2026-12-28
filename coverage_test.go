package main

import (
	"context"
	"errors"
	"html"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// failingTransport cannot connect, like a closed stdin.
type failingTransport struct{}

func (failingTransport) Connect(context.Context) (mcp.Connection, error) {
	return nil, errors.New("no stdio")
}

func TestMainExitsWithErrorCode(t *testing.T) {
	oldStdio, oldExit := stdio, exit
	defer func() { stdio, exit = oldStdio, oldExit }()
	code := -1
	stdio, exit = failingTransport{}, func(c int) { code = c }
	main()
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
}

func TestRunCacheTTL(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }
	if err := run(context.Background(), env("abc"), failingTransport{}); err == nil || !strings.Contains(err.Error(), "AYVENS_CACHE_TTL") {
		t.Errorf("invalid TTL: got %v", err)
	}
	if err := run(context.Background(), env("5m"), failingTransport{}); err == nil || !strings.Contains(err.Error(), "no stdio") {
		t.Errorf("valid TTL should reach the transport: got %v", err)
	}
}

// gridTile builds a minimal grid tile; tracking is the product JSON, or "" for none.
func gridTile(id, body, tracking string) string {
	t := `<div class="product product-pid" data-pid="` + id + `">`
	if tracking != "" {
		t += `<span data-tracking-productclick="` + html.EscapeString(`[{"ecommerce":{"click":{"products":[`+tracking+`]}}}]`) + `"></span>`
	}
	return t + body + `</div>`
}

const emptyLink = `<a class="link stretched-link" href="/nl-be/x/1-x.html"></a>`

func TestParseTileFallsBackToTrackingData(t *testing.T) {
	cars := ParseGrid(gridTile("1-x", emptyLink, `{"name":"Hyundai Nexo","brand":"Hyundai","variant":"Premium","price":19999.6,"dimension2":"Hydrogen","dimension5":"12.345","dimension56":"2022-03-01","dimension22":"Coming soon"}`))
	c := cars[0]
	if c.Title != "Hyundai Nexo" || c.Model != "Nexo" || c.Version != "Premium" || c.Fuel != "Hydrogen" || c.PriceEUR != 20000 ||
		c.MileageKM != 12345 || c.FirstReg != "01/03/2022" || c.FirstRegISO != "2022-03-01" || c.StatusCode != "comingsoon" {
		t.Errorf("fallback to tracking data wrong: %+v", c)
	}
}

func TestParseTileNumericMileageAndBadDate(t *testing.T) {
	c := ParseGrid(gridTile("1-x", emptyLink, `{"name":"X","brand":"Y","dimension5":5000,"dimension56":"2022-13-45"}`))[0]
	if c.MileageKM != 5000 || c.FirstRegISO != "" {
		t.Errorf("numeric km or bad date wrong: km=%d reg=%q", c.MileageKM, c.FirstRegISO)
	}
}

func TestParseTileWithoutStatusIsAvailable(t *testing.T) {
	c := ParseGrid(gridTile("1-x", emptyLink, ""))[0]
	if c.StatusCode != "available" || c.Status != "Beschikbaar" || !c.Available {
		t.Errorf("tile without status: %+v", c)
	}
}

func TestDetailWarnsOnImplausibleKWh(t *testing.T) {
	page := strings.Replace(readFixture(t, "detail_ev3.html"), "81 kWh Business", "95 kWh Business", -1)
	d, err := ParseDetail(page, "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.DataWarnings) != 2 || !strings.Contains(d.DataWarnings[0], "95 kWh") {
		t.Errorf("want a kWh warning, got %q", d.DataWarnings)
	}
}

func TestServiceRequestErrors(t *testing.T) {
	svc := NewService(0)
	svc.base = "http://bad\x7fhost" // invalid URL: request cannot be built
	if _, _, err := svc.All(context.Background()); err == nil {
		t.Error("want an error for an invalid base URL")
	}
	f, svc := newFakeAyvens(t)
	f.srv.Close() // nothing listens any more: network error
	if _, _, err := svc.All(context.Background()); err == nil {
		t.Error("want a network error")
	}
}

func TestSearchCapsLimit(t *testing.T) {
	_, svc := newFakeAyvens(t)
	res, err := svc.Search(context.Background(), SearchParams{Limit: 10000})
	if err != nil || res.Returned != 4 {
		t.Fatalf("limit 10000: %v, %d cars", err, res.Returned)
	}
}

func TestDetailTakesPriceFromGridWhenMissing(t *testing.T) {
	f, svc := newFakeAyvens(t)
	f.detailEdit = func(p string) string { return strings.ReplaceAll(p, "Kopen voor", "Leasen voor") }
	d, err := svc.Detail(context.Background(), "390240")
	if err != nil {
		t.Fatal(err)
	}
	if d.PriceEUR != 37990 {
		t.Errorf("price from grid: got %d", d.PriceEUR)
	}
}

func TestBuildVersion(t *testing.T) {
	cases := []struct {
		set  string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"v1.2.3", nil, false, "v1.2.3"}, // set by -ldflags at release
		{"dev", &debug.BuildInfo{Main: debug.Module{Version: "v1.0.0"}}, true, "v1.0.0"}, // go install ...@v1.0.0
		{"dev", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "dev"},   // local build
		{"dev", nil, false, "dev"}, // no build info
	}
	for _, c := range cases {
		if got := buildVersion(c.set, c.info, c.ok); got != c.want {
			t.Errorf("buildVersion(%q, %v, %v) = %q, want %q", c.set, c.info, c.ok, got, c.want)
		}
	}
}
