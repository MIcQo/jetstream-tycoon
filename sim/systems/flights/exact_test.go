package flights_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/rng"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/flights"
)

// TestDepartureAccountingExactly replays the plane's RNG stream and checks every
// departure's outcome, boarding, money, wear, delay and reputation to the cent.
// Only the Flights system runs; the test sets the pools itself.
func TestDepartureAccountingExactly(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	bal := b.Content.Balance
	s := state.New(5)
	a := &state.Airline{ID: "P", CashCents: 1_000_000_00, Reputation: 60, Status: state.StatusOK}
	s.Airlines["P"] = a
	s.Countries["FR"] = &state.Country{ISO2: "FR", OwnerID: "P"}
	s.Countries["GR"] = &state.Country{ISO2: "GR", OwnerID: "P"}
	s.Airports["CDG"] = &state.Airport{IATA: "CDG", Level: 4, Active: true}
	s.Airports["ATH"] = &state.Airport{IATA: "ATH", Level: 3, Active: true}
	cdg, _ := b.World.Airport("CDG")
	ath, _ := b.World.Airport("ATH")
	// About 2,100 km: a 3-tick leg for the swift_90.
	r := &state.Route{ID: "rt1", AirlineID: "P", From: "CDG", To: "ATH", Km: econ.RouteKm(cdg, ath), PriceEcoCents: 123_45, PriceBizCents: 432_10, PlaneIDs: []state.ID{"pl1"}}
	s.Routes["rt1"] = r
	m, _ := b.Content.Plane("swift_90")
	p := &state.Plane{ID: "pl1", AirlineID: "P", ModelID: m.ID, Level: 2, Condition: 0.3, DepFactor: 1, AgeDays: 3650, SeatsEco: 70, SeatsBiz: 5, State: state.PlaneIdle, RouteID: "rt1", At: "CDG"}
	s.Planes["pl1"] = p
	s.Fuel = state.Fuel{MeanCents: 80, Factor: 1.37}
	_ = effects.Add(s, state.Modifier{Source: "tax", Scope: effects.ScopeGlobal, Stat: effects.StatFuelPrice, Op: effects.OpMul, Value: 1.1})
	e := engine.New(s, &b, flights.System{})
	if lt := econ.FlightTicks(m, r.Km); lt < 3 {
		t.Fatalf("leg is only %d ticks", lt)
	}

	seen := map[int]int{}
	for i := 0; i < 3000 && (seen[flights.OK] < 2 || seen[flights.Delayed] < 6 || seen[flights.Cancelled] < 3); i++ {
		// Pools for this tick: 1000 waiting, 3 departures to come, each way.
		r.Today = state.RouteDay{PoolOut: 1000, PoolBack: 1000, PoolOutBiz: 10, PoolBackBiz: 10, DepsOut: 3, DepsBack: 3}
		before := *p
		cash, rep, flown := a.CashCents, a.Reputation, a.Ops.Flights
		e.Advance(1)
		if a.Ops.Flights == flown {
			continue
		}
		tick := s.Tick
		// The plane may have landed earlier in this tick: where it stood is
		// its last destination, or At if it was already on the ground.
		at := before.At
		if before.State == state.PlaneFlying {
			at = before.FlightTo
		}
		out := at != "ATH"
		from, to := "CDG", "ATH"
		fromLevel := 4
		if !out {
			from, to, fromLevel = "ATH", "CDG", 3
		}
		draws := rng.For(5, "flights", tick, "pl1")
		u1, u2, u3 := draws.Float64(), draws.Float64(), draws.Float64()
		pSuccess := econ.PlaneReliability(m, 2) * (1 - bal.Flights.ConditionReliability + bal.Flights.ConditionReliability*before.Condition)
		outcome := flights.Roll(pSuccess, bal.Flights.DelayShareOfFailures, u1, u2)
		seen[outcome]++
		// Economy: ceil(1000/3) = 334 → 70 seats; business: ceil(10/3) = 4 of 5 seats.
		boardedEco, boardedBiz := 70, 4
		boarded := boardedEco + boardedBiz
		legTicks := econ.FlightTicks(m, r.Km)
		pool, poolBiz := r.Today.PoolOut, r.Today.PoolOutBiz
		if !out {
			pool, poolBiz = r.Today.PoolBack, r.Today.PoolBackBiz
		}

		if outcome == flights.Cancelled {
			if pool != 1000-boardedEco+boardedEco/2 || poolBiz != 10-boardedBiz+boardedBiz/2 || a.CashCents != cash || p.At != at || p.State != state.PlaneIdle ||
				p.BusyUntil != tick+int64(legTicks+1) || math.Abs(a.Reputation-max(0, rep-1)) > 1e-12 ||
				r.Today.Seats != 75 || r.Today.Flights != 1 || r.Today.Pax != 0 {
				t.Fatalf("cancel at %d: pool %d plane %+v rep %v today %+v", tick, pool, p, a.Reputation, r.Today)
			}
			a.Reputation = 60
			continue
		}
		revF, delay, repWant := 1.0, 0, rep
		if outcome == flights.Delayed {
			revF, delay, repWant = 0.5, 1+int(u3*3), max(0, rep-0.2)
		}
		revenue := detmath.RoundCents((float64(boardedEco)*123_45 + float64(boardedBiz)*432_10) * revF)
		fuel := detmath.RoundCents(float64(r.Km) * m.BurnPerKm * (1 - econ.PlaneEfficiency(m, 2)) * (80 * 1.37 * 1.1))
		lvl := b.Content.AirportLevels[fromLevel-1]
		fees := lvl.FeePerPaxCents*int64(boarded) + lvl.FeePerLandingCents
		if got := a.CashCents - cash; got != revenue-fuel-fees {
			t.Fatalf("%v leg at %d: cash change %d, want %d (rev %d fuel %d fees %d)", outcome, tick, got, revenue-fuel-fees, revenue, fuel, fees)
		}
		wear := bal.Aging.ConditionDecayPerHour * (1 + 3650.0/float64(m.MaxAgeDays)) * float64(legTicks)
		if math.Abs(p.Condition-(before.Condition-wear)) > 1e-12 || pool != 1000-boardedEco || poolBiz != 10-boardedBiz || math.Abs(a.Reputation-repWant) > 1e-12 {
			t.Fatalf("leg at %d: condition %v pool %d rep %v", tick, p.Condition, pool, a.Reputation)
		}
		if p.State != state.PlaneFlying || p.FlightFrom != from || p.FlightTo != to || p.DepartTick != tick ||
			p.BusyUntil != tick+int64(legTicks+delay+1) || p.At != "" {
			t.Fatalf("leg at %d: plane %+v (delay %d)", tick, p, delay)
		}
		if r.Today.Pax != boarded || r.Today.PaxBiz != boardedBiz || r.Today.Revenue != revenue || r.Today.Seats != 75 || r.Today.SeatsBiz != 5 || r.Today.Flights != 1 {
			t.Fatalf("route counters %+v", r.Today)
		}
		p.Condition = before.Condition // keep the odds steady
		a.Reputation = 60
	}
	if seen[flights.OK] < 2 || seen[flights.Delayed] < 6 || seen[flights.Cancelled] < 3 {
		t.Fatalf("outcomes seen: %v", seen)
	}
}

// With no departures left in the schedule, a flight boards the whole pool.
func TestBoardingWithNoScheduledDeparturesLeft(t *testing.T) {
	e, _ := game(t)
	s := e.State
	r := s.Routes["rt1"]
	s.Tick = 100 // inside day 4; the pools below are marked as today's
	r.Today = state.RouteDay{Day: s.Day() + 1, PoolOut: 7}
	e.Advance(1)
	if o := s.Player().Ops; o.Flights != 1 {
		t.Fatalf("ops = %+v", o)
	}
	if s.Player().Ops.Cancelled == 0 && (r.Today.Pax != 7 || r.Today.PoolOut != 0 || r.Today.DepsOut != 0) {
		t.Errorf("today = %+v", r.Today)
	}
}
