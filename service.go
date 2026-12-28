package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	storePath = "/on/demandware.store/Sites-leaseplan-be-Site/nl_BE"
	gridPath  = storePath + "/Search-UpdateGrid?cgid=cars%s&start=%d&sz=%d"
	showPath  = storePath + "/Search-Show?cgid=cars"
	pageSize  = 200
	maxPages  = 20 // hard stop: 4000 cars
	maxBody   = 20 << 20
)

// defaultLocations is used when the location facet cannot be read.
var defaultLocations = []string{"Aartselaar", "Luik"}

var reLocation = regexp.MustCompile(`prefn1=location&amp;prefv1=([^"&]+)`)

// parseLocations returns the values of the "Te zien in" facet, in page order.
func parseLocations(page string) []string {
	var locs []string
	seen := map[string]bool{}
	for _, m := range reLocation.FindAllStringSubmatch(page, -1) {
		v, err := url.QueryUnescape(html.UnescapeString(m[1]))
		if err == nil && v != "" && !seen[v] {
			seen[v] = true
			locs = append(locs, v)
		}
	}
	return locs
}

// Service fetches and caches Ayvens data.
type Service struct {
	client *http.Client
	ttl    time.Duration
	base   string // scheme and host to fetch from; baseURL except in tests

	mu      sync.Mutex
	gridAt  time.Time
	grid    []Car
	details map[string]cachedDetail
}

type cachedDetail struct {
	at time.Time
	d  *CarDetail
}

func NewService(ttl time.Duration) *Service {
	return &Service{
		client:  &http.Client{Timeout: 45 * time.Second},
		ttl:     ttl,
		base:    baseURL,
		details: map[string]cachedDetail{},
	}
}

func (s *Service) get(ctx context.Context, u string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "nl-BE,nl;q=0.9")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return "", errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ayvens: HTTP %d for %s", resp.StatusCode, u)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	return string(b), err
}

var errNotFound = errors.New("car no longer available on Ayvens (404)")

// All returns the full inventory, refreshed at most once per TTL.
func (s *Service) All(ctx context.Context) ([]Car, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.grid != nil && time.Since(s.gridAt) < s.ttl {
		return s.grid, s.gridAt, nil
	}
	all, err := s.fetchGrid(ctx, "")
	if err != nil {
		return nil, time.Time{}, err
	}
	if len(all) == 0 {
		return nil, time.Time{}, fmt.Errorf("%w: the first grid page returned no cars", ErrStructure)
	}
	if err := s.assignShowrooms(ctx, all); err != nil {
		return nil, time.Time{}, err
	}
	s.grid, s.gridAt = all, time.Now()
	return all, s.gridAt, nil
}

// fetchGrid loads every grid page for an optional refinement query ("&prefn1=...").
func (s *Service) fetchGrid(ctx context.Context, refine string) ([]Car, error) {
	var all []Car
	seen := map[string]bool{}
	for p := 0; p < maxPages; p++ {
		page, err := s.get(ctx, s.base+fmt.Sprintf(gridPath, refine, p*pageSize, pageSize))
		if err != nil {
			return nil, err
		}
		cars := ParseGrid(page)
		if err := checkGrid(page, cars); err != nil {
			return nil, err
		}
		for _, c := range cars {
			if !seen[c.ID] {
				seen[c.ID] = true
				all = append(all, c)
			}
		}
		if len(cars) < pageSize {
			break
		}
	}
	return all, nil
}

// assignShowrooms sets Showroom on every car from the grid filtered per
// "Te zien in" location. Cars that are in no location keep an empty showroom.
func (s *Service) assignShowrooms(ctx context.Context, cars []Car) error {
	locs := defaultLocations
	if page, err := s.get(ctx, s.base+showPath); err == nil {
		if found := parseLocations(page); found != nil {
			locs = found
		}
	}
	idx := map[string]int{}
	for i, c := range cars {
		idx[c.ID] = i
	}
	for _, loc := range locs {
		inLoc, err := s.fetchGrid(ctx, "&prefn1=location&prefv1="+url.QueryEscape(loc))
		if err != nil {
			return err
		}
		for _, c := range inLoc {
			if i, ok := idx[c.ID]; ok {
				cars[i].Showroom = loc
			}
		}
	}
	return nil
}

// SearchParams are the search_cars filters. All optional.
type SearchParams struct {
	Make     string `json:"merk,omitempty" jsonschema:"make, case-insensitive substring (e.g. Mercedes, Kia)"`
	Model    string `json:"model,omitempty" jsonschema:"model, case-insensitive substring of the model name (e.g. EQA, EV3)"`
	Query    string `json:"zoekterm,omitempty" jsonschema:"free text matched against title and version (e.g. 'Long Range', 'trekhaak')"`
	Fuel     string `json:"brandstof,omitempty" jsonschema:"fuel substring, Dutch: Elektrisch, Benzine, Diesel, Plug-in hybride, Hybride"`
	PriceMin int    `json:"prijs_min,omitempty" jsonschema:"minimum price in EUR"`
	PriceMax int    `json:"prijs_max,omitempty" jsonschema:"maximum price in EUR"`
	YearMin  int    `json:"bouwjaar_min,omitempty" jsonschema:"minimum year of first registration"`
	RegFrom  string `json:"inschrijving_vanaf,omitempty" jsonschema:"first registration on or after, YYYY-MM (e.g. 2023-09)"`
	RegTo    string `json:"inschrijving_tot,omitempty" jsonschema:"first registration on or before, YYYY-MM (inclusive month)"`
	KMMax    int    `json:"km_max,omitempty" jsonschema:"maximum mileage in km"`
	OnlyFree bool   `json:"alleen_vrij,omitempty" jsonschema:"only cars with status Beschikbaar (drops Gereserveerd and Binnenkort beschikbaar)"`
	Sort     string `json:"sorteer,omitempty" jsonschema:"price|mileage|year|newest (default newest = site order)"`
	Limit    int    `json:"limit,omitempty" jsonschema:"max results (default 50, max 500)"`
	Showroom string `json:"showroom,omitempty" jsonschema:"showroom where the car can be seen, case-insensitive (Aartselaar, Luik)"`
}

type SearchResult struct {
	Total       int            `json:"total_matches"`
	Returned    int            `json:"returned"`
	Inventory   int            `json:"inventory_size"`
	FetchedAt   time.Time      `json:"fetched_at"`
	Cars        []Car          `json:"cars"`
	StatusCount map[string]int `json:"status_count"`
}

func contains(h, n string) bool { return strings.Contains(strings.ToLower(h), strings.ToLower(n)) }

func (s *Service) Search(ctx context.Context, p SearchParams) (*SearchResult, error) {
	all, at, err := s.All(ctx)
	if err != nil {
		return nil, err
	}
	var out []Car
	counts := map[string]int{}
	for _, c := range all {
		if p.Make != "" && !contains(c.Make, p.Make) && !contains(c.Title, p.Make) {
			continue
		}
		if p.Model != "" && !contains(c.Model, p.Model) && !contains(c.Title, p.Model) {
			continue
		}
		if p.Query != "" && !contains(c.Title+" "+c.Version, p.Query) {
			continue
		}
		if p.Fuel != "" && !contains(c.Fuel, p.Fuel) {
			continue
		}
		if p.PriceMin > 0 && c.PriceEUR < p.PriceMin || p.PriceMax > 0 && c.PriceEUR > p.PriceMax {
			continue
		}
		if p.KMMax > 0 && c.MileageKM > p.KMMax {
			continue
		}
		ym := ""
		if len(c.FirstRegISO) >= 7 {
			ym = c.FirstRegISO[:7]
		}
		if p.YearMin > 0 && (ym == "" || ym < fmt.Sprintf("%04d", p.YearMin)) {
			continue
		}
		if p.RegFrom != "" && (ym == "" || ym < p.RegFrom) || p.RegTo != "" && (ym == "" || ym > p.RegTo) {
			continue
		}
		if p.OnlyFree && !c.Available {
			continue
		}
		if p.Showroom != "" && !strings.EqualFold(c.Showroom, p.Showroom) {
			continue
		}
		counts[c.Status]++
		out = append(out, c)
	}
	switch p.Sort {
	case "price":
		sort.SliceStable(out, func(i, j int) bool { return out[i].PriceEUR < out[j].PriceEUR })
	case "mileage":
		sort.SliceStable(out, func(i, j int) bool { return out[i].MileageKM < out[j].MileageKM })
	case "year":
		sort.SliceStable(out, func(i, j int) bool { return out[i].FirstRegISO > out[j].FirstRegISO })
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	total := len(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return &SearchResult{Total: total, Returned: len(out), Inventory: len(all), FetchedAt: at, Cars: out, StatusCount: counts}, nil
}

// resolve turns an id or URL into a detail-page URL.
func (s *Service) resolve(ctx context.Context, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		u, err := url.Parse(ref)
		if err != nil || u.Host != "usedcars.ayvens.com" {
			return "", errors.New("only usedcars.ayvens.com URLs are supported")
		}
		return baseURL + u.EscapedPath(), nil
	}
	if strings.HasPrefix(ref, "/nl-be/") {
		return baseURL + ref, nil
	}
	all, _, err := s.All(ctx)
	if err != nil {
		return "", err
	}
	for _, c := range all {
		if c.ID == ref || strings.HasPrefix(c.ID, ref+"-") {
			return c.URL, nil
		}
	}
	return "", fmt.Errorf("id %q not in the current Ayvens inventory (sold or wrong id); pass the full URL instead", ref)
}

// Detail fetches one detail page (cached per TTL).
func (s *Service) Detail(ctx context.Context, ref string) (*CarDetail, error) {
	u, err := s.resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if c, ok := s.details[u]; ok && time.Since(c.at) < s.ttl {
		s.mu.Unlock()
		return c.d, nil
	}
	s.mu.Unlock()
	page, err := s.get(ctx, s.base+strings.TrimPrefix(u, baseURL))
	if err != nil {
		return nil, err
	}
	d, err := ParseDetail(page, u)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	// enrich with grid-only fields (make/model split, image)
	for _, c := range s.grid {
		if c.ID == d.ID {
			d.Make, d.Model, d.ImageURL = c.Make, c.Model, c.ImageURL
			if d.PriceEUR == 0 {
				d.PriceEUR = c.PriceEUR
			}
			break
		}
	}
	s.details[u] = cachedDetail{at: time.Now(), d: d}
	s.mu.Unlock()
	return d, nil
}
