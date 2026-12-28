package main

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveSmoke checks the live Ayvens site against the parsers. It is opt-in
// (AYVENS_LIVE=1) because it needs the network and depends on the current stock.
func TestLiveSmoke(t *testing.T) {
	if os.Getenv("AYVENS_LIVE") != "1" {
		t.Skip("set AYVENS_LIVE=1 to run the live smoke test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	svc := NewService(time.Minute)

	cars, _, err := svc.All(ctx) // fails with ErrStructure when tiles stop parsing
	if err != nil {
		t.Fatal(err)
	}
	if len(cars) < 100 {
		t.Fatalf("only %d cars in the inventory, expected at least 100", len(cars))
	}
	var free *Car
	statuses, showrooms := map[string]int{}, map[string]int{}
	for i, c := range cars {
		statuses[c.StatusCode]++
		showrooms[c.Showroom]++
		if c.ID == "" || c.URL == "" || c.Make == "" || c.Fuel == "" || c.FirstRegISO == "" || c.MileageKM == 0 {
			t.Errorf("car %d has empty required fields: %+v", i, c)
		}
		if free == nil && c.Available {
			free = &cars[i]
		}
	}
	t.Logf("%d cars, statuses %v, showrooms %v", len(cars), statuses, showrooms)
	if showrooms[""]*10 > len(cars) {
		t.Errorf("%d of %d cars have no showroom: the location filter no longer works", showrooms[""], len(cars))
	}
	if free == nil {
		t.Fatal("no available car in the inventory")
	}

	d, err := svc.Detail(ctx, free.URL)
	if err != nil {
		t.Fatal(err)
	}
	if free.Showroom != "" && d.Showroom != free.Showroom {
		t.Errorf("showroom of %s: grid says %q, detail page says %q", free.ID, free.Showroom, d.Showroom)
	}
	if d.ID != free.ID || d.Showroom == "" || d.PriceEUR == 0 || len(d.Specs) < 10 || len(d.Features) == 0 || !d.Available {
		t.Errorf("detail page of %s parsed incompletely: showroom=%q price=%d specs=%d features=%d available=%v",
			free.ID, d.Showroom, d.PriceEUR, len(d.Specs), len(d.Features), d.Available)
	}
}
