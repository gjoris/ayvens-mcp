package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const facetHTML = `<div class="card-body content value" id="refinement-location"><ul class="values content">
<li><button data-href="/on/demandware.store/Sites-leaseplan-be-Site/nl_BE/Search-ShowAjax?cgid=cars&amp;prefn1=location&amp;prefv1=Luik"></button></li>
<li><button data-href="/on/demandware.store/Sites-leaseplan-be-Site/nl_BE/Search-ShowAjax?cgid=cars&amp;prefn1=location&amp;prefv1=Aartselaar"></button></li>
</ul></div>`

// fakeAyvens serves the fixtures like the real site: the full grid, the grid
// per location, the
// location facet on Search-Show, and detail pages.
// Locations: Opel and Tesla in Aartselaar, Škoda in Luik, BMW nowhere.
type fakeAyvens struct {
	t            *testing.T
	tiles        []string
	facet        string
	requests     []string
	gridStatus   int                 // non-zero: grid requests answer with this HTTP status
	locStatus    int                 // non-zero: grid requests per location answer with this HTTP status
	detailEdit   func(string) string // optional rewrite of detail pages
	detailStatus int                 // non-zero: detail requests answer with this HTTP status
	transform    func(string) string // optional rewrite of grid pages (simulates a site change)
	srv          *httptest.Server
}

func newFakeAyvens(t *testing.T) (*fakeAyvens, *Service) {
	t.Helper()
	parts := strings.Split(readFixture(t, "grid.html"), `<div class="product product-pid" data-pid="`)
	f := &fakeAyvens{t: t, facet: facetHTML}
	for _, p := range parts[1:] {
		f.tiles = append(f.tiles, `<div class="product product-pid" data-pid="`+p)
	}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f, f.service(time.Minute)
}

// service returns a Service that talks to the fake site.
func (f *fakeAyvens) service(ttl time.Duration) *Service {
	svc := NewService(ttl)
	svc.base = f.srv.URL
	return svc
}

func (f *fakeAyvens) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests = append(f.requests, r.URL.RequestURI())
	q := r.URL.Query()
	switch {
	case strings.HasSuffix(r.URL.Path, "/Search-Show"):
		_, _ = w.Write([]byte("<html>" + f.facet + "</html>"))
	case strings.HasSuffix(r.URL.Path, "/Search-UpdateGrid"):
		if f.gridStatus != 0 {
			w.WriteHeader(f.gridStatus)
			return
		}
		if f.locStatus != 0 && q.Get("prefn1") == "location" {
			w.WriteHeader(f.locStatus)
			return
		}
		if q.Get("start") != "0" {
			_, _ = w.Write([]byte("<html></html>"))
			return
		}
		var sel []string
		switch {
		case q.Get("prefn1") == "":
			sel = f.tiles
		case q.Get("prefn1") == "location" && q.Get("prefv1") == "Aartselaar":
			sel = []string{f.tiles[0], f.tiles[3]}
		case q.Get("prefn1") == "location" && q.Get("prefv1") == "Luik":
			sel = f.tiles[1:2]
		}
		page := strings.Join(sel, "\n")
		if f.transform != nil {
			page = f.transform(page)
		}
		_, _ = w.Write([]byte(page))
	case strings.HasPrefix(r.URL.Path, "/nl-be/") && f.detailStatus != 0:
		w.WriteHeader(f.detailStatus)
	case strings.HasPrefix(r.URL.Path, "/nl-be/tesla-model-y/"):
		page := readFixture(f.t, "detail_ucl.html")
		if f.detailEdit != nil {
			page = f.detailEdit(page)
		}
		_, _ = w.Write([]byte(page))
	case strings.HasPrefix(r.URL.Path, "/nl-be/empty/"):
		_, _ = w.Write([]byte("<html><body>Deze pagina bestaat niet meer</body></html>"))
	case strings.HasPrefix(r.URL.Path, "/nl-be/kia-ev3/"):
		_, _ = w.Write([]byte(readFixture(f.t, "detail_ev3.html")))
	case strings.HasPrefix(r.URL.Path, "/nl-be/mercedes-benz-eqa/"):
		_, _ = w.Write([]byte(readFixture(f.t, "detail_eqa.html")))
	default:
		http.NotFound(w, r)
	}
}

func TestSearchFillsShowroomFromGrid(t *testing.T) {
	_, svc := newFakeAyvens(t)
	res, err := svc.Search(context.Background(), SearchParams{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range res.Cars {
		got[c.ID] = c.Showroom
	}
	want := map[string]string{
		"94d160e5-be-opel-astrasportstourer": "Aartselaar",
		"392768-skoda-enyaq":                 "Luik",
		"390240-tesla-modely":                "Aartselaar",
	}
	for id, sr := range want {
		if got[id] != sr {
			t.Errorf("showroom of %s = %q, want %q", id, got[id], sr)
		}
	}
	if res.Cars[2].Showroom != "" {
		t.Errorf("car without location got showroom %q", res.Cars[2].Showroom)
	}
}

func TestSearchFiltersOnShowroom(t *testing.T) {
	_, svc := newFakeAyvens(t)
	res, err := svc.Search(context.Background(), SearchParams{Showroom: "luik"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 1 || res.Cars[0].ID != "392768-skoda-enyaq" {
		t.Errorf("want only the Škoda in Luik, got %d cars", res.Total)
	}
}

func TestLocationsFallBackWhenFacetMissing(t *testing.T) {
	f, svc := newFakeAyvens(t)
	f.facet = ""
	res, err := svc.Search(context.Background(), SearchParams{Showroom: "Aartselaar"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 2 {
		t.Errorf("fallback locations not used: %d cars in Aartselaar", res.Total)
	}
}

func TestParseLocations(t *testing.T) {
	got := parseLocations(facetHTML)
	if strings.Join(got, ",") != "Luik,Aartselaar" {
		t.Errorf("parseLocations = %q", got)
	}
	if parseLocations("<html></html>") != nil {
		t.Error("want nil without facet")
	}
}

func TestDetailShowroomLiegeIsLuik(t *testing.T) {
	page := strings.Replace(readFixture(t, "detail_eqa.html"), "\n                                    Aartselaar\n", "\n                                    Liège\n", 1)
	d, err := ParseDetail(page, "u")
	if err != nil {
		t.Fatal(err)
	}
	if d.Showroom != "Luik" {
		t.Errorf("want Luik, got %q", d.Showroom)
	}
}
