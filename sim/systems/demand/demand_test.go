package demand_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/demand"
)

func setup(t *testing.T) (*engine.Engine, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	for _, id := range []state.AirlineID{"P", "A1"} {
		s.Airlines[id] = &state.Airline{ID: id, Reputation: 50, Status: state.StatusOK}
	}
	lhr, _ := b.World.Airport("LHR")
	cdg, _ := b.World.Airport("CDG")
	km := econ.RouteKm(lhr, cdg)
	s.Routes["rt1"] = &state.Route{ID: "rt1", AirlineID: "P", From: "LHR", To: "CDG", Km: km, PriceEcoCents: 50_00, PlaneIDs: []state.ID{"pl1", "pl9"}}
	s.Routes["rt2"] = &state.Route{ID: "rt2", AirlineID: "A1", From: "CDG", To: "LHR", Km: km, PriceEcoCents: 200_00, PlaneIDs: []state.ID{"pl2", "pl3"}}
	s.Planes["pl1"] = &state.Plane{ID: "pl1", ModelID: "skylark_50", Level: 1, Condition: 1, SeatsEco: 50, State: state.PlaneIdle}
	s.Planes["pl2"] = &state.Plane{ID: "pl2", ModelID: "skylark_50", Level: 1, Condition: 1, SeatsEco: 50, State: state.PlaneIdle, At: "LHR"}
	s.Planes["pl3"] = &state.Plane{ID: "pl3", ModelID: "retired", SeatsEco: 50} // unknown model: offers no seats
	return engine.New(s, &b, demand.System{}), &b
}

func TestPoolsAndShares(t *testing.T) {
	e, b := setup(t)
	s := e.State
	e.Advance(24) // day 1 starts: OnDay sets every route's pools
	r1, r2 := s.Routes["rt1"], s.Routes["rt2"]
	shares := s.Markets["CDG-LHR"].LastShares
	if math.Abs(shares["P"]+shares["A1"]-1) > 1e-12 || shares["P"] <= shares["A1"] {
		t.Errorf("shares = %v (P is cheaper)", shares)
	}
	m, _ := b.Content.Plane("skylark_50")
	legs := econ.Schedule(s.Planes["pl1"], r1, m, 1, 24, 47)
	out := 0
	for _, l := range legs {
		if l.Out {
			out++
		}
	}
	if r1.Today.Day != 2 || r1.Today.DepsOut != out || r1.Today.DepsOut+r1.Today.DepsBack != len(legs) {
		t.Errorf("rt1 today = %+v, schedule %d legs", r1.Today, len(legs))
	}
	// Pools are capped by the seats offered in each direction.
	if r1.Today.PoolOut > 50*r1.Today.DepsOut || r1.Today.PoolBack > 50*r1.Today.DepsBack {
		t.Errorf("pools above seats: %+v", r1.Today)
	}
	// pl2 stands at LHR = rt2's To, so its first leg is To → From ("back").
	if l := econ.Schedule(s.Planes["pl2"], r2, m, 1, 24, 47); l[0].Out {
		t.Error("pl2 should start from LHR")
	}
}

func TestMidDayRoutesGetProRataPools(t *testing.T) {
	e, _ := setup(t)
	s := e.State
	e.Advance(24 + 11) // tick 35: middle of day 1
	r1 := s.Routes["rt1"]
	full := r1.Today
	r1.Today.Pax, r1.Today.Revenue = 7, 700
	r1.Today.Day = 0 // e.g. a plane was assigned
	e.Advance(1)     // tick 36: 12 of 24 ticks left
	if r1.Today.Day != 2 || r1.Today.Pax != 7 || r1.Today.Revenue != 700 {
		t.Errorf("counters not kept: %+v", r1.Today)
	}
	if r1.Today.DepsOut > full.DepsOut || r1.Today.PoolOut > full.PoolOut {
		t.Errorf("rest-of-day pools %+v vs full day %+v", r1.Today, full)
	}
	// Routes that already have today's pools are left alone.
	r2 := s.Routes["rt2"]
	r2.Today.PoolOut = 12345
	e.Advance(1)
	if r2.Today.PoolOut != 12345 {
		t.Error("an up-to-date route was recomputed")
	}
	// A new route on a market without a Markets entry gets one.
	delete(s.Markets, "CDG-LHR")
	r1.Today.Day = 0
	e.Advance(1)
	if s.Markets["CDG-LHR"] == nil {
		t.Error("market not created")
	}
}

func TestUnknownAirportsAreSkipped(t *testing.T) {
	e, _ := setup(t)
	s := e.State
	s.Routes["rt1"].From = "ZZZ"
	s.Routes["rt2"].To = "ZZZ"
	e.Advance(1)
	if s.Routes["rt1"].Today.Day != 0 {
		t.Error("route with an unknown airport got pools")
	}
}

// The pools follow the formula exactly: min(round(D/2 · share · rest), seats).
func TestPoolsExactly(t *testing.T) {
	e, b := setup(t)
	s := e.State
	delete(s.Routes, "rt2") // a single airline: share = min(1, A)
	r := s.Routes["rt1"]
	r.PlaneIDs = []state.ID{"pl1"}
	lhr, _ := econ.EndOf(&b.World, "LHR")
	cdg, _ := econ.EndOf(&b.World, "CDG")
	m, _ := b.Content.Plane("skylark_50")
	check := func(rest float64, from int64) {
		t.Helper()
		total, _ := econ.ClassDemand(s, &b.Content, lhr, cdg, r.Km)
		share := econ.Shares([]float64{econ.Attractiveness(s, &b.Content, &b.World, r)})[0]
		perDir := int(total*share/2*rest + 0.5)
		out, back := 0, 0
		for _, l := range econ.Schedule(s.Planes["pl1"], r, m, 1, from, (from/24)*24+23) {
			if l.Out {
				out++
			} else {
				back++
			}
		}
		if perDir >= 50*min(out, back) {
			t.Fatalf("setup: pools are seat-limited (%d per direction)", perDir)
		}
		if r.Today.PoolOut != min(perDir, 50*out) || r.Today.PoolBack != min(perDir, 50*back) || r.Today.DepsOut != out || r.Today.DepsBack != back {
			t.Errorf("rest %v: today %+v, want pools %d/%d deps %d/%d", rest, r.Today, min(perDir, 50*out), min(perDir, 50*back), out, back)
		}
	}
	r.PriceEcoCents = 10_000_00 // expensive, and a slump: demand, not seats, limits the pools
	if err := effects.Add(s, state.Modifier{Source: "slump", Scope: effects.ScopeGlobal, Stat: effects.StatDemand, Op: effects.OpMul, Value: 0.2}); err != nil {
		t.Fatal(err)
	}
	e.Advance(24)
	check(1, 24)
	e.Advance(5)
	r.Today.Day = 0
	e.Advance(1) // tick 30: 18 of 24 ticks left
	check(18.0/24, 30)
}

// Business pools follow business demand and are capped by business seats.
func TestBusinessPools(t *testing.T) {
	e, b := setup(t)
	s := e.State
	delete(s.Routes, "rt2")
	r := s.Routes["rt1"]
	r.PlaneIDs = []state.ID{"pl1"}
	s.Planes["pl1"].SeatsBiz = 4
	lhr, _ := econ.EndOf(&b.World, "LHR")
	cdg, _ := econ.EndOf(&b.World, "CDG")
	r.PriceBizCents = econ.RefPriceClass(&b.Content, r.Km, econ.WealthAvg(lhr, cdg), econ.Biz)
	e.Advance(24)
	if r.Today.PoolOutBiz <= 0 || r.Today.PoolOutBiz > 4*r.Today.DepsOut || r.Today.PoolBackBiz > 4*r.Today.DepsBack {
		t.Errorf("business pools %+v", r.Today)
	}
	_, biz := econ.ClassDemand(s, &b.Content, lhr, cdg, r.Km)
	share := econ.Shares([]float64{econ.AttractivenessClass(s, &b.Content, &b.World, r, econ.Biz)})[0]
	if want := min(int(biz*share/2+0.5), 4*r.Today.DepsOut); r.Today.PoolOutBiz != want {
		t.Errorf("business pool out %d, want %d", r.Today.PoolOutBiz, want)
	}
}
