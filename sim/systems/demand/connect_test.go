package demand_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/demand"
)

// hubWorld: P flies EDI–LHR and LHR–CDG with LHR as its hub.
func hubWorld(t *testing.T) (*engine.Engine, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Airlines["P"] = &state.Airline{ID: "P", Reputation: 50, Status: state.StatusOK, Hubs: []string{"LHR"}}
	route := func(id state.ID, from, to string, planes ...state.ID) {
		a, _ := b.World.Airport(from)
		c, _ := b.World.Airport(to)
		s.Routes[id] = &state.Route{ID: id, AirlineID: "P", From: from, To: to, Km: econ.RouteKm(a, c),
			PriceEcoCents: 90_00, PriceBizCents: 300_00, PlaneIDs: planes}
		for _, p := range planes {
			s.Planes[p] = &state.Plane{ID: p, AirlineID: "P", ModelID: "skylark_50", Level: 1, Condition: 1, SeatsEco: 40, SeatsBiz: 5, State: state.PlaneIdle, RouteID: id}
		}
	}
	// Enough planes that direct passengers leave seats free.
	route("rt1", "EDI", "LHR", "pl01", "pl02", "pl03", "pl04", "pl05", "pl06", "pl07", "pl08", "pl09", "pl10")
	route("rt2", "LHR", "BOD", "pl11", "pl12", "pl13", "pl14", "pl15", "pl16", "pl17", "pl18", "pl19", "pl20")
	return engine.New(s, &b, demand.System{}), &b
}

func connPax(r *state.Route) (eco, biz int, rev int64) {
	for _, p := range []state.ConnPool{r.Today.ConnOut, r.Today.ConnBack} {
		eco += p.Eco
		biz += p.Biz
		rev += p.EcoRevenue + p.BizRevenue
	}
	return
}

func TestConnectingThroughHub(t *testing.T) {
	e, b := hubWorld(t)
	e.Advance(24)
	s := e.State
	r1, r2 := s.Routes["rt1"], s.Routes["rt2"]
	e1, b1, rev1 := connPax(r1)
	e2, b2, rev2 := connPax(r2)
	if e1 == 0 || e1 != e2 || b1 != b2 {
		t.Fatalf("connecting pax on legs: rt1 %d+%d, rt2 %d+%d", e1, b1, e2, b2)
	}
	// Each passenger pays (fare1 + fare2) · discount, split between the legs.
	disc := b.Content.Balance.Demand.ConnectingDiscount
	want := int64(e1)*int64(float64(180_00)*disc+0.5) + int64(b1)*int64(float64(600_00)*disc+0.5)
	if got := rev1 + rev2; got < want-2 || got > want+2 {
		t.Errorf("connecting revenue %d, want %d", got, want)
	}
	// Direction: EDI→LHR (rt1 out) feeds LHR→CDG (rt2 out).
	if r1.Today.ConnOut.Eco != r2.Today.ConnOut.Eco || r1.Today.ConnBack.Eco != r2.Today.ConnBack.Eco {
		t.Errorf("directions: rt1 %+v / %+v, rt2 %+v / %+v", r1.Today.ConnOut, r1.Today.ConnBack, r2.Today.ConnOut, r2.Today.ConnBack)
	}
	// Seats: direct plus connecting never exceed what is offered.
	for _, r := range []*state.Route{r1, r2} {
		o := econ.Offer(s, b.Content.Plane, r, b.Content.Balance.Flights.TurnaroundTicks, 24, 47, 24)
		if r.Today.PoolOut+r.Today.ConnOut.Eco > o.EcoOut || r.Today.PoolBack+r.Today.ConnBack.Eco > o.EcoBack ||
			r.Today.PoolOutBiz+r.Today.ConnOut.Biz > o.BizOut {
			t.Errorf("%s overbooked: %+v vs %+v", r.ID, r.Today, o)
		}
	}
	f := s.Airlines["P"].Flows
	if len(f) != 1 || f[0].Hub != "LHR" || f[0].From != "BOD" || f[0].To != "EDI" || f[0].Pax != e1+b1 {
		t.Errorf("flows = %+v", f)
	}

	// No connections without the hub, or with a direct EDI–CDG route.
	e, _ = hubWorld(t)
	e.State.Airlines["P"].Hubs = []string{"EDI"}
	e.Advance(24)
	if a, b, _ := connPax(e.State.Routes["rt1"]); a+b != 0 {
		t.Errorf("not a hub: %d connecting", a+b)
	}
	e, _ = hubWorld(t)
	e.State.Routes["rt3"] = &state.Route{ID: "rt3", AirlineID: "P", From: "BOD", To: "EDI", Km: 1300, PriceEcoCents: 100_00}
	e.Advance(24)
	if a, b, _ := connPax(e.State.Routes["rt1"]); a+b != 0 {
		t.Errorf("direct route exists: %d connecting", a+b)
	}
}
