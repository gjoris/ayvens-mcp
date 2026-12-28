package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Car is one vehicle from the Ayvens grid (search results).
type Car struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Make        string `json:"make"`
	Model       string `json:"model"`
	Version     string `json:"version"`
	Fuel        string `json:"fuel"`
	Gearbox     string `json:"gearbox,omitempty"`
	Body        string `json:"body,omitempty"`
	Color       string `json:"color,omitempty"`
	PriceEUR    int    `json:"price_eur"`
	MileageKM   int    `json:"mileage_km"`
	FirstReg    string `json:"first_registration"` // DD/MM/YYYY as shown on the site
	FirstRegISO string `json:"first_registration_iso,omitempty"`
	Status      string `json:"status"` // Beschikbaar | Gereserveerd | Binnenkort beschikbaar | ...
	StatusCode  string `json:"status_code"`
	Reserved    bool   `json:"reserved"`
	Available   bool   `json:"available"`
	// ReservedForLease: status "Reserved for UCL" (Used Car Lease, sold in Belgium as
	// Re-lease for professionals). The site shows it as plain "Gereserveerd".
	ReservedForLease bool   `json:"reserved_for_lease"`
	Showroom         string `json:"showroom,omitempty"`
	ImageURL         string `json:"image_url,omitempty"`
}

const baseURL = "https://usedcars.ayvens.com"

var (
	reTileSplit  = regexp.MustCompile(`<div class="product product-pid" data-pid="`)
	reTracking   = regexp.MustCompile(`data-tracking-productclick="([^"]*)"`)
	reTileLink   = regexp.MustCompile(`<a class="link stretched-link" href="([^"]+)">([^<]*)</a>`)
	reStatus     = regexp.MustCompile(`(?s)<p class="d-inline-block product-availability-status ([a-z]+)">\s*(.*?)\s*</p>`)
	reDesc       = regexp.MustCompile(`(?s)<p class="product-description">\s*(.*?)\s*</p>`)
	reProps      = regexp.MustCompile(`(?s)<p class="product-properties">(.*?)</p>`)
	reDateDMY    = regexp.MustCompile(`\b(\d{2})/(\d{2})/(\d{4})\b`)
	reKM         = regexp.MustCompile(`([\d.]+)\s*km`)
	rePriceValue = regexp.MustCompile(`<span class="value" content="([\d.]+)">`)
	reImage      = regexp.MustCompile(`data-src="([^"]+)"`)
	reTags       = regexp.MustCompile(`<[^>]*>`)
	reSpaces     = regexp.MustCompile(`\s+`)
)

type tracking struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Price   float64 `json:"price"`
	Brand   string  `json:"brand"`
	Variant string  `json:"variant"`
	Body    string  `json:"dimension1"`
	Fuel    string  `json:"dimension2"`
	Gearbox string  `json:"dimension3"`
	KM      any     `json:"dimension5"`
	Color   string  `json:"dimension6"`
	Status  string  `json:"dimension22"`
	RegDate string  `json:"dimension56"`
}

var fuelNL = map[string]string{
	"Electric":                          "Elektrisch",
	"Petrol":                            "Benzine",
	"Diesel":                            "Diesel",
	"Plug-in Hybrid: Gasoline/Electric": "Plug-in hybride benzine",
	"Plug-in Hybrid: Diesel/Electric":   "Plug-in hybride diesel",
	"Hybrid: Gasoline/Electric":         "Hybride benzine",
	"Hybrid: Diesel/Electric":           "Hybride diesel",
}

// dutchTerms maps the English values of the grid tracking data (and the few
// untranslated values on detail pages) to the Dutch terms Ayvens uses on its
// detail pages, so search_cars and get_car return the same vocabulary.
var dutchTerms = map[string]string{
	"Automatic": "Automaat", "Manual": "Handgeschakeld",
	"Station Wagon": "Stationwagen", "Van": "Bestelwagen", "Convertible": "Cabriolet", "Coupe": "Coupé",
	"Black": "Zwart", "Gray": "Grijs", "Grey": "Grijs", "Silver": "Zilver", "Blue": "Blauw", "White": "Wit",
	"Green": "Groen", "Red": "Rood", "Gold": "Goud", "Brown": "Bruin", "Yellow": "Geel", "Orange": "Oranje",
	"Purple": "Paars", "Other": "Andere",
	"Liège": "Luik", // showroom: the facet says Luik, some detail pages say Liège
}

// toDutch translates a known English value; unknown values pass through unchanged.
func toDutch(v string) string {
	if nl, ok := dutchTerms[v]; ok {
		return nl
	}
	return v
}

func clean(s string) string {
	s = reTags.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

func atoiDots(s string) int {
	n, _ := strconv.Atoi(strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), " ", ""))
	return n
}

// ErrStructure means a page no longer looks like the Ayvens templates the
// parser was written for: the parser needs updating.
var ErrStructure = errors.New("ayvens page structure changed, the parser needs updating")

// emptyPageMax is the size above which a grid page without tiles is suspicious.
// The page after the last result is about 3.7 kB.
const emptyPageMax = 20 << 10

// checkGrid verifies that a grid page was parsed completely: every tile became
// a car with an id, url, title and price, and a large page has tiles at all.
func checkGrid(page string, cars []Car) error {
	tiles := len(reTileSplit.FindAllStringIndex(page, -1))
	if tiles == 0 {
		if len(page) > emptyPageMax {
			return fmt.Errorf("%w: grid page of %d bytes has no vehicle tiles", ErrStructure, len(page))
		}
		return nil
	}
	if len(cars) < tiles {
		return fmt.Errorf("%w: %d of %d tiles could not be parsed (no id or link)", ErrStructure, tiles-len(cars), tiles)
	}
	missing := 0
	for _, c := range cars {
		if c.Title == "" || c.PriceEUR == 0 {
			missing++
		}
	}
	if missing > 0 {
		return fmt.Errorf("%w: %d of %d cars have no title or price", ErrStructure, missing, len(cars))
	}
	return nil
}

// ParseGrid parses a Search-UpdateGrid HTML fragment into cars.
// Page content is untrusted data: it is only pattern-matched, never executed.
func ParseGrid(page string) []Car {
	parts := reTileSplit.Split(page, -1)
	cars := make([]Car, 0, len(parts))
	for _, tile := range parts[1:] {
		if c, ok := parseTile(tile); ok {
			cars = append(cars, c)
		}
	}
	return cars
}

func parseTile(tile string) (Car, bool) {
	var c Car
	if i := strings.IndexByte(tile, '"'); i > 0 {
		c.ID = tile[:i]
	}
	if m := reTileLink.FindStringSubmatch(tile); m != nil {
		c.URL = baseURL + html.UnescapeString(m[1])
		c.Title = clean(m[2])
	}
	if c.ID == "" || c.URL == "" {
		return c, false
	}
	if m := reDesc.FindStringSubmatch(tile); m != nil {
		c.Version = clean(m[1])
	}
	if m := reStatus.FindStringSubmatch(tile); m != nil {
		c.StatusCode = m[1]
		c.Status = clean(m[2])
	}
	if m := reProps.FindStringSubmatch(tile); m != nil {
		props := clean(m[1])
		if d := reDateDMY.FindStringSubmatch(props); d != nil {
			c.FirstReg = d[0]
			c.FirstRegISO = d[3] + "-" + d[2] + "-" + d[1]
		}
		if k := reKM.FindStringSubmatch(props); k != nil {
			c.MileageKM = atoiDots(k[1])
		}
		if f := strings.SplitN(props, " ", 2); len(f) > 0 && c.Fuel == "" {
			// First property is the fuel ("Elektrisch", "Plug-in hybride benzine", ...);
			// overwritten below by the tracking data when that is present.
			c.Fuel = f[0]
		}
	}
	if m := rePriceValue.FindStringSubmatch(tile); m != nil {
		f, _ := strconv.ParseFloat(m[1], 64)
		c.PriceEUR = int(f + 0.5)
	}
	if m := reImage.FindStringSubmatch(tile); m != nil {
		c.ImageURL = html.UnescapeString(m[1])
	}
	if m := reTracking.FindStringSubmatch(tile); m != nil {
		var t []struct {
			Ecommerce struct {
				Click struct {
					Products []tracking `json:"products"`
				} `json:"click"`
			} `json:"ecommerce"`
		}
		if json.Unmarshal([]byte(html.UnescapeString(m[1])), &t) == nil && len(t) > 0 && len(t[0].Ecommerce.Click.Products) > 0 {
			p := t[0].Ecommerce.Click.Products[0]
			c.Make = p.Brand
			if c.Title == "" {
				c.Title = p.Name
			}
			c.Model = strings.TrimSpace(strings.TrimPrefix(p.Name, p.Brand))
			if c.Version == "" {
				c.Version = p.Variant
			}
			if nl, ok := fuelNL[p.Fuel]; ok {
				c.Fuel = nl
			} else if p.Fuel != "" {
				c.Fuel = p.Fuel
			}
			c.Gearbox, c.Body, c.Color = toDutch(p.Gearbox), toDutch(p.Body), toDutch(p.Color)
			if c.PriceEUR == 0 {
				c.PriceEUR = int(p.Price + 0.5)
			}
			if c.MileageKM == 0 {
				switch v := p.KM.(type) {
				case float64:
					c.MileageKM = int(v)
				case string:
					c.MileageKM = atoiDots(v)
				}
			}
			if c.FirstRegISO == "" && p.RegDate != "" {
				if t, err := time.Parse("2006-01-02", p.RegDate); err == nil {
					c.FirstRegISO = p.RegDate
					c.FirstReg = t.Format("02/01/2006")
				}
			}
			if c.StatusCode == "" {
				c.StatusCode = strings.ToLower(strings.ReplaceAll(p.Status, " ", ""))
			}
		}
	}
	if c.StatusCode == "" {
		c.StatusCode = "available"
	}
	if c.Status == "" {
		c.Status = map[string]string{"available": "Beschikbaar", "reserved": "Gereserveerd", "comingsoon": "Binnenkort beschikbaar"}[c.StatusCode]
	}
	c.applyStatusFlags()
	return c, true
}

// statusReservedLease is the status shown for "Reserved for UCL" cars, so they
// can be told apart from cars reserved by a buyer.
const statusReservedLease = "Gereserveerd voor Re-lease"

// applyStatusFlags derives the boolean flags from StatusCode.
func (c *Car) applyStatusFlags() {
	c.Reserved = strings.HasPrefix(c.StatusCode, "reserved")
	c.Available = c.StatusCode == "available"
	c.ReservedForLease = c.StatusCode == "reservedforucl"
	if c.ReservedForLease {
		c.Status = statusReservedLease
	}
}

// CarDetail is the parsed detail page of one vehicle.
type CarDetail struct {
	Car
	Specs            map[string]string `json:"specs"`
	Features         []string          `json:"features"`
	HeatPump         *bool             `json:"heat_pump"`                   // nil = not mentioned
	TowHitch         *bool             `json:"tow_hitch"`                   // nil = not mentioned
	TowHitchPrepared *bool             `json:"tow_hitch_prepared"`          // "Vooruitrusting trekhaak": wiring only, no hitch
	Camera360        *bool             `json:"camera_360"`                  // nil = not mentioned
	SoHPercent       *float64          `json:"soh_percent"`                 // battery state of health, if published
	BatteryKWh       string            `json:"battery_kwh,omitempty"`       // from the specs; usually net (usable) capacity
	BatteryKWhTitle  string            `json:"battery_kwh_title,omitempty"` // from the title; usually gross capacity
	RangeWLTPKM      string            `json:"range_wltp_km,omitempty"`
	Warranty         string            `json:"warranty,omitempty"`
	PriceIncludes    []string          `json:"price_includes,omitempty"`
	Maintenance      []string          `json:"maintenance_history,omitempty"`
	Plate            string            `json:"license_plate,omitempty"`
	DataWarnings     []string          `json:"data_warnings,omitempty"` // inconsistencies in Ayvens' own data
}

var (
	reSpec        = regexp.MustCompile(`(?s)<div class="col-6 col-xl-3 detail-container ([^"]*)">.*?<span>([^<]+?)\s*<span class="value ml-0">(.*?)</span>`)
	reFeature     = regexp.MustCompile(`(?s)<div class="feature-section">\s*<span class="value">(.*?)</span>`)
	reH1          = regexp.MustCompile(`(?s)<h1 class="product-name">(.*?)</h1>`)
	reDetailPID   = regexp.MustCompile(`class="container product-pid product-detail[^"]*" data-pid="([^"]+)"`)
	reHeatPump    = regexp.MustCompile(`warmtepomp|heat[- ]?pump|pompe à chaleur`)
	reTowPrepared = regexp.MustCompile(`(vooruitrusting|voorbereiding|voorbereid)( voor)? trekhaak`)
	reTowHitch    = regexp.MustCompile(`\btrekhaak`)
	re360         = regexp.MustCompile(`360\s*°|360[- ]?(cam|graden|view|surround)|(camera|cam|view|zicht)\s*360|surround view|rondomzicht`)
	reSoH         = regexp.MustCompile(`(?i)\bSoH\s*:?\s*(\d{2,3}(?:[.,]\d+)?)\s*%`)
	reFAQInclude  = regexp.MustCompile(`(?s)Wat is inbegrepen in de prijs\?.*?<ul>(.*?)</ul>`)
	reLI          = regexp.MustCompile(`(?s)<li>(.*?)</li>`)
	reMaintBlock  = regexp.MustCompile(`(?s)Hieronder vind je de volledige onderhoudsgeschiedenis van de wagen\.(.*?)(?:Car-Pass|Terug\s*</button>)`)
	reDetailPrice = regexp.MustCompile(`(?s)Kopen voor.*?&euro;\s*([\d.]+),(\d{2})`)
	reCanonical   = regexp.MustCompile(`<link rel="canonical" href="([^"]+)"`)
)

func boolPtr(b bool) *bool { return &b }

// towHitchFlags tells a real tow hitch apart from the preparation for one
// ("Vooruitrusting trekhaak"). hay is the lower-case title and feature list.
func towHitchFlags(hay string) (tow, prepared bool) {
	prepared = reTowPrepared.MatchString(hay)
	tow = reTowHitch.MatchString(reTowPrepared.ReplaceAllString(hay, ""))
	return tow, prepared
}

var reKWh = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*kWh`)

func parseKWh(s string) (float64, string, bool) {
	m := reKWh.FindStringSubmatch(s)
	if m == nil {
		return 0, "", false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	return f, m[1], err == nil
}

// maxGrossNetGap is the largest relative gap between the kWh in the title and
// in the specs that is still explained by gross vs net capacity. Live data
// (2026-12) shows 2-10 %, e.g. VW ID.3 62/58, MINI SE 54/49, Polestar 2 78/75.
const maxGrossNetGap = 0.15

// kwhMismatch returns a warning when the kWh in the title and in the specs
// cannot both be right: the title usually gives the gross capacity and the
// specs the net capacity, so specs higher than the title, or more than
// maxGrossNetGap lower, is inconsistent. Returns "" otherwise.
func kwhMismatch(title, spec string) string {
	t, ts, ok1 := parseKWh(title)
	s, ss, ok2 := parseKWh(spec)
	if !ok1 || !ok2 || t <= 0 {
		return ""
	}
	if s <= t && (t-s)/t <= maxGrossNetGap {
		return ""
	}
	return fmt.Sprintf("batterijcapaciteit: titel vermeldt %s kWh, specificaties %s kWh (niet te verklaren als bruto/netto)", ts, ss)
}

// validMaintenanceDate reports whether a DD/MM/YYYY maintenance date is
// plausible: a real calendar date from 1990 up to and including today.
func validMaintenanceDate(s string, now time.Time) bool {
	t, err := time.Parse("02/01/2006", s)
	if err != nil {
		return false
	}
	return t.Year() >= 1990 && !t.After(now)
}

// ParseDetail parses a vehicle detail page. pageURL is used when the page has no canonical link.
func ParseDetail(page, pageURL string) (*CarDetail, error) {
	d := &CarDetail{Specs: map[string]string{}}
	m := reDetailPID.FindStringSubmatch(page)
	if m == nil {
		return nil, fmt.Errorf("no vehicle found on page (sold, removed, or page structure changed)")
	}
	d.ID = m[1]
	d.URL = pageURL
	if c := reCanonical.FindStringSubmatch(page); c != nil {
		d.URL = html.UnescapeString(c[1])
	}
	if h := reH1.FindStringSubmatch(page); h != nil {
		d.Title = clean(h[1])
	}
	if s := reDesc.FindStringSubmatch(page); s != nil {
		d.Version = clean(s[1])
	}
	if s := reStatus.FindStringSubmatch(page); s != nil {
		d.StatusCode, d.Status = s[1], clean(s[2])
	}
	d.applyStatusFlags()
	if p := reDetailPrice.FindStringSubmatch(page); p != nil {
		d.PriceEUR = atoiDots(p[1])
	}
	for _, s := range reSpec.FindAllStringSubmatch(page, -1) {
		k, v := clean(s[2]), clean(s[3])
		if k != "" && v != "" {
			d.Specs[k] = v
		}
	}
	if len(d.Specs) == 0 {
		return nil, fmt.Errorf("%w: detail page of %s has no specs table", ErrStructure, d.ID)
	}
	d.FirstReg = d.Specs["Datum eerste registratie"]
	if x := reDateDMY.FindStringSubmatch(d.FirstReg); x != nil {
		d.FirstRegISO = x[3] + "-" + x[2] + "-" + x[1]
	}
	d.Fuel = d.Specs["Brandstof"]
	d.Gearbox = d.Specs["Versnellingsbak"]
	d.Body = d.Specs["Categorie"]
	d.Color = toDutch(d.Specs["Kleur"])
	d.Showroom = toDutch(d.Specs["Te zien in"])
	d.Plate = d.Specs["Nummerplaat"]
	d.BatteryKWh = d.Specs["Batterijcapaciteit"]
	d.RangeWLTPKM = d.Specs["Theoretisch rijbereik"]
	if k := reKM.FindStringSubmatch(d.Specs["Kilometerstand"]); k != nil {
		d.MileageKM = atoiDots(k[1])
	}

	seen := map[string]bool{}
	for _, f := range reFeature.FindAllStringSubmatch(page, -1) {
		v := clean(f[1])
		if v != "" && !seen[v] {
			seen[v] = true
			d.Features = append(d.Features, v)
		}
	}

	hay := strings.ToLower(d.Version + " | " + strings.Join(d.Features, " | "))
	if reHeatPump.MatchString(hay) {
		d.HeatPump = boolPtr(true)
	}
	if tow, prepared := towHitchFlags(hay); tow || prepared {
		if tow {
			d.TowHitch = boolPtr(true)
		}
		if prepared {
			d.TowHitchPrepared = boolPtr(true)
		}
	}
	if re360.MatchString(hay) {
		d.Camera360 = boolPtr(true)
	}
	if s := reSoH.FindStringSubmatch(d.Version); s != nil {
		if f, err := strconv.ParseFloat(strings.ReplaceAll(s[1], ",", "."), 64); err == nil {
			d.SoHPercent = &f
		}
	}
	if fi := reFAQInclude.FindStringSubmatch(page); fi != nil {
		for _, li := range reLI.FindAllStringSubmatch(fi[1], -1) {
			v := clean(li[1])
			d.PriceIncludes = append(d.PriceIncludes, v)
			if strings.HasPrefix(strings.ToLower(v), "garantie") && d.Warranty == "" {
				d.Warranty = v
			}
		}
	}
	if mb := reMaintBlock.FindStringSubmatch(page); mb != nil {
		txt := reTags.ReplaceAllString(mb[1], "\n")
		var cur []string
		for _, line := range strings.Split(html.UnescapeString(txt), "\n") {
			line = strings.TrimSpace(reSpaces.ReplaceAllString(line, " "))
			if line == "" {
				continue
			}
			if reDateDMY.MatchString(line) && len(line) == 10 && len(cur) > 0 {
				d.Maintenance = append(d.Maintenance, strings.Join(cur, " · "))
				cur = nil
			}
			cur = append(cur, strings.TrimSuffix(line, ","))
		}
		if len(cur) > 0 {
			d.Maintenance = append(d.Maintenance, strings.Join(cur, " · "))
		}
	}
	if _, v, ok := parseKWh(d.Version); ok {
		d.BatteryKWhTitle = v + " kWh"
	}
	if w := kwhMismatch(d.Version, d.BatteryKWh); w != "" {
		d.DataWarnings = append(d.DataWarnings, w)
	}
	now := time.Now()
	for i, e := range d.Maintenance {
		if len(e) >= 10 && reDateDMY.MatchString(e[:10]) && !validMaintenanceDate(e[:10], now) {
			d.DataWarnings = append(d.DataWarnings, fmt.Sprintf("onderhoud: ongeldige datum %s vervangen door 'datum onbekend'", e[:10]))
			d.Maintenance[i] = "datum onbekend" + e[10:]
		}
	}
	return d, nil
}
