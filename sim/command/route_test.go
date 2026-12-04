package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// network gives the player France with CDG and BOD open, and landing rights at LHR.
func network(t *testing.T) (*state.State, func(command.Command) error) {
	s, b := world(t)
	s.Countries["FR"] = &state.Country{ISO2: "FR", OwnerID: state.PlayerID}
	s.Airports["CDG"] = &state.Airport{IATA: "CDG", Level: 3, Active: true}
	s.Airports["BOD"] = &state.Airport{IATA: "BOD", Level: 3, Active: true}
	s.LandingRights[state.LandingRightKey(state.PlayerID, "LHR")] = &state.LandingRight{AirlineID: state.PlayerID, IATA: "LHR", ExpiresTick: 1 << 40}
	return s, func(c command.Command) error { return run(s, b, state.PlayerID, c) }
}

func TestOpenRoute(t *testing.T) {
	s, do := network(t)
	_, b := world(t)
	s.Tick = 7
	if err := do(command.OpenRoute{From: "CDG", To: "LHR"}); err != nil {
		t.Fatal(err)
	}
	r := s.Routes["rt1"]
	cdg, _ := econ.EndOf(&b.World, "CDG")
	lhr, _ := econ.EndOf(&b.World, "LHR")
	km := econ.RouteKm(cdg.Airport, lhr.Airport)
	ref := econ.RefPrice(&b.Content, km, econ.WealthAvg(cdg, lhr))
	if r == nil || r.AirlineID != state.PlayerID || r.Km != km || r.PriceEcoCents != ref || r.OpenedTick != 7 ||
		r.PriceBizCents != ref*35/10 || r.PlaneIDs == nil {
		t.Fatalf("route = %+v (ref %d)", r, ref)
	}
	if m := s.Markets["CDG-LHR"]; m == nil || m.LastShares == nil {
		t.Errorf("market = %+v", m)
	}
	// Either direction is the same market.
	if err := do(command.OpenRoute{From: "LHR", To: "CDG"}); !errors.Is(err, command.ErrRouteExists) {
		t.Errorf("duplicate: %v", err)
	}
	// An explicit price within range.
	if err := do(command.OpenRoute{From: "BOD", To: "LHR", PriceCents: ref}); err != nil || s.Routes["rt2"].PriceEcoCents != ref {
		t.Errorf("priced route: %v", err)
	}
}

func TestOpenRouteRejects(t *testing.T) {
	s, do := network(t)
	cases := []struct {
		name string
		cmd  command.OpenRoute
		want error
	}{
		{"unknown airport", command.OpenRoute{From: "CDG", To: "ZZZ"}, command.ErrUnknownAirport},
		{"same airport", command.OpenRoute{From: "CDG", To: "CDG"}, command.ErrSameAirport},
		{"too short", command.OpenRoute{From: "CDG", To: "ORY"}, command.ErrRouteTooShort},
		{"no access at JFK", command.OpenRoute{From: "CDG", To: "JFK"}, command.ErrNoAccess},
		{"inactive own airport", command.OpenRoute{From: "NCE", To: "LHR"}, command.ErrNoAccess},
		{"price far too low", command.OpenRoute{From: "CDG", To: "BOD", PriceCents: 1}, command.ErrPriceOutOfRange},
		{"price far too high", command.OpenRoute{From: "CDG", To: "BOD", PriceCents: 1_000_000_00}, command.ErrPriceOutOfRange},
		{"negative price", command.OpenRoute{From: "CDG", To: "BOD", PriceCents: -5}, command.ErrPriceOutOfRange},
	}
	for _, tc := range cases {
		if err := do(tc.cmd); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	// Expired landing rights give no access.
	s.LandingRights[state.LandingRightKey(state.PlayerID, "LHR")].ExpiresTick = 0
	if err := do(command.OpenRoute{From: "CDG", To: "LHR"}); !errors.Is(err, command.ErrNoAccess) {
		t.Errorf("expired rights: %v", err)
	}
}

func TestRouteSlots(t *testing.T) {
	s, do := network(t)
	_, b := world(t)
	// A level-1 airport has 3 slots: fill them from BOD.
	s.Airports["BOD"].Level = 1
	for i, to := range []string{"CDG", "NCE", "MRS"} {
		s.Airports[to] = &state.Airport{IATA: to, Level: 3, Active: true}
		if err := do(command.OpenRoute{From: "BOD", To: to}); err != nil {
			t.Fatalf("route %d: %v", i, err)
		}
	}
	if b.Content.AirportLevels[0].RouteSlots != 3 {
		t.Fatal("test assumes 3 slots at level 1")
	}
	s.Airports["LYS"] = &state.Airport{IATA: "LYS", Level: 3, Active: true}
	if err := do(command.OpenRoute{From: "LYS", To: "BOD"}); !errors.Is(err, command.ErrNoRouteSlot) {
		t.Errorf("fourth route at a level-1 airport: %v", err)
	}
	// Another airline's routes don't use the player's slots.
	s.Routes["rt9"] = &state.Route{ID: "rt9", AirlineID: "A1", From: "BOD", To: "LYS"}
	s.Airports["BOD"].Level = 2
	if err := do(command.OpenRoute{From: "LYS", To: "BOD"}); err != nil {
		t.Errorf("after upgrade: %v", err)
	}
}

func TestCloseRouteAndSetPrice(t *testing.T) {
	s, do := network(t)
	_ = do(command.OpenRoute{From: "CDG", To: "LHR"})
	_ = do(command.OpenRoute{From: "BOD", To: "LHR"})
	s.Routes["rt9"] = &state.Route{ID: "rt9", AirlineID: "A1", From: "LHR", To: "CDG"}
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: state.PlayerID, RouteID: "rt1", State: state.PlaneFlying}
	s.Routes["rt1"].PlaneIDs = []state.ID{"pl1"}

	ref, refBiz := s.Routes["rt1"].PriceEcoCents, s.Routes["rt1"].PriceBizCents
	if refBiz < ref*34/10 || refBiz > ref*36/10 {
		t.Errorf("business reference fare %d for economy %d", refBiz, ref)
	}
	// One class at a time: the other keeps its fare.
	if err := do(command.SetPrice{Route: "rt1", PriceCents: ref * 2}); err != nil || s.Routes["rt1"].PriceEcoCents != ref*2 || s.Routes["rt1"].PriceBizCents != refBiz {
		t.Errorf("set economy price: %v %+v", err, s.Routes["rt1"])
	}
	if err := do(command.SetPrice{Route: "rt1", PriceBizCents: refBiz / 2}); err != nil || s.Routes["rt1"].PriceEcoCents != ref*2 || s.Routes["rt1"].PriceBizCents != refBiz/2 {
		t.Errorf("set business price: %v %+v", err, s.Routes["rt1"])
	}
	for _, bad := range []command.SetPrice{{Route: "rt1"}, {Route: "rt1", PriceBizCents: refBiz * 11}, {Route: "rt1", PriceBizCents: 1}} {
		if err := do(bad); !errors.Is(err, command.ErrPriceOutOfRange) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if err := do(command.OpenRoute{From: "CDG", To: "BOD", PriceBizCents: 1}); !errors.Is(err, command.ErrPriceOutOfRange) {
		t.Errorf("open with a bad business fare: %v", err)
	}
	if err := do(command.SetPrice{Route: "rt1", PriceCents: ref * 11}); !errors.Is(err, command.ErrPriceOutOfRange) {
		t.Errorf("price ×11: %v", err)
	}
	if err := do(command.SetPrice{Route: "rt9", PriceCents: ref}); !errors.Is(err, command.ErrUnknownRoute) {
		t.Errorf("someone else's route: %v", err)
	}

	// Ending landing rights is blocked while routes use the airport.
	if err := do(command.EndLandingRights{Airport: "LHR"}); !errors.Is(err, command.ErrRouteUsesIt) {
		t.Errorf("end rights in use: %v", err)
	}

	// Closing keeps the market while A1 still flies it; the flying plane is unassigned.
	if err := do(command.CloseRoute{Route: "rt1"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Routes["rt1"]; ok || s.Planes["pl1"].RouteID != "" || s.Planes["pl1"].State != state.PlaneFlying {
		t.Errorf("after close: %+v", s.Planes["pl1"])
	}
	if s.Markets["CDG-LHR"] == nil {
		t.Error("market removed while A1 flies it")
	}
	_ = do(command.CloseRoute{Route: "rt2"})
	if _, ok := s.Markets["BOD-LHR"]; ok {
		t.Error("market kept with no routes")
	}
	if err := do(command.CloseRoute{Route: "rt2"}); !errors.Is(err, command.ErrUnknownRoute) {
		t.Errorf("close twice: %v", err)
	}
	if err := do(command.EndLandingRights{Airport: "LHR"}); err != nil {
		t.Errorf("end rights after closing: %v", err)
	}
	for _, c := range []command.Command{command.OpenRoute{}, command.CloseRoute{}, command.SetPrice{}} {
		if c.Type() == "" {
			t.Error("empty type")
		}
	}
	s.Player().Status = state.StatusBankrupt
	if err := do(command.OpenRoute{From: "CDG", To: "BOD"}); !errors.Is(err, command.ErrAirlineInactive) {
		t.Errorf("bankrupt: %v", err)
	}
}
