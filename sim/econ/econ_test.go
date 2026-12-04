package econ_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestCountryPrice(t *testing.T) {
	c := content.Country{Stats: content.CountryStats{PriceBase: 1234.4}}
	if got := econ.CountryPrice(c, content.CountryBalance{PriceK: 10}); got != 12344 {
		t.Errorf("price = %d", got)
	}
}

func TestLandingRightsPrices(t *testing.T) {
	c := &content.Content{AirportLevels: make([]content.AirportLevel, 5)}
	for i := range c.AirportLevels {
		c.AirportLevels[i].ActivateCostCents = 100
	}
	c.Balance.Countries.PriceK = 1
	c.Balance.Leases = content.LeaseBalance{UpfrontShareMin: 0.05, UpfrontShareMax: 0.15, YearlyLeaseShare: 0.3}
	country := content.Country{Stats: content.CountryStats{PriceBase: 1_000_000}}
	for level, want := range map[int]int64{1: 50_000, 3: 100_000, 5: 150_000} {
		if got := econ.LandingRightsUpfront(c, country, level); got != want {
			t.Errorf("level %d upfront = %d, want %d", level, got, want)
		}
	}
	if got := econ.LandingRightsYearly(c, 100_000); got != 30_000 {
		t.Errorf("yearly = %d", got)
	}
	// Never below the activation cost.
	if got := econ.LandingRightsUpfront(c, content.Country{}, 2); got != 100 {
		t.Errorf("free country upfront = %d", got)
	}
	one := &content.Content{AirportLevels: c.AirportLevels[:1], Balance: c.Balance}
	if got := econ.LandingRightsUpfront(one, country, 1); got != 50_000 {
		t.Errorf("single level = %d", got)
	}
}

func TestStartCash(t *testing.T) {
	w := &content.World{Countries: []content.Country{
		{ISO2: "AA", Stats: content.CountryStats{PriceBase: 400}},
		{ISO2: "BB", Stats: content.CountryStats{PriceBase: 100}},
		{ISO2: "ZZ", Stats: content.CountryStats{PriceBase: 0}},
	}}
	b := content.CountryBalance{PriceK: 1, StartCashCents: 1000, StartCashMinCents: 500, StartCashMaxCents: 5000, StartCashExponent: 0.5}
	if got := econ.StartCash(w, w.Countries[1], b); got != 2000 { // 1000 · 4^0.5
		t.Errorf("BB = %d", got)
	}
	if got := econ.StartCash(w, w.Countries[0], b); got != 1000 {
		t.Errorf("AA = %d", got)
	}
	if got := econ.StartCash(w, w.Countries[2], b); got != 5000 {
		t.Errorf("priceless = %d", got)
	}
	b.StartCashCents = 100
	if got := econ.StartCash(w, w.Countries[0], b); got != 500 {
		t.Errorf("min clamp = %d", got)
	}
}

func TestAirportHelpers(t *testing.T) {
	s := state.New(1)
	ap := content.Airport{IATA: "AAA", ISO2: "AA", BaseLevel: 2}
	if econ.AirportLevel(s, ap) != 2 || econ.AirportActive(s, "AAA") || econ.CountryOwner(s, "AA") != "" {
		t.Error("untouched airport")
	}
	s.Airports["AAA"] = &state.Airport{IATA: "AAA", Level: 1}
	if econ.AirportLevel(s, ap) != 1 {
		t.Error("state level 1 must win over the base level")
	}
	s.Airports["AAA"].Level = 0
	if econ.AirportLevel(s, ap) != 2 {
		t.Error("level 0 falls back to the base level")
	}
	// Access: owner with an active airport, or unexpired rights.
	s.Countries["AA"] = &state.Country{ISO2: "AA", OwnerID: "P"}
	if econ.HasAccess(s, "P", ap) {
		t.Error("owner without an active airport")
	}
	s.Airports["AAA"].Active = true
	if !econ.HasAccess(s, "P", ap) || econ.HasAccess(s, "A1", ap) {
		t.Error("owner access")
	}
	s.LandingRights[state.LandingRightKey("A1", "AAA")] = &state.LandingRight{ExpiresTick: 10}
	s.Tick = 9
	if !econ.HasAccess(s, "A1", ap) {
		t.Error("lessee before expiry")
	}
	s.Tick = 10
	if econ.HasAccess(s, "A1", ap) {
		t.Error("lessee at expiry")
	}
	// An owner never uses landing rights at home.
	s.LandingRights[state.LandingRightKey("P", "AAA")] = &state.LandingRight{ExpiresTick: 100}
	s.Airports["AAA"].Active = false
	if econ.HasAccess(s, "P", ap) {
		t.Error("owner access through rights")
	}
}

func TestRouteKmAndResale(t *testing.T) {
	a := content.Airport{Lat: 0, Lon: 0}
	b := content.Airport{Lat: 0, Lon: 1} // 111.195 km
	if got := econ.RouteKm(a, b); got != 111 {
		t.Errorf("km = %d", got)
	}
	c := content.Airport{Lat: 0, Lon: 1.0045} // 111.695 km rounds up
	if got := econ.RouteKm(a, c); got != 112 {
		t.Errorf("km = %d", got)
	}
	m := content.PlaneModel{PriceCents: 1000_00}
	for _, tc := range []struct {
		p    state.Plane
		want int64
	}{
		{state.Plane{Level: 1, DepFactor: 1, Condition: 1}, 1000_00},
		{state.Plane{Level: 3, DepFactor: 0.5, Condition: 0.8}, 480_00}, // 1000 · 1.2 · 0.5 · 0.8
		{state.Plane{Level: 2, DepFactor: 0.25, Condition: 1}, 275_00},
	} {
		if got := econ.PlaneResale(m, &tc.p); got != tc.want {
			t.Errorf("resale %+v = %d, want %d", tc.p, got, tc.want)
		}
	}
}

func TestFlightHelpers(t *testing.T) {
	m := content.PlaneModel{SpeedKmh: 500, Reliability: 0.9, Levels: []content.PlaneLevel{
		{Reliability: 0.01, Efficiency: 0.03}, {Reliability: 0.02, Efficiency: 0.04},
	}}
	for km, want := range map[int]int{0: 1, 400: 1, 500: 1, 501: 2, 1000: 2, 1001: 3} {
		if got := econ.FlightTicks(m, km); got != want {
			t.Errorf("%d km = %d ticks, want %d", km, got, want)
		}
	}
	if econ.FlightTicks(content.PlaneModel{}, 100) != 1 {
		t.Error("zero speed")
	}
	for level, want := range map[int][2]float64{1: {0.9, 0}, 2: {0.91, 0.03}, 3: {0.93, 0.07}, 9: {0.93, 0.07}} {
		if r, e := econ.PlaneReliability(m, level), econ.PlaneEfficiency(m, level); math.Abs(r-want[0]) > 1e-12 || math.Abs(e-want[1]) > 1e-12 {
			t.Errorf("level %d: %v %v", level, r, e)
		}
	}
	if econ.Seats(&state.Plane{SeatsEco: 40, SeatsBiz: 5}) != 45 {
		t.Error("seats")
	}
}

func TestSchedule(t *testing.T) {
	m := content.PlaneModel{SpeedKmh: 500}
	r := &state.Route{From: "AAA", To: "BBB", Km: 900} // 2-tick legs + 1 turnaround = every 3 ticks
	legs := econ.Schedule(&state.Plane{State: state.PlaneIdle}, r, m, 1, 24, 32)
	want := []econ.Leg{{24, true}, {27, false}, {30, true}}
	if len(legs) != len(want) {
		t.Fatalf("legs = %v", legs)
	}
	for i := range want {
		if legs[i] != want[i] {
			t.Errorf("leg %d = %v, want %v", i, legs[i], want[i])
		}
	}
	// In the air until tick 26, landing at AAA: first leg out at 26.
	flying := &state.Plane{State: state.PlaneFlying, FlightTo: "AAA", BusyUntil: 26}
	if l := econ.Schedule(flying, r, m, 1, 24, 32); l[0] != (econ.Leg{Tick: 26, Out: true}) || len(l) != 3 {
		t.Errorf("flying plane: %v", l)
	}
	// Grounded until tick 30 (e.g. a cancelled slot), standing at BBB.
	grounded := &state.Plane{State: state.PlaneIdle, At: "BBB", BusyUntil: 30}
	if l := econ.Schedule(grounded, r, m, 1, 24, 32); len(l) != 1 || l[0] != (econ.Leg{Tick: 30, Out: false}) {
		t.Errorf("grounded plane: %v", l)
	}
	if l := econ.Schedule(&state.Plane{BusyUntil: 40}, r, m, 1, 24, 32); len(l) != 0 {
		t.Errorf("busy all day: %v", l)
	}
}

func TestNetWorthAndIdle(t *testing.T) {
	c := &content.Content{Planes: []content.PlaneModel{{ID: "m", PriceCents: 1000_00}}}
	c.Balance.Countries.PriceK = 1
	w := &content.World{
		Countries: []content.Country{{ISO2: "AA", Stats: content.CountryStats{PriceBase: 500_00}}, {ISO2: "BB", Stats: content.CountryStats{PriceBase: 1}}},
		Airports:  []content.Airport{{IATA: "AAA", ISO2: "AA"}, {IATA: "BBB", ISO2: "BB"}},
	}
	s := state.New(1)
	s.Airlines["P"] = &state.Airline{ID: "P", CashCents: 100_00}
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: "P", ModelID: "m", Level: 1, DepFactor: 0.5, Condition: 1}
	s.Planes["pl2"] = &state.Plane{ID: "pl2", AirlineID: "A1", ModelID: "m", Level: 1, DepFactor: 1, Condition: 1}
	s.Planes["pl3"] = &state.Plane{ID: "pl3", AirlineID: "P", ModelID: "gone"}
	s.Countries["AA"] = &state.Country{ISO2: "AA", OwnerID: "P"}
	s.Countries["BB"] = &state.Country{ISO2: "BB", OwnerID: "A1"}
	s.Countries["ZZ"] = &state.Country{ISO2: "ZZ", OwnerID: "P"} // not in content
	s.Airports["AAA"] = &state.Airport{IATA: "AAA", InvestedCents: 300_00}
	s.Airports["BBB"] = &state.Airport{IATA: "BBB", InvestedCents: 999_00}
	s.Loans["ln1"] = &state.Loan{ID: "ln1", AirlineID: "P", BalanceCents: 50_00}
	s.Loans["ln2"] = &state.Loan{ID: "ln2", AirlineID: "A1", BalanceCents: 7_00}
	// 100 + 500 (plane) + 400 (0.8 · country) + 150 (half of upgrades) − 50 (loan)
	if got := econ.NetWorth(s, c, w, "P"); got != 1100_00 {
		t.Errorf("net worth = %d", got)
	}
	if econ.NetWorth(s, c, w, "X") != 0 {
		t.Error("unknown airline")
	}

	s.Tick = 7 * 24
	if econ.CountryIdle(s, w, "AA", 7) {
		t.Error("idle within the purchase grace period")
	}
	s.Tick = 7*24 + 1
	if !econ.CountryIdle(s, w, "AA", 7) {
		t.Error("not idle after the grace period with no departures")
	}
	s.Airports["AAA"].OwnerDepartedTick = 1
	if econ.CountryIdle(s, w, "AA", 7) {
		t.Error("idle with a departure exactly 7 days ago")
	}
	s.Airports["BBB"].OwnerDepartedTick = s.Tick // another country's airport doesn't count
	s.Tick++
	if !econ.CountryIdle(s, w, "AA", 7) {
		t.Error("not idle after the window")
	}
	if econ.CountryIdle(s, w, "CC", 7) {
		t.Error("an unowned country is never idle")
	}
	s.Countries["DD"] = &state.Country{ISO2: "DD"}
	if econ.CountryIdle(s, w, "DD", 7) {
		t.Error("a country without owner is never idle")
	}
}

func TestPlaneUpkeep(t *testing.T) {
	m := content.PlaneModel{UpkeepDayCents: 1000_00, MaxAgeDays: 100}
	if got := econ.PlaneUpkeep(m, &state.Plane{AgeDays: 50, Condition: 0.5}); math.Abs(got-1000_00*1.5*1.5) > 1e-9 {
		t.Errorf("upkeep = %v", got)
	}
	if got := econ.PlaneUpkeep(content.PlaneModel{UpkeepDayCents: 10}, &state.Plane{Condition: 1}); got != 10 {
		t.Errorf("max age 0 = %v", got)
	}
}
