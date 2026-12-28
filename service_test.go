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
// per location (tiles 0-1 in Aartselaar, tile 3 in Luik, tile 2 nowhere), the
// location facet on Search-Show, and detail pages.
type fakeAyvens struct {
	t        *testing.T
	tiles    []string
	facet    string
	requests []string
}

func newFakeAyvens(t *testing.T) (*fakeAyvens, *Service) {
	t.Helper()
	parts := strings.Split(readFixture(t, "grid.html"), `<div class="product product-pid" data-pid="`)
	f := &fakeAyvens{t: t, facet: facetHTML}
	for _, p := range parts[1:] {
		f.tiles = append(f.tiles, `<div class="product product-pid" data-pid="`+p)
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	svc := NewService(time.Minute)
	svc.base = srv.URL
	return f, svc
}

func (f *fakeAyvens) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests = append(f.requests, r.URL.RequestURI())
	q := r.URL.Query()
	switch {
	case strings.HasSuffix(r.URL.Path, "/Search-Show"):
		_, _ = w.Write([]byte("<html>" + f.facet + "</html>"))
	case strings.HasSuffix(r.URL.Path, "/Search-UpdateGrid"):
		if q.Get("start") != "0" {
			_, _ = w.Write([]byte("<html></html>"))
			return
		}
		var sel []string
		switch {
		case q.Get("prefn1") == "":
			sel = f.tiles
		case q.Get("prefn1") == "location" && q.Get("prefv1") == "Aartselaar":
			sel = f.tiles[:2]
		case q.Get("prefn1") == "location" && q.Get("prefv1") == "Luik":
			sel = f.tiles[3:4]
		}
		_, _ = w.Write([]byte(strings.Join(sel, "\n")))
	case strings.HasPrefix(r.URL.Path, "/nl-be/kia-ev3/"):
		_, _ = w.Write([]byte(readFixture(f.t, "detail_ev3.html")))
	case strings.HasPrefix(r.URL.Path, "/nl-be/"):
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
		"390240-tesla-modely":                "Luik",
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
	if res.Total != 1 || res.Cars[0].ID != "390240-tesla-modely" {
		t.Errorf("want only the Tesla in Luik, got %d cars", res.Total)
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
