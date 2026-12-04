package flights_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/demand"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/flights"
)

// game builds a world where the player owns France with CDG and BOD open, one
// skylark (50 seats) on CDG–BOD, run by the Demand and Flights systems.
func game(t *testing.T) (*engine.Engine, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(9)
	s.Airlines[state.PlayerID] = &state.Airline{ID: state.PlayerID, CashCents: 1_000_000_00, Reputation: 50, Status: state.StatusOK}
	s.Countries["FR"] = &state.Country{ISO2: "FR", OwnerID: state.PlayerID}
	s.Airports["CDG"] = &state.Airport{IATA: "CDG", Level: 3, Active: true}
	s.Airports["BOD"] = &state.Airport{IATA: "BOD", Level: 3, Active: true}
	cdg, _ := b.World.Airport("CDG")
	bod, _ := b.World.Airport("BOD")
	s.Routes["rt1"] = &state.Route{ID: "rt1", AirlineID: state.PlayerID, From: "CDG", To: "BOD", Km: econ.RouteKm(cdg, bod), PriceEcoCents: 100_00, PlaneIDs: []state.ID{"pl1"}}
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: state.PlayerID, ModelID: "skylark_50", Level: 1, Condition: 1, DepFactor: 1, SeatsEco: 50, State: state.PlaneIdle, RouteID: "rt1"}
	s.Fuel = state.Fuel{MeanCents: 80, Factor: 1}
	return engine.New(s, &b, demand.System{}, flights.System{}), &b
}

func TestScheduleAndLanding(t *testing.T) {
	e, b := game(t)
	s := e.State
	r, p := s.Routes["rt1"], s.Planes["pl1"]
	m, _ := b.Content.Plane("skylark_50")
	legTicks := econ.FlightTicks(m, r.Km)
	e.Advance(1) // tick 1: pools for the rest of day 0, first departure
	if p.State != state.PlaneFlying || p.FlightFrom != "CDG" || p.FlightTo != "BOD" || p.DepartTick != 1 || p.BusyUntil != int64(1+legTicks+1) {
		t.Fatalf("after first departure: %+v", p)
	}
	for s.Tick < p.BusyUntil-1 {
		e.Advance(1)
	}
	e.Advance(1) // lands and departs back in the same tick
	if p.FlightFrom != "BOD" || p.FlightTo != "CDG" || p.DepartTick != s.Tick {
		t.Errorf("second leg: %+v", p)
	}
	// Plane counters and pools for day 0 (ticks 1..23 = 23/24 of the day).
	if r.Today.Day != 1 || r.Today.Flights != 2 || r.Today.Seats != 100 {
		t.Errorf("route today = %+v", r.Today)
	}
}

func TestBoardingSpreadsThePool(t *testing.T) {
	e, _ := game(t)
	s := e.State
	r := s.Routes["rt1"]
	e.Advance(24) // a full day 0
	e.Advance(1)  // day 1: OnDay pools, then the first departure
	pool := r.Today.PoolOut + r.Today.Pax
	if r.Today.DepsOut < 2 || pool <= 0 {
		t.Fatalf("day 1 pools: %+v", r.Today)
	}
	// The first departure took ceil(pool / departures), capped at the 50 seats.
	if want := min(50, int(math.Ceil(float64(pool)/float64(r.Today.DepsOut+1)))); r.Today.Pax != want {
		t.Errorf("first boarding %d, want %d (pool %d)", r.Today.Pax, want, pool)
	}
	e.Advance(22) // the rest of day 1
	if r.Today.Day != 2 || r.Today.Pax > r.Today.Seats || r.Today.Pax == 0 {
		t.Errorf("day 1: %+v", r.Today)
	}
}

func TestMoneyOfAnOnTimeFlight(t *testing.T) {
	e, b := game(t)
	s := e.State
	r, a := s.Routes["rt1"], s.Player()
	e.Advance(1)
	if a.Ops.Flights != 1 {
		t.Fatalf("ops = %+v", a.Ops)
	}
	if a.Ops.OnTime != 1 {
		t.Skip("first flight was not on time with this seed")
	}
	m, _ := b.Content.Plane("skylark_50")
	lvl := b.Content.AirportLevels[2]
	pax := r.Today.Pax
	if a.Today[state.CatTickets] != int64(pax)*100_00 {
		t.Errorf("tickets %d for %d pax", a.Today[state.CatTickets], pax)
	}
	fuel := detmath.RoundCents(float64(r.Km) * m.BurnPerKm * 80)
	if a.Today[state.CatFuel] != -fuel {
		t.Errorf("fuel %d, want %d", a.Today[state.CatFuel], -fuel)
	}
	if fees := lvl.FeePerPaxCents*int64(pax) + lvl.FeePerLandingCents; a.Today[state.CatFees] != -fees {
		t.Errorf("fees %d, want %d", a.Today[state.CatFees], -fees)
	}
	if s.Airports["CDG"].OwnerDepartedTick != 1 {
		t.Error("owner departure not recorded")
	}
	if p := s.Planes["pl1"]; p.Condition >= 1 || p.Condition < 0.999 {
		t.Errorf("condition after one flight hour = %v", p.Condition)
	}
}

func TestRoll(t *testing.T) {
	for _, tc := range []struct {
		u1, u2 float64
		want   int
	}{
		{0.5, 0, flights.OK},
		{0.89, 0.99, flights.OK},
		{0.9, 0.69, flights.Delayed},
		{0.9, 0.7, flights.Cancelled},
	} {
		if got := flights.Roll(0.9, 0.7, tc.u1, tc.u2); got != tc.want {
			t.Errorf("Roll(0.9, 0.7, %v, %v) = %d, want %d", tc.u1, tc.u2, got, tc.want)
		}
	}
}

// Over many flights with a worn plane, failures split about 70/30 between
// delays and cancellations, with their reputation costs.
func TestOutcomesOverManyFlights(t *testing.T) {
	e, _ := game(t)
	s := e.State
	s.Planes["pl1"].Condition = 0
	_ = effects.Add(s, state.Modifier{Source: "test", Scope: effects.ScopeGlobal, Stat: effects.StatReliability, Op: effects.OpMul, Value: 0.5})
	for range 60 {
		e.Advance(24)
		s.Planes["pl1"].Condition = 0 // keep it worn
	}
	o := s.Player().Ops
	fail := o.Delayed + o.Cancelled
	if o.Flights != o.OnTime+fail || fail < o.Flights/2 {
		t.Fatalf("ops = %+v", o)
	}
	if ratio := float64(o.Delayed) / float64(fail); ratio < 0.6 || ratio > 0.8 {
		t.Errorf("delay share of failures = %v", ratio)
	}
	if s.Player().Reputation != 0 {
		t.Errorf("reputation after hundreds of failures = %v", s.Player().Reputation)
	}
}

func TestNoDepartureWhenClosedSuspendedOrWithoutAccess(t *testing.T) {
	for name, setup := range map[string]func(s *state.State){
		"airport closed": func(s *state.State) {
			_ = effects.Add(s, state.Modifier{Source: "storm", Scope: effects.ScopeAirport, Target: "BOD", Stat: effects.StatAirportClosed, Op: effects.OpSet, Value: 1})
		},
		"route suspended": func(s *state.State) {
			_ = effects.Add(s, state.Modifier{Source: "strike", Scope: effects.ScopeRoute, Target: "rt1", Stat: effects.StatRouteSuspended, Op: effects.OpSet, Value: 1})
		},
		"airport not open": func(s *state.State) { s.Airports["BOD"].Active = false },
		"no route":         func(s *state.State) { s.Planes["pl1"].RouteID = "" },
		"route gone":       func(s *state.State) { delete(s.Routes, "rt1") },
		"model gone":       func(s *state.State) { s.Planes["pl1"].ModelID = "retired" },
	} {
		e, _ := game(t)
		setup(e.State)
		e.Advance(5)
		if p := e.State.Planes["pl1"]; p.State != state.PlaneIdle || e.State.Player().Ops.Flights != 0 {
			t.Errorf("%s: plane %+v", name, p)
		}
	}
}

func TestLesseeCapFeesAndOwnerShare(t *testing.T) {
	e, b := game(t)
	s := e.State
	// The route now belongs to A1, which leases both airports in the player's France.
	s.Airlines["A1"] = &state.Airline{ID: "A1", CashCents: 1_000_000_00, Reputation: 50, Status: state.StatusOK}
	r, p := s.Routes["rt1"], s.Planes["pl1"]
	r.AirlineID, p.AirlineID = "A1", "A1"
	for _, iata := range []string{"CDG", "BOD"} {
		s.LandingRights[state.LandingRightKey("A1", iata)] = &state.LandingRight{AirlineID: "A1", IATA: iata, ExpiresTick: 1 << 40, DeparturesCap: 1}
	}
	e.Advance(23) // day 0: one departure allowed from each airport
	if got := s.Airlines["A1"].Ops.Flights; got != 2 {
		t.Errorf("departures with cap 1 per airport: %d", got)
	}
	// Fees ×1.5; the player hasn't served CDG, so no share yet.
	if s.Player().Today[state.CatFeeShare] != 0 {
		t.Error("fee share without own service")
	}
	lvl := b.Content.AirportLevels[2]
	if fees := -s.Airlines["A1"].Today[state.CatFees]; fees < detmath.RoundCents(float64(2*lvl.FeePerLandingCents)*1.5) {
		t.Errorf("lessee fees %d", fees)
	}
	// After an own departure within 7 days, the owner gets 30% of lessee fees.
	s.Airports["CDG"].OwnerDepartedTick = s.Tick
	s.Airports["BOD"].OwnerDepartedTick = s.Tick
	before := s.Airlines["A1"].Today[state.CatFees]
	e.Advance(24)
	paid := before - s.Airlines["A1"].Today[state.CatFees]
	if share := s.Player().Today[state.CatFeeShare]; share <= 0 || math.Abs(float64(share)-0.3*float64(paid)) > 2 {
		t.Errorf("owner share %d of %d paid", share, paid)
	}
	// Once the owner hasn't flown there for over 7 days, the share stops.
	s.Airports["CDG"].OwnerDepartedTick = 1
	s.Airports["BOD"].OwnerDepartedTick = 1
	e.Advance(24 * 8)
	got := s.Player().Today[state.CatFeeShare]
	e.Advance(24)
	if s.Player().Today[state.CatFeeShare] != got {
		t.Error("fee share paid without recent own service")
	}
	// Expired rights: no more departures.
	for _, iata := range []string{"CDG", "BOD"} {
		s.LandingRights[state.LandingRightKey("A1", iata)].ExpiresTick = s.Tick
	}
	n := s.Airlines["A1"].Ops.Flights
	e.Advance(48)
	if s.Airlines["A1"].Ops.Flights != n {
		t.Error("flew without landing rights")
	}
}

func TestCancelledFlightKeepsPlaneAndRebooksHalf(t *testing.T) {
	e, _ := game(t)
	s := e.State
	s.Planes["pl1"].Condition = 0
	_ = effects.Add(s, state.Modifier{Source: "test", Scope: effects.ScopeGlobal, Stat: effects.StatReliability, Op: effects.OpMul, Value: 0.5})
	for i := range 400 {
		before := s.Player().Ops.Cancelled
		day := s.Routes["rt1"].Today.Day
		pool := s.Routes["rt1"].Today.PoolOut + s.Routes["rt1"].Today.PoolBack
		at := s.Planes["pl1"].At
		e.Advance(1)
		if s.Player().Ops.Cancelled > before && s.Routes["rt1"].Today.Day == day && at != "" {
			p := s.Planes["pl1"]
			if p.State != state.PlaneIdle || p.At != at {
				t.Fatalf("cancelled flight moved the plane: %+v", p)
			}
			after := s.Routes["rt1"].Today.PoolOut + s.Routes["rt1"].Today.PoolBack
			if after > pool {
				t.Fatalf("pool grew after a cancellation: %d → %d", pool, after)
			}
			return
		}
		_ = i
	}
	t.Fatal("no cancellation in 400 ticks")
}

func TestName(t *testing.T) {
	if (flights.System{}).Name() != "flights" || (demand.System{}).Name() != "demand" {
		t.Error("names")
	}
}

// The owner never hits a lessee cap at home, even with a leftover rights entry.
func TestOwnerIgnoresLesseeCap(t *testing.T) {
	e, _ := game(t)
	s := e.State
	s.LandingRights[state.LandingRightKey(state.PlayerID, "CDG")] = &state.LandingRight{AirlineID: state.PlayerID, IATA: "CDG", ExpiresTick: 1 << 40, DeparturesCap: 0}
	e.Advance(1)
	if s.Player().Ops.Flights != 1 {
		t.Error("owner blocked by a lessee cap")
	}
}

// The owner's fee share needs an own departure within activeServiceDays, inclusive.
func TestFeeShareWindow(t *testing.T) {
	for _, tc := range []struct {
		ago   int64
		share bool
	}{{0, true}, {7 * 24, true}, {7*24 + 1, false}} {
		e, b := game(t)
		s := e.State
		s.Airlines["A1"] = &state.Airline{ID: "A1", CashCents: 1_000_000_00, Reputation: 50, Status: state.StatusOK}
		r, p := s.Routes["rt1"], s.Planes["pl1"]
		r.AirlineID, p.AirlineID = "A1", "A1"
		s.LandingRights[state.LandingRightKey("A1", "CDG")] = &state.LandingRight{AirlineID: "A1", IATA: "CDG", ExpiresTick: 1 << 40, DeparturesCap: 9}
		s.LandingRights[state.LandingRightKey("A1", "BOD")] = &state.LandingRight{AirlineID: "A1", IATA: "BOD", ExpiresTick: 1 << 40, DeparturesCap: 9}
		s.Tick = 1000
		s.Airports["CDG"].OwnerDepartedTick = 1001 - tc.ago // the departure happens at tick 1001
		r.Today = state.RouteDay{Day: s.Day() + 1, PoolOut: 10, DepsOut: 1}
		e.Advance(1)
		if s.Airlines["A1"].Ops.Flights != 1 {
			t.Fatal("no departure")
		}
		paid := -s.Airlines["A1"].Today[state.CatFees]
		got := s.Player().Today[state.CatFeeShare]
		want := int64(0)
		if tc.share {
			want = detmath.RoundCents(float64(paid) * b.Content.Balance.Countries.OwnerFeeShare)
		}
		if got != want {
			t.Errorf("%d ticks ago: share %d, want %d (paid %d)", tc.ago, got, want, paid)
		}
		lvl := b.Content.AirportLevels[2]
		if want := detmath.RoundCents(float64(lvl.FeePerPaxCents*int64(r.Today.Pax)+lvl.FeePerLandingCents) * 1.5); paid != want {
			t.Errorf("lessee fees %d, want %d", paid, want)
		}
	}
}

// A plane being reconfigured stays on the ground until its downtime ends.
func TestReconfiguredPlaneReturns(t *testing.T) {
	e, _ := game(t)
	s := e.State
	p := s.Planes["pl1"]
	p.State, p.BusyUntil = state.PlaneReconfig, 5
	e.Advance(4)
	if s.Player().Ops.Flights != 0 || p.State != state.PlaneReconfig {
		t.Fatalf("flew during reconfiguration: %+v", p)
	}
	e.Advance(1)
	if p.State != state.PlaneFlying || s.Player().Ops.Flights != 1 {
		t.Errorf("did not return to service at tick 5: %+v", p)
	}
}

func TestConnectingPassengersBoardAfterDirect(t *testing.T) {
	e, _ := game(t)
	s := e.State
	r := s.Routes["rt1"]
	// Today's pools, as Demand would set them at day start.
	r.Today = state.RouteDay{Day: 1, PoolOut: 30, DepsOut: 2, DepsBack: 2,
		ConnOut: state.ConnPool{Eco: 40, EcoRevenue: 4000_00}}
	e.Advance(1)
	// 15 direct (half the pool), then min(35 free seats, 20) connecting, with
	// half the connecting revenue.
	if r.Today.Pax != 35 || r.Today.PaxConn != 20 || r.Today.ConnOut.Eco != 20 || r.Today.ConnOut.EcoRevenue != 2000_00 {
		t.Fatalf("after departure: %+v", r.Today)
	}
	if r.Today.Revenue != 15*100_00+2000_00 {
		t.Errorf("revenue %d", r.Today.Revenue)
	}
}

func TestOverhauledPlaneReturnsLikeNew(t *testing.T) {
	e, _ := game(t)
	p := e.State.Planes["pl1"]
	p.State, p.BusyUntil, p.Condition, p.AgeDays = state.PlaneOverhaul, 5, 0.6, 900
	e.Advance(4)
	if p.Condition != 0.6 || p.State != state.PlaneOverhaul {
		t.Fatalf("restored early: %+v", p)
	}
	e.Advance(1)
	if p.Condition >= 1 || p.Condition < 0.99 || p.AgeDays != 900 {
		t.Errorf("after overhaul (one flight of wear): %+v", p)
	}
}

func TestOverAgePlanesAreLessReliable(t *testing.T) {
	onTime := func(overAge bool) float64 {
		e, b := game(t)
		p := e.State.Planes["pl1"]
		if overAge {
			m, _ := b.Content.Plane("skylark_50")
			p.AgeDays = m.MaxAgeDays + 1
		}
		for range 60 {
			p.Condition = 1
			e.Advance(24)
		}
		o := e.State.Player().Ops
		return float64(o.OnTime) / float64(o.Flights)
	}
	young, old := onTime(false), onTime(true)
	if old > young-0.15 {
		t.Errorf("on-time rate: young %.2f, over age %.2f", young, old)
	}
}
