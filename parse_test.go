package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseGrid(t *testing.T) {
	cars := ParseGrid(readFixture(t, "grid.html"))
	if len(cars) != 4 {
		t.Fatalf("want 4 cars, got %d", len(cars))
	}
	r, a, cs := cars[0], cars[1], cars[2]
	if !r.Reserved || r.Available || r.ReservedForLease || r.Status != "Gereserveerd" {
		t.Errorf("reserved tile parsed wrong: %+v", r)
	}
	if r.ID != "94d160e5-be-opel-astrasportstourer" || r.PriceEUR != 12490 || r.MileageKM != 48794 ||
		r.FirstReg != "04/10/2023" || r.FirstRegISO != "2023-10-04" || r.Fuel != "Diesel" || r.Make != "Opel" ||
		r.Model != "Astra Sports Tourer" || !strings.HasSuffix(r.URL, "/nl-be/opel-astra-sports-tourer/94d160e5-be-opel-astrasportstourer.html") {
		t.Errorf("reserved tile fields wrong: %+v", r)
	}
	if a.Reserved || !a.Available || a.Status != "Beschikbaar" || a.PriceEUR == 0 || a.URL == "" {
		t.Errorf("available tile parsed wrong: %+v", a)
	}
	if cs.Reserved || cs.Available || cs.StatusCode != "comingsoon" || cs.Status != "Binnenkort beschikbaar" {
		t.Errorf("coming-soon tile parsed wrong: %+v", cs)
	}
}

func TestParseGridEmpty(t *testing.T) {
	if n := len(ParseGrid("<html><body>no results</body></html>")); n != 0 {
		t.Fatalf("want 0, got %d", n)
	}
}

func TestParseDetail(t *testing.T) {
	d, err := ParseDetail(readFixture(t, "detail_eqa.html"), "https://x")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "390138-mercedes-benz-eqa" || d.Title != "Mercedes-Benz EQA" || d.PriceEUR != 33890 {
		t.Errorf("header wrong: %+v", d.Car)
	}
	if d.Showroom != "Aartselaar" || d.FirstReg != "31/01/2024" || d.MileageKM != 49437 || d.Fuel != "Elektrisch" ||
		d.BatteryKWh != "66 kWh" || d.RangeWLTPKM != "360 km" || !d.Available || d.Reserved {
		t.Errorf("specs wrong: %+v", d)
	}
	if d.SoHPercent == nil || *d.SoHPercent != 97.4 {
		t.Errorf("SoH wrong: %v", d.SoHPercent)
	}
	if len(d.Features) != 65 {
		t.Errorf("want 65 features, got %d", len(d.Features))
	}
	if d.HeatPump != nil || d.TowHitch != nil || d.Camera360 != nil {
		t.Errorf("flags should be unknown: %v %v %v", d.HeatPump, d.TowHitch, d.Camera360)
	}
	if d.Warranty != "Garantie van 12 maanden" {
		t.Errorf("warranty wrong: %q", d.Warranty)
	}
	if len(d.Maintenance) != 2 || !strings.HasPrefix(d.Maintenance[0], "08/04/2026") {
		t.Errorf("maintenance wrong: %q", d.Maintenance)
	}
}

func TestParseDetailNoCar(t *testing.T) {
	if _, err := ParseDetail("<html></html>", "u"); err == nil {
		t.Fatal("want error")
	}
}

func TestFlagPatterns(t *testing.T) {
	for _, s := range []string{"81 kwh business heat-pump acc", "warmtepomp", "heatpump"} {
		if !reHeatPump.MatchString(s) {
			t.Errorf("heat pump not detected in %q", s)
		}
	}
	for _, s := range []string{"camera 360°", "360° camera", "cam 360", "surround view", "360-view"} {
		if !re360.MatchString(s) {
			t.Errorf("360 not detected in %q", s)
		}
	}
	if re360.MatchString("theoretisch rijbereik 360 km") {
		t.Error("false 360 match on range")
	}
}

func TestGridValuesInDutch(t *testing.T) {
	cars := ParseGrid(readFixture(t, "grid.html"))
	r := cars[0] // Opel Astra Sports Tourer: Station Wagon, Black, Automatic
	if r.Gearbox != "Automaat" || r.Body != "Stationwagen" || r.Color != "Zwart" {
		t.Errorf("want Automaat/Stationwagen/Zwart, got %s/%s/%s", r.Gearbox, r.Body, r.Color)
	}
	cases := map[string]string{
		"Automatic": "Automaat", "Manual": "Handgeschakeld",
		"SUV": "SUV", "Hatchback": "Hatchback", "Station Wagon": "Stationwagen", "Sedan": "Sedan", "MPV": "MPV", "Van": "Bestelwagen",
		"Black": "Zwart", "Gray": "Grijs", "Grey": "Grijs", "Silver": "Zilver", "Blue": "Blauw", "White": "Wit", "Green": "Groen",
		"Red": "Rood", "Gold": "Goud", "Brown": "Bruin", "Beige": "Beige", "Onbekend": "Onbekend",
	}
	for in, want := range cases {
		if got := toDutch(in); got != want {
			t.Errorf("toDutch(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetailGoldInDutch(t *testing.T) {
	page := strings.Replace(readFixture(t, "detail_eqa.html"), "\n                                    Zwart\n", "\n                                    Gold\n", 1)
	d, err := ParseDetail(page, "u")
	if err != nil {
		t.Fatal(err)
	}
	if d.Color != "Goud" {
		t.Errorf("want Goud, got %q", d.Color)
	}
}

func TestDetailInconsistentSourceData(t *testing.T) {
	d, err := ParseDetail(readFixture(t, "detail_ev3.html"), "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Maintenance) != 2 {
		t.Fatalf("want 2 maintenance entries, got %q", d.Maintenance)
	}
	if !strings.HasPrefix(d.Maintenance[0], "12/05/2026") {
		t.Errorf("valid date changed: %q", d.Maintenance[0])
	}
	if strings.Contains(d.Maintenance[1], "1900") || !strings.HasPrefix(d.Maintenance[1], "datum onbekend") {
		t.Errorf("invalid date not replaced: %q", d.Maintenance[1])
	}
	// 81 kWh in the title vs 78 kWh in the specs is gross vs net: no warning, both exposed.
	if d.BatteryKWhTitle != "81 kWh" || d.BatteryKWh != "78 kWh" {
		t.Errorf("battery values wrong: title %q, specs %q", d.BatteryKWhTitle, d.BatteryKWh)
	}
	if len(d.DataWarnings) != 1 || !strings.Contains(d.DataWarnings[0], "01/01/1900") {
		t.Errorf("data warnings wrong: %q", d.DataWarnings)
	}
}

func TestDetailConsistentDataHasNoWarnings(t *testing.T) {
	d, err := ParseDetail(readFixture(t, "detail_eqa.html"), "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.DataWarnings) != 0 {
		t.Errorf("want no warnings, got %q", d.DataWarnings)
	}
}

func TestKWhMismatch(t *testing.T) {
	cases := []struct {
		title, spec string
		warn        bool
	}{
		{"81 kWh Business", "78 kWh", false}, // gross vs net (Kia EV3)
		{"62 kWh Pro", "58 kWh", false},      // gross vs net (VW ID.3)
		{"54 kWh SE", "49 kWh", false},       // gross vs net (MINI), 9 %
		{"44 kWh Advance", "45 kWh", true},   // specs higher than title: cannot be net
		{"77 kWh GT", "58 kWh", true},        // 25 % lower: more than gross vs net
		{"66,5 kWh Pro", "66.5 kWh", false},
		{"IV 80 LEDER", "77 kWh", false}, // no kWh in title: nothing to compare
		{"62 kWh Pro", "", false},
		{"75 kWh Long Range", "75 kWh", false},
	}
	for _, c := range cases {
		if got := kwhMismatch(c.title, c.spec) != ""; got != c.warn {
			t.Errorf("kwhMismatch(%q, %q) warn=%v, want %v", c.title, c.spec, got, c.warn)
		}
	}
}

func TestValidMaintenanceDate(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for s, want := range map[string]bool{"12/05/2026": true, "01/01/1900": false, "31/12/1989": false, "01/01/2027": false, "29/02/2024": true, "31/02/2024": false} {
		if got := validMaintenanceDate(s, now); got != want {
			t.Errorf("validMaintenanceDate(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestGridReservedForUCL(t *testing.T) {
	u := ParseGrid(readFixture(t, "grid.html"))[3]
	if u.ID != "390240-tesla-modely" || u.StatusCode != "reservedforucl" {
		t.Fatalf("wrong tile: %s %s", u.ID, u.StatusCode)
	}
	if !u.Reserved || u.Available || !u.ReservedForLease || u.Status != statusReservedLease {
		t.Errorf("UCL tile parsed wrong: reserved=%v available=%v lease=%v status=%q", u.Reserved, u.Available, u.ReservedForLease, u.Status)
	}
}

func TestDetailReservedForUCL(t *testing.T) {
	d, err := ParseDetail(readFixture(t, "detail_ucl.html"), "u")
	if err != nil {
		t.Fatal(err)
	}
	if !d.Reserved || d.Available || !d.ReservedForLease || d.Status != statusReservedLease {
		t.Errorf("UCL detail parsed wrong: reserved=%v available=%v lease=%v status=%q", d.Reserved, d.Available, d.ReservedForLease, d.Status)
	}
}

func TestCheckGrid(t *testing.T) {
	grid := readFixture(t, "grid.html")
	if err := checkGrid(grid, ParseGrid(grid)); err != nil {
		t.Errorf("valid grid rejected: %v", err)
	}
	empty := "<html><body>" + strings.Repeat(" ", 3000) + "</body></html>" // end of results, ~3.7 kB
	if err := checkGrid(empty, ParseGrid(empty)); err != nil {
		t.Errorf("empty end page rejected: %v", err)
	}
	broken := strings.Replace(grid, `class="link stretched-link"`, `class="title-link"`, 1)
	if err := checkGrid(broken, ParseGrid(broken)); !errors.Is(err, ErrStructure) {
		t.Errorf("dropped tile not detected: %v", err)
	}
	// real grid pages are 0.7-1.5 MB; pad the small fixture to a realistic size
	noTiles := strings.Repeat(strings.ReplaceAll(grid, `<div class="product product-pid" data-pid="`, `<div class="vehicle-card" data-id="`), 50)
	if err := checkGrid(noTiles, ParseGrid(noTiles)); !errors.Is(err, ErrStructure) {
		t.Errorf("large page without tiles not detected: %v", err)
	}
	noPrice := strings.ReplaceAll(grid, `<span class="value" content=`, `<span class="amount" content=`)
	noPrice = strings.ReplaceAll(noPrice, `&quot;price&quot;:`, `&quot;amount&quot;:`)
	if err := checkGrid(noPrice, ParseGrid(noPrice)); !errors.Is(err, ErrStructure) {
		t.Errorf("missing prices not detected: %v", err)
	}
}

func TestParseDetailWithoutSpecs(t *testing.T) {
	page := strings.ReplaceAll(readFixture(t, "detail_eqa.html"), `<span class="value ml-0">`, `<span class="val">`)
	if _, err := ParseDetail(page, "u"); !errors.Is(err, ErrStructure) {
		t.Errorf("want ErrStructure for a detail page without specs, got %v", err)
	}
}

func TestEquipmentFlagsOnRealPages(t *testing.T) {
	type flags struct{ heat, tow, towPrepared, cam360 string }
	show := func(b *bool) string {
		if b == nil {
			return "null"
		}
		if *b {
			return "true"
		}
		return "false"
	}
	cases := map[string]flags{
		// "Vooruitrusting trekhaak" is only the preparation for a tow hitch, not a tow hitch
		"detail_polestar2.html": {heat: "null", tow: "null", towPrepared: "true", cam360: "true"},
		"detail_ev6.html":       {heat: "null", tow: "null", towPrepared: "null", cam360: "true"},
		"detail_ev3.html":       {heat: "true", tow: "true", towPrepared: "true", cam360: "null"},
		"detail_eqa.html":       {heat: "null", tow: "null", towPrepared: "null", cam360: "null"},
	}
	for file, want := range cases {
		d, err := ParseDetail(readFixture(t, file), "u")
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		got := flags{show(d.HeatPump), show(d.TowHitch), show(d.TowHitchPrepared), show(d.Camera360)}
		if got != want {
			t.Errorf("%s: flags %+v, want %+v", file, got, want)
		}
	}
}

func TestTowHitchFlags(t *testing.T) {
	cases := []struct {
		hay           string
		tow, prepared bool
	}{
		{"trekhaak", true, false},
		{"vooruitrusting trekhaak", false, true},
		{"81 kwh business trekhaak | vooruitrusting trekhaak", true, true},
		{"voorbereiding voor trekhaak", false, true},
		{"aanhangwagenstabilisatie", false, false},
		{"elektrisch uitklapbare trekhaak", true, false},
	}
	for _, c := range cases {
		if tow, prep := towHitchFlags(c.hay); tow != c.tow || prep != c.prepared {
			t.Errorf("towHitchFlags(%q) = %v,%v want %v,%v", c.hay, tow, prep, c.tow, c.prepared)
		}
	}
}
