package main

import (
	"os"
	"strings"
	"testing"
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
	if len(cars) != 3 {
		t.Fatalf("want 3 cars, got %d", len(cars))
	}
	r, a, cs := cars[0], cars[1], cars[2]
	if !r.Reserved || r.Available || r.Status != "Gereserveerd" {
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
