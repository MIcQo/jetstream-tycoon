package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// CanFly accepts exact limits and rejects one past them.
func TestCanFlyBoundaries(t *testing.T) {
	s, b := world(t)
	c := &b.Content // level 2: max tier 2; level 3: max tier 3
	w := &content.World{Airports: []content.Airport{
		{IATA: "AAA", BaseLevel: 2, RunwayFt: 5500},
		{IATA: "BBB", BaseLevel: 2, RunwayFt: 5500},
	}}
	m := content.PlaneModel{Tier: 2, MinAirportLevel: 2, MinRunwayFt: 5500, RangeKm: 1000}
	r := &state.Route{From: "AAA", To: "BBB", Km: 1000}
	if err := command.CanFly(s, c, w, m, r); err != nil {
		t.Fatalf("exact limits: %v", err)
	}
	r.Km = 1001
	if err := command.CanFly(s, c, w, m, r); !errors.Is(err, command.ErrOutOfRange) {
		t.Errorf("1 km too far: %v", err)
	}
	r.Km = 1000
	for i := range w.Airports { // either end
		w.Airports[i].RunwayFt = 5499
		if err := command.CanFly(s, c, w, m, r); !errors.Is(err, command.ErrRunwayTooShort) {
			t.Errorf("end %d runway 1 ft short: %v", i, err)
		}
		w.Airports[i].RunwayFt = 5500
		w.Airports[i].BaseLevel = 1 // below the model's minimum level
		if err := command.CanFly(s, c, w, m, r); !errors.Is(err, command.ErrAirportTooSmall) {
			t.Errorf("end %d level too low: %v", i, err)
		}
		w.Airports[i].BaseLevel = 2
	}
	m.Tier, m.MinAirportLevel = 3, 1 // tier above what level 2 allows
	if err := command.CanFly(s, c, w, m, r); !errors.Is(err, command.ErrAirportTooSmall) {
		t.Errorf("tier too high: %v", err)
	}
}

// Purchases are allowed with exactly the price in cash and refused one cent short.
func TestExactCashBoundaries(t *testing.T) {
	s, b := world(t)
	p := s.Player()
	fr, _ := b.World.Country("FR")
	up := econ.LandingRightsUpfront(&b.Content, fr, 3)
	total := up + econ.LandingRightsYearly(&b.Content, up)
	p.CashCents = total - 1
	if err := run(s, b, state.PlayerID, command.LeaseLandingRights{Airport: "CDG"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("lease 1 cent short: %v", err)
	}
	p.CashCents = total
	if err := run(s, b, state.PlayerID, command.LeaseLandingRights{Airport: "CDG"}); err != nil || p.CashCents != 0 {
		t.Errorf("lease with exact cash: %v, left %d", err, p.CashCents)
	}

	s.Countries["AI"] = &state.Country{ISO2: "AI", OwnerID: state.PlayerID}
	s.Airports["AXA"] = &state.Airport{IATA: "AXA", Level: 2, Active: true}
	next := b.Content.AirportLevels[2].UpgradeCostCents // level 2 → 3
	p.CashCents = next - 1
	if err := run(s, b, state.PlayerID, command.UpgradeAirport{Airport: "AXA"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("upgrade 1 cent short: %v", err)
	}
	p.CashCents = next
	if err := run(s, b, state.PlayerID, command.UpgradeAirport{Airport: "AXA"}); err != nil || p.CashCents != 0 || s.Airports["AXA"].Level != 3 {
		t.Errorf("upgrade with exact cash: %v, left %d", err, p.CashCents)
	}
}

// A route exactly MinRouteKm long is allowed; one km shorter is not.
func TestMinRouteBoundary(t *testing.T) {
	s, b := world(t)
	lon100 := 100 / 111.19508 // degrees of longitude at the equator for 100 km
	w := content.World{
		Countries: []content.Country{{ISO2: "AA"}},
		Airports: []content.Airport{
			{IATA: "AAA", ISO2: "AA", BaseLevel: 3},
			{IATA: "BBB", ISO2: "AA", BaseLevel: 3, Lon: lon100},
			{IATA: "CCC", ISO2: "AA", BaseLevel: 3, Lon: lon100 - 0.009},
		},
	}
	b.World = w
	s.Countries["AA"] = &state.Country{ISO2: "AA", OwnerID: state.PlayerID}
	for _, iata := range []string{"AAA", "BBB", "CCC"} {
		s.Airports[iata] = &state.Airport{IATA: iata, Level: 3, Active: true}
	}
	if km := econ.RouteKm(w.Airports[0], w.Airports[1]); km != 100 {
		t.Fatalf("setup: %d km", km)
	}
	if err := run(s, b, state.PlayerID, command.OpenRoute{From: "AAA", To: "BBB"}); err != nil {
		t.Errorf("100 km: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.OpenRoute{From: "AAA", To: "CCC"}); !errors.Is(err, command.ErrRouteTooShort) {
		t.Errorf("99 km: %v", err)
	}
}
