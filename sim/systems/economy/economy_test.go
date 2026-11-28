package economy_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/aging"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/economy"
)

func setup(t *testing.T) (*engine.Engine, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Airlines["P"] = &state.Airline{ID: "P", CashCents: 1_000_000_00, Reputation: 50, Status: state.StatusOK}
	s.Airlines["A1"] = &state.Airline{ID: "A1", CashCents: 5_00, Reputation: 50, Status: state.StatusOK}
	s.Countries["FR"] = &state.Country{ISO2: "FR", OwnerID: "P"}
	s.Countries["LU"] = &state.Country{ISO2: "LU", OwnerID: "P"}
	s.Airports["CDG"] = &state.Airport{IATA: "CDG", Level: 4, Active: true, InvestedCents: 1000_00}
	s.Airports["BOD"] = &state.Airport{IATA: "BOD", Level: 3}               // not opened: no upkeep
	s.Airports["LHR"] = &state.Airport{IATA: "LHR", Level: 3, Active: true} // not in an owned country
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: "P", ModelID: "skylark_50", Level: 1, AgeDays: 0, Condition: 0.5, DepFactor: 1}
	s.Planes["pl2"] = &state.Plane{ID: "pl2", AirlineID: "A1", ModelID: "swift_90", Level: 1, Condition: 1, DepFactor: 1}
	return engine.New(s, &b, aging.System{}, economy.System{}), &b
}

func TestDayCloseAndUpkeep(t *testing.T) {
	e, b := setup(t)
	s := e.State
	p := s.Airlines["P"]
	p.Book(state.CatTickets, 500_00)
	p.Book(state.CatInvest, -200_00)
	p.Ops = state.Ops{Flights: 10, OnTime: 10}
	e.Advance(24)

	if len(p.History) != 1 {
		t.Fatalf("history = %+v", p.History)
	}
	h := p.History[0]
	if h.Day != 0 || h.Flows[state.CatTickets] != 500_00 || h.Flows[state.CatInvest] != -200_00 || h.OperatingCents != 500_00 || h.Ops.Flights != 10 {
		t.Errorf("day 0 summary = %+v", h)
	}
	cashAtClose := int64(1_000_000_00 + 500_00 - 200_00)
	if h.CashCents != cashAtClose {
		t.Errorf("closing cash %d", h.CashCents)
	}
	if h.NetWorthCents != econ.NetWorth(s, &b.Content, &b.World, "P")-p.CashCents+cashAtClose {
		t.Errorf("net worth %d", h.NetWorthCents)
	}

	// Today's upkeep: the plane (aged one day), CDG at level 4; FR and LU are
	// within the purchase grace period, so no country upkeep yet.
	sk, _ := b.Content.Plane("skylark_50")
	plane := detmath.RoundCents(econ.PlaneUpkeep(sk, s.Planes["pl1"]))
	if p.Today[state.CatPlanes] != -plane || p.Today[state.CatAirports] != -b.Content.AirportLevels[3].UpkeepDayCents || p.Today[state.CatCountries] != 0 {
		t.Errorf("today = %v (plane %d)", p.Today, plane)
	}
	if s.Planes["pl1"].AgeDays != 1 || s.Planes["pl1"].DepFactor != b.Content.Balance.Aging.DailyDepreciation {
		t.Errorf("aging: %+v", s.Planes["pl1"])
	}
	// Reputation: 100% on time = 10 points above 90% → +0.2, then a pull toward 50.
	if want := 50.2 + (50-50.2)*0.005; math.Abs(p.Reputation-want) > 1e-12 || p.Ops != (state.Ops{}) {
		t.Errorf("reputation %v (want %v), ops %+v", p.Reputation, want, p.Ops)
	}
}

func TestIdleCountriesCostUpkeep(t *testing.T) {
	e, b := setup(t)
	s := e.State
	p := s.Airlines["P"]
	e.Advance(24 * 8) // past the 7-day grace period
	fr, _ := b.World.Country("FR")
	lu, _ := b.World.Country("LU")
	cb := b.Content.Balance.Countries
	want := detmath.RoundCents(float64(econ.CountryPrice(fr, cb))*cb.UpkeepShare) + detmath.RoundCents(float64(econ.CountryPrice(lu, cb))*cb.UpkeepShare)
	if got := -p.Today[state.CatCountries]; got != want {
		t.Errorf("idle countries upkeep %d, want %d", got, want)
	}
	// A recent own departure from CDG makes France active.
	s.Airports["CDG"].OwnerDepartedTick = s.Tick
	e.Advance(24)
	want = detmath.RoundCents(float64(econ.CountryPrice(lu, cb)) * cb.UpkeepShare)
	if got := -p.Today[state.CatCountries]; got != want {
		t.Errorf("with France active: %d, want %d", got, want)
	}
}

func TestOverdraftInterestAndUpkeepModifier(t *testing.T) {
	e, b := setup(t)
	s := e.State
	a1 := s.Airlines["A1"]
	_ = effects.Add(s, state.Modifier{Source: "deal", Scope: effects.ScopeAirline, Target: "A1", Stat: effects.StatUpkeep, Op: effects.OpMul, Value: 0.5})
	e.Advance(24)
	sw, _ := b.Content.Plane("swift_90")
	plane := detmath.RoundCents(econ.PlaneUpkeep(sw, s.Planes["pl2"]) * 0.5)
	if a1.Today[state.CatPlanes] != -plane {
		t.Errorf("plane upkeep with ×0.5 = %d, want %d", a1.Today[state.CatPlanes], -plane)
	}
	// The upkeep pushed A1 (5 dollars of cash) into overdraft: interest on the rest.
	rate := b.Content.Balance.Finance.OverdraftRate / 365
	if want := detmath.RoundCents(float64(plane-5_00) * rate); a1.Today[state.CatInterest] != -want {
		t.Errorf("day 1 interest %d, want %d", a1.Today[state.CatInterest], -want)
	}
	debt := -a1.CashCents
	e.Advance(24)
	if want := detmath.RoundCents(float64(debt+plane) * rate); a1.Today[state.CatInterest] != -want {
		t.Errorf("day 2 interest %d, want %d", a1.Today[state.CatInterest], -want)
	}
	// Reputation with no flights only drifts toward the start value.
	a1.Reputation = 80
	e.Advance(24)
	if math.Abs(a1.Reputation-(80+(50-80)*0.005)) > 1e-12 {
		t.Errorf("reputation drift %v", a1.Reputation)
	}
}

func TestHistoryIsCapped(t *testing.T) {
	e, _ := setup(t)
	e.Advance(24 * (state.HistoryDays + 5))
	h := e.State.Airlines["P"].History
	if len(h) != state.HistoryDays || h[len(h)-1].Day != int64(state.HistoryDays+4) {
		t.Errorf("history %d days, last %d", len(h), h[len(h)-1].Day)
	}
}

func TestNames(t *testing.T) {
	if (economy.System{}).Name() != "economy" || (aging.System{}).Name() != "aging" {
		t.Error("names")
	}
}

// The upkeep stat applies to airports and countries too.
func TestUpkeepModifierOnAirportsAndCountries(t *testing.T) {
	e, b := setup(t)
	s := e.State
	p := s.Airlines["P"]
	_ = effects.Add(s, state.Modifier{Source: "deal", Scope: effects.ScopeAirline, Target: "P", Stat: effects.StatUpkeep, Op: effects.OpMul, Value: 0.5})
	e.Advance(24 * 8)
	lu, _ := b.World.Country("LU")
	fr, _ := b.World.Country("FR")
	cb := b.Content.Balance.Countries
	want := detmath.RoundCents(float64(econ.CountryPrice(fr, cb))*cb.UpkeepShare*0.5) + detmath.RoundCents(float64(econ.CountryPrice(lu, cb))*cb.UpkeepShare*0.5)
	if got := -p.Today[state.CatCountries]; got != want {
		t.Errorf("country upkeep %d, want %d", got, want)
	}
	if got := -p.Today[state.CatAirports]; got != detmath.RoundCents(float64(b.Content.AirportLevels[3].UpkeepDayCents)*0.5) {
		t.Errorf("airport upkeep %d", got)
	}
}
