package econ_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestDate(t *testing.T) {
	for _, tc := range []struct {
		day       int64
		y, m, dom int
	}{
		{0, 1, 1, 1}, {30, 1, 1, 31}, {31, 1, 2, 1}, {58, 1, 2, 28}, {59, 1, 3, 1},
		{364, 1, 12, 31}, {365, 2, 1, 1}, {365*3 + 180, 4, 6, 30},
	} {
		if y, m, d := econ.Date(tc.day); y != tc.y || m != tc.m || d != tc.dom {
			t.Errorf("day %d = %d-%02d-%02d, want %d-%02d-%02d", tc.day, y, m, d, tc.y, tc.m, tc.dom)
		}
	}
}

func TestHolidays(t *testing.T) {
	xmas := content.Holiday{Start: "12-20", Days: 14, Regions: []string{"Europe"}, Countries: []string{"US"}}
	for day, want := range map[int64]bool{352: false, 353: true, 364: true, 365: true, 366: true, 367: false, 365 + 353: true} {
		// 12-20 is day-of-year 353; 14 days end on 2 January (day 1 of the next year).
		if got := econ.HolidayActive(xmas, day); got != want {
			t.Errorf("day %d active = %v, want %v", day, got, want)
		}
	}
	if !econ.HolidayApplies(xmas, content.Country{ISO2: "FR", Region: "Europe"}) || !econ.HolidayApplies(xmas, content.Country{ISO2: "US", Region: "Americas"}) ||
		econ.HolidayApplies(xmas, content.Country{ISO2: "JP", Region: "Asia"}) {
		t.Error("applies")
	}
	if econ.HolidayActive(content.Holiday{Start: "bad", Days: 1}, 0) != true {
		t.Error("a malformed date falls back to 1 January")
	}
}

func TestSeasonFactors(t *testing.T) {
	c := &content.Content{
		Seasons: []content.Season{{Climate: "temperate", Hemisphere: "north",
			Tourism:  [12]float64{0.8, 1, 1, 1, 1, 1, 1.4, 1, 1, 1, 1, 1},
			Business: [12]float64{1.2, 1, 1, 1, 1, 1, 0.8, 1, 1, 1, 1, 1}}},
		Holidays: []content.Holiday{{Start: "07-10", Days: 3, Regions: []string{"Europe"}, Tourism: 1.5, Business: 0.5}},
	}
	tourist := content.Country{ISO2: "AA", Region: "Europe", Stats: content.CountryStats{Climate: "temperate", Hemisphere: "north", Tourism: 1, Business: 0}}
	mixed := content.Country{ISO2: "BB", Region: "Asia", Stats: content.CountryStats{Climate: "temperate", Hemisphere: "north", Tourism: 0.5, Business: 0.5}}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-12 }

	if f := econ.Season(c, tourist, 0); !near(f.Demand, 0.8) || !near(f.Business, 1.2/0.8) {
		t.Errorf("tourist January = %+v", f)
	}
	if f := econ.Season(c, mixed, 0); !near(f.Demand, 1.0) || !near(f.Business, 1.2) {
		t.Errorf("mixed January = %+v", f)
	}
	july10 := int64(31 + 28 + 31 + 30 + 31 + 30 + 9)
	if f := econ.Season(c, tourist, july10); !near(f.Demand, 1.4*1.5) || !near(f.Business, 0.8*0.5/(1.4*1.5)) {
		t.Errorf("tourist on the holiday = %+v", f)
	}
	if f := econ.Season(c, mixed, july10); !near(f.Demand, 1.1) {
		t.Errorf("an Asian country ignores the European holiday: %+v", f)
	}
	none := content.Country{Stats: content.CountryStats{Climate: "polar"}}
	if f := econ.Season(c, none, 0); f.Demand != 1 || f.Business != 1 {
		t.Errorf("unknown climate = %+v", f)
	}
	zero := &content.Content{Seasons: []content.Season{{Climate: "temperate", Hemisphere: "north"}}}
	if f := econ.Season(zero, tourist, 0); f.Demand != 1 || f.Business != 1 {
		t.Errorf("all-zero curves = %+v", f)
	}
}

// The real content: European summer beats winter for a tourist country.
func TestRealSeasons(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	es, _ := b.World.Country("ES")
	jan := econ.Season(&b.Content, es, 15)
	aug := econ.Season(&b.Content, es, 220)
	if aug.Demand <= jan.Demand {
		t.Errorf("Spain: January %v, August %v", jan.Demand, aug.Demand)
	}
}

func TestFlownCountries(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Routes["rt1"] = &state.Route{ID: "rt1", From: "LHR", To: "CDG"}
	s.Routes["rt2"] = &state.Route{ID: "rt2", From: "CDG", To: "ZZZ"}
	got := econ.FlownCountries(s, &b.World)
	if len(got) != 2 || got[0] != "FR" || got[1] != "GB" {
		t.Errorf("flown = %v", got)
	}
}
