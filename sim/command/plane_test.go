package command_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// route adds a route of the airline between two airports, with its real distance.
func route(s *state.State, b *bundle.Bundle, id state.ID, airline state.AirlineID, from, to string) *state.Route {
	a, _ := b.World.Airport(from)
	z, _ := b.World.Airport(to)
	r := &state.Route{ID: id, AirlineID: airline, From: from, To: to, Km: econ.RouteKm(a, z)}
	s.Routes[id] = r
	return r
}

func TestBuyAndSellPlane(t *testing.T) {
	s, b := world(t)
	m, _ := b.Content.Plane("swift_90")
	cash := s.Player().CashCents
	if err := run(s, b, state.PlayerID, command.BuyPlane{Model: "swift_90"}); err != nil {
		t.Fatal(err)
	}
	p := s.Planes["pl1"]
	if p == nil || p.AirlineID != state.PlayerID || p.ModelID != "swift_90" || p.Level != 1 || p.Condition != 1 ||
		p.DepFactor != 1 || p.SeatsEco != m.SeatUnits || p.SeatsBiz != 0 || p.State != state.PlaneIdle || p.RouteID != "" {
		t.Fatalf("plane = %+v", p)
	}
	if s.Player().CashCents != cash-m.PriceCents || s.Player().Today[state.CatInvest] != -m.PriceCents {
		t.Errorf("cash after buying: %d", s.Player().CashCents)
	}
	// Worn and depreciated: sells for price · depFactor · condition.
	p.DepFactor, p.Condition = 0.5, 0.8
	r := route(s, b, "rt1", state.PlayerID, "LHR", "CDG")
	r.PlaneIDs = []state.ID{"pl1"}
	p.RouteID = "rt1"
	if err := run(s, b, state.PlayerID, command.SellPlane{Plane: "pl1"}); err != nil {
		t.Fatal(err)
	}
	if len(s.Planes) != 0 || len(r.PlaneIDs) != 0 || s.Player().CashCents != cash-m.PriceCents+m.PriceCents*4/10 {
		t.Errorf("after selling: planes %v route %v cash %d", s.Planes, r.PlaneIDs, s.Player().CashCents)
	}
	if err := run(s, b, state.PlayerID, command.BuyPlane{Model: "concorde"}); !errors.Is(err, command.ErrUnknownModel) {
		t.Errorf("unknown model: %v", err)
	}
	s.Player().CashCents = m.PriceCents - 1
	if err := run(s, b, state.PlayerID, command.BuyPlane{Model: "swift_90"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("short of cash: %v", err)
	}
}

func TestPlaneResaleLevelBonus(t *testing.T) {
	b, _ := bundle.Load()
	sk, _ := b.Content.Plane("skylark_50")
	p := &state.Plane{Level: 3, DepFactor: 1, Condition: 1}
	if got, want := econ.PlaneResale(sk, p), sk.PriceCents*12/10; got != want {
		t.Errorf("level-3 resale = %d, want %d", got, want)
	}
}

func TestAssignPlane(t *testing.T) {
	s, b := world(t)
	add := func(id state.ID, model string, airline state.AirlineID) *state.Plane {
		p := &state.Plane{ID: id, AirlineID: airline, ModelID: model, Level: 1, Condition: 1, DepFactor: 1, State: state.PlaneIdle}
		s.Planes[id] = p
		return p
	}
	sky := add("pl1", "skylark_50", state.PlayerID)
	add("pl2", "skylark_50", state.PlayerID)
	add("pl3", "meridian_180", state.PlayerID)
	add("pl4", "swift_90", state.PlayerID)
	add("pl9", "skylark_50", "A1")
	short := route(s, b, "rt1", state.PlayerID, "LHR", "CDG")
	other := route(s, b, "rt2", state.PlayerID, "CDG", "BOD")
	route(s, b, "rt3", state.PlayerID, "LHR", "JFK")
	route(s, b, "rt4", state.PlayerID, "LHR", "JER")
	route(s, b, "rt5", state.PlayerID, "LHR", "FLR")
	route(s, b, "rt9", "A1", "LHR", "CDG")

	for _, id := range []state.ID{"pl2", "pl1"} {
		if err := run(s, b, state.PlayerID, command.AssignPlane{Plane: id, Route: "rt1"}); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(short.PlaneIDs, []state.ID{"pl1", "pl2"}) || sky.RouteID != "rt1" {
		t.Fatalf("route planes %v, plane route %s", short.PlaneIDs, sky.RouteID)
	}
	// Moving a plane takes it off its old route.
	if err := run(s, b, state.PlayerID, command.AssignPlane{Plane: "pl1", Route: "rt2"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(short.PlaneIDs, []state.ID{"pl2"}) || !reflect.DeepEqual(other.PlaneIDs, []state.ID{"pl1"}) {
		t.Errorf("after move: %v %v", short.PlaneIDs, other.PlaneIDs)
	}

	cases := []struct {
		name  string
		plane state.ID
		route state.ID
		want  error
	}{
		{"same route", "pl1", "rt2", command.ErrAlreadyOnRoute},
		{"beyond range", "pl2", "rt3", command.ErrOutOfRange},
		{"tier too high for a level-2 airport", "pl3", "rt4", command.ErrAirportTooSmall},
		{"runway too short", "pl4", "rt5", command.ErrRunwayTooShort},
		{"someone else's plane", "pl9", "rt1", command.ErrUnknownPlane},
		{"someone else's route", "pl2", "rt9", command.ErrUnknownRoute},
		{"no such route", "pl2", "rt0", command.ErrUnknownRoute},
		{"no such plane", "pl0", "rt1", command.ErrUnknownPlane},
	}
	for _, tc := range cases {
		if err := run(s, b, state.PlayerID, command.AssignPlane{Plane: tc.plane, Route: tc.route}); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	sky.State = state.PlaneFlying
	if err := run(s, b, state.PlayerID, command.AssignPlane{Plane: "pl1", Route: "rt1"}); !errors.Is(err, command.ErrPlaneBusy) {
		t.Errorf("flying plane: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.SellPlane{Plane: "pl1"}); !errors.Is(err, command.ErrPlaneBusy) {
		t.Errorf("selling a flying plane: %v", err)
	}
	sky.State = state.PlaneIdle

	if err := run(s, b, state.PlayerID, command.UnassignPlane{Plane: "pl1"}); err != nil || sky.RouteID != "" || len(other.PlaneIDs) != 0 {
		t.Errorf("unassign: %v %+v %v", err, sky, other.PlaneIDs)
	}
	if err := run(s, b, state.PlayerID, command.UnassignPlane{Plane: "pl1"}); !errors.Is(err, command.ErrPlaneUnassigned) {
		t.Errorf("unassign twice: %v", err)
	}
	s.Player().Status = state.StatusLiquidation
	if err := run(s, b, state.PlayerID, command.UnassignPlane{Plane: "pl2"}); !errors.Is(err, command.ErrAirlineInactive) {
		t.Errorf("liquidation: %v", err)
	}
}

func TestCanFlyUnknownAirportAndModel(t *testing.T) {
	s, b := world(t)
	sk, _ := b.Content.Plane("skylark_50")
	r := &state.Route{From: "LHR", To: "ZZZ", Km: 10}
	if err := command.CanFly(s, &b.Content, &b.World, sk, r); !errors.Is(err, command.ErrUnknownAirport) {
		t.Errorf("unknown airport: %v", err)
	}
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: state.PlayerID, ModelID: "gone", State: state.PlaneIdle}
	route(s, b, "rt1", state.PlayerID, "LHR", "CDG")
	if err := run(s, b, state.PlayerID, command.AssignPlane{Plane: "pl1", Route: "rt1"}); !errors.Is(err, command.ErrUnknownModel) {
		t.Errorf("model removed from content: %v", err)
	}
	for _, c := range []command.Command{command.BuyPlane{}, command.SellPlane{}, command.AssignPlane{}, command.UnassignPlane{}} {
		if c.Type() == "" {
			t.Error("empty type")
		}
	}
}

func TestUsedMarket(t *testing.T) {
	s, b := world(t)
	m, _ := b.Content.Plane("skylark_50")
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: state.PlayerID, ModelID: m.ID, Level: 1, AgeDays: 400, Condition: 0.8, DepFactor: 0.9, SeatsEco: m.SeatUnits, State: state.PlaneIdle}
	resale := econ.PlaneResale(m, s.Planes["pl1"])
	if err := run(s, b, state.PlayerID, command.SellPlane{Plane: "pl1"}); err != nil {
		t.Fatal(err)
	}
	offers := s.UsedMarket.Offers
	if len(offers) != 1 || offers[0].ID != "spl1" || offers[0].AgeDays != 400 || offers[0].PriceCents <= resale {
		t.Fatalf("sold plane on the market: %+v (resale %d)", offers, resale)
	}
	if err := run(s, b, state.PlayerID, command.BuyUsedPlane{Offer: "nope"}); !errors.Is(err, command.ErrUnknownOffer) {
		t.Errorf("unknown offer: %v", err)
	}
	s.Airlines["A1"].CashCents = offers[0].PriceCents - 1
	if err := run(s, b, "A1", command.BuyUsedPlane{Offer: "spl1"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("short of cash: %v", err)
	}
	s.Airlines["A1"].CashCents = offers[0].PriceCents
	if err := run(s, b, "A1", command.BuyUsedPlane{Offer: "spl1"}); err != nil {
		t.Fatal(err)
	}
	var got *state.Plane
	for _, p := range s.Planes {
		got = p
	}
	if len(s.UsedMarket.Offers) != 0 || s.Airlines["A1"].CashCents != 0 || got == nil || got.AirlineID != "A1" ||
		got.AgeDays != 400 || got.Condition != 0.8 || got.DepFactor != 0.9 || got.SeatsEco != m.SeatUnits {
		t.Errorf("bought: %+v, market %+v", got, s.UsedMarket.Offers)
	}
	// The list keeps at most maxOffers, dropping the oldest.
	max := b.Content.Balance.UsedMarket.MaxOffers
	for i := range max + 2 {
		id := state.ID("x" + string(rune('a'+i)))
		s.Planes[id] = &state.Plane{ID: id, AirlineID: state.PlayerID, ModelID: m.ID, Level: 1, Condition: 1, DepFactor: 1, State: state.PlaneIdle}
		if err := run(s, b, state.PlayerID, command.SellPlane{Plane: id}); err != nil {
			t.Fatal(err)
		}
	}
	if o := s.UsedMarket.Offers; len(o) != max || o[0].ID != "sxc" {
		t.Errorf("capped list: %d offers, first %s", len(o), o[0].ID)
	}
	if (command.BuyUsedPlane{}).Type() != "buyUsedPlane" {
		t.Error("type name")
	}
}
