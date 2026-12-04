package leases_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/leases"
)

func TestRenewOrExpire(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Airlines[state.PlayerID] = &state.Airline{ID: state.PlayerID, CashCents: 1_000, Status: state.StatusOK}
	s.Airlines["A1"] = &state.Airline{ID: "A1", CashCents: 10, Status: state.StatusOK}
	s.Airports["CDG"] = &state.Airport{IATA: "CDG", Level: 4}
	add := func(a state.AirlineID, iata string, expires int64) {
		s.LandingRights[state.LandingRightKey(a, iata)] = &state.LandingRight{AirlineID: a, IATA: iata, YearlyLeaseCents: 600, ExpiresTick: expires, DeparturesCap: 1}
	}
	add(state.PlayerID, "CDG", 24) // renewed: enough cash
	add(state.PlayerID, "JFK", 24) // expires: only 400 left after CDG
	add(state.PlayerID, "LHR", 48) // not due yet
	add("A1", "CDG", 24)           // AI without cash: expires silently

	e := engine.New(s, &b, leases.System{})
	out := e.Advance(24)

	cdg := s.LandingRights[state.LandingRightKey(state.PlayerID, "CDG")]
	if cdg == nil || cdg.ExpiresTick != 24+state.TicksPerYear || cdg.DeparturesCap != b.Content.AirportLevels[3].LeasedDeparturesCap {
		t.Errorf("CDG lease = %+v", cdg)
	}
	if p := s.Player(); p.CashCents != 400 || p.Today[state.CatLeases] != -600 {
		t.Errorf("player cash %d ledger %v", p.CashCents, p.Today)
	}
	if _, ok := s.LandingRights[state.LandingRightKey(state.PlayerID, "JFK")]; ok {
		t.Error("JFK lease should have expired")
	}
	if _, ok := s.LandingRights[state.LandingRightKey(state.PlayerID, "LHR")]; !ok {
		t.Error("LHR lease ended early")
	}
	if _, ok := s.LandingRights[state.LandingRightKey("A1", "CDG")]; ok {
		t.Error("A1 lease should have expired")
	}
	keys := []string{}
	for _, n := range out.Notifications {
		keys = append(keys, n.Key+":"+n.Params["airport"]+":"+n.Params["costCents"])
	}
	want := []string{"notifications.lease.renewed:CDG:600", "notifications.lease.expired:JFK:600"}
	if len(keys) != 2 || keys[0] != want[0] || keys[1] != want[1] {
		t.Errorf("notifications = %v", keys)
	}

	// A bankrupt airline's lease ends even with cash.
	s.Airlines[state.PlayerID].Status = state.StatusBankrupt
	s.Airlines[state.PlayerID].CashCents = 1_000_000
	cdg.ExpiresTick = 48
	e.Advance(24)
	if len(s.LandingRights) != 0 {
		t.Errorf("leases left: %v", s.LandingRights)
	}
	if (leases.System{}).Name() != "leases" {
		t.Error("name")
	}
}
