package finance_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/finance"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// world: the player owns GB with hub LHR, flies r1 with p1 and has three
// planes of falling value (p1 new, p2 older, p3 oldest).
func world(t *testing.T, cash int64) (*state.State, *bundle.Bundle, *state.Airline) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(3)
	a := &state.Airline{ID: state.PlayerID, CashCents: cash, Reputation: 50, CreditScore: 600,
		RestructuringsLeft: 1, Hubs: []string{"LHR"}, MissedTicks: []int64{5}, NegativeDays: 9, RestructureTick: 99,
		Status: state.StatusRestructure}
	s.Airlines[a.ID] = a
	s.Countries["GB"] = &state.Country{ISO2: "GB", OwnerID: a.ID}
	m := b.Content.Planes[0].ID
	for i, id := range []state.ID{"p1", "p2", "p3"} {
		s.Planes[id] = &state.Plane{ID: id, AirlineID: a.ID, ModelID: m, Level: 1, Condition: 1, DepFactor: 1 - 0.3*float64(i)}
	}
	s.Planes["x"] = &state.Plane{ID: "x", AirlineID: "A1", ModelID: m, Level: 1, Condition: 1, DepFactor: 1}
	s.Planes["p1"].RouteID = "r1"
	s.Routes["r1"] = &state.Route{ID: "r1", AirlineID: a.ID, From: "LHR", To: "MAN", PlaneIDs: []state.ID{"p1"}, Today: state.RouteDay{Day: 3}}
	return s, &b, a
}

func ids(ps []*state.Plane) (out []state.ID) {
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out
}

func TestSellPlane(t *testing.T) {
	s, b, a := world(t, 0)
	m, _ := b.Content.Plane(s.Planes["p1"].ModelID)
	want := econ.PlaneResale(m, s.Planes["p1"])
	if got := finance.SellPlane(s, b, s.Planes["p1"]); got != want || got <= 0 {
		t.Fatalf("resale %d, want %d", got, want)
	}
	r := s.Routes["r1"]
	if _, ok := s.Planes["p1"]; ok || len(r.PlaneIDs) != 0 || r.Today.Day != 0 || a.CashCents != want || a.Today[state.CatInvest] != want {
		t.Errorf("after sale: route %+v cash %d", r, a.CashCents)
	}
	o := s.UsedMarket.Offers[len(s.UsedMarket.Offers)-1]
	if o.ID != "sp1" || o.PriceCents <= want {
		t.Errorf("listing %+v", o)
	}
	max := b.Content.Balance.UsedMarket.MaxOffers
	for i := range max + 2 {
		id := state.ID("q" + string(rune('a'+i)))
		s.Planes[id] = &state.Plane{ID: id, AirlineID: a.ID, ModelID: m.ID, Level: 1, Condition: 1, DepFactor: 1}
		finance.SellPlane(s, b, s.Planes[id])
	}
	if n := len(s.UsedMarket.Offers); n != max || s.UsedMarket.Offers[n-1].ID != state.ID("sq"+string(rune('a'+max+1))) {
		t.Errorf("market capped at %d: %d offers", max, n)
	}
}

func TestPlanesByValue(t *testing.T) {
	s, b, _ := world(t, 0)
	got := ids(finance.PlanesByValue(s, b, state.PlayerID))
	if len(got) != 3 || got[0] != "p3" || got[1] != "p2" || got[2] != "p1" {
		t.Errorf("order %v, want p3 p2 p1", got)
	}
	s.Planes["p2"].DepFactor = 1 // tie with p1: by ID
	if got := ids(finance.PlanesByValue(s, b, state.PlayerID)); got[1] != "p1" || got[2] != "p2" {
		t.Errorf("tie %v", got)
	}
}

func TestLiquidate(t *testing.T) {
	s, b, a := world(t, -1)
	if !finance.Liquidate(s, b, a) || a.CashCents < 0 || len(s.Planes) != 3 || s.Planes["p3"] != nil {
		t.Errorf("one sale covers $0.01: cash %d planes %d", a.CashCents, len(s.Planes))
	}
	s, b, a = world(t, 1<<50)
	a.CashCents = -(1 << 50)
	if finance.Liquidate(s, b, a) || len(s.Planes) != 1 {
		t.Errorf("all planes sold and still short: %d left", len(s.Planes))
	}
	s, b, a = world(t, 5)
	if !finance.Liquidate(s, b, a) || len(s.Planes) != 4 {
		t.Error("nothing to do")
	}
}

func TestRestructure(t *testing.T) {
	s, b, a := world(t, -1_000_00)
	f := b.Content.Balance.Finance
	s.Loans["l1"] = &state.Loan{ID: "l1", AirlineID: a.ID, BalanceCents: 4_000_00}
	s.Loans["l2"] = &state.Loan{ID: "l2", AirlineID: "A1", BalanceCents: 7}
	s.Airports["MAN"] = &state.Airport{IATA: "MAN", Level: 4}
	s.Airports["LHR"] = &state.Airport{IATA: "LHR", Level: 5}
	man, _ := b.World.Airport("MAN")
	s.Airports["LGW"] = &state.Airport{IATA: "LGW", Level: 0}
	s.Airports["CDG"] = &state.Airport{IATA: "CDG", Level: 5}
	debt := econ.Debt(s, a.ID)
	m, _ := b.Content.Plane(s.Planes["p3"].ModelID)
	p3 := econ.PlaneResale(m, s.Planes["p3"])

	finance.Restructure(s, b, a)
	if a.CashCents != p3 || a.Today[state.CatFinancing] != 1_000_00 || s.Loans["l1"] != nil || s.Loans["l2"] == nil {
		t.Fatalf("cash %d loans %v", a.CashCents, s.Loans)
	}
	var l *state.Loan
	for _, id := range state.SortedKeys(s.Loans) {
		if s.Loans[id].AirlineID == a.ID {
			l = s.Loans[id]
		}
	}
	if l == nil || l.BalanceCents != debt || l.PrincipalCents != debt || l.AnnualRate != f.RestructureRate || l.WeeksLeft != f.RestructureWeeks ||
		l.InstalmentCents != econ.Instalment(debt, f.RestructureRate, f.RestructureWeeks) || l.NextDueTick != s.Tick+7*24 {
		t.Errorf("loan %+v, debt %d", l, debt)
	}
	if s.Planes["p3"] != nil || s.Planes["p2"] == nil || s.Planes["p1"] == nil || s.Planes["x"] == nil {
		t.Errorf("the cheapest half (1 of 3) sold: %v", state.SortedKeys(s.Planes))
	}
	lgw, _ := b.World.Airport("LGW")
	if s.Airports["MAN"].Level != max(3, man.BaseLevel) || s.Airports["LHR"].Level != 5 || s.Airports["CDG"].Level != 5 || s.Airports["LGW"].Level != lgw.BaseLevel {
		t.Errorf("airports MAN %d LHR %d CDG %d LGW %d", s.Airports["MAN"].Level, s.Airports["LHR"].Level, s.Airports["CDG"].Level, s.Airports["LGW"].Level)
	}
	if a.Reputation != max(0, 50-f.RestructureReputation) || a.CreditScore != f.RestructureCreditScore || a.RestructuringsLeft != 0 ||
		a.MissedTicks != nil || a.NegativeDays != 0 || a.RestructureTick != 0 || a.Status != state.StatusOK {
		t.Errorf("airline %+v", a)
	}

	s, b, a = world(t, 10) // no debt: no new loan
	finance.Restructure(s, b, a)
	if len(s.Loans) != 0 || a.CashCents <= 10 {
		t.Errorf("loans %v cash %d", s.Loans, a.CashCents)
	}
}
