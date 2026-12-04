package sim_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim"
	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// network plays the M6 exit scenario. The same airline (GB, seed 61, hub LHR)
// opens Aberdeen and Belfast and flies London–Aberdeen and London–Belfast at
// 1.3× the usual fares, one plane each (the second bought used on day 10). Both
// variants designate a second hub for the same price; the point-to-point one
// then gives up London as a hub, so nobody can change planes there.
func network(t *testing.T, hub bool) (*engine.Engine, int64) {
	t.Helper()
	e, err := sim.NewGame(sim.NewGameParams{Seed: 61, AirlineName: "Hub Air", HomeCountry: "GB", Difficulty: "normal"}, realBundle(t))
	if err != nil {
		t.Fatal(err)
	}
	step := func(cmds ...command.Command) {
		for _, c := range cmds {
			e.Enqueue(c)
		}
		if out := e.Advance(1); len(out.Rejected) > 0 {
			t.Fatalf("rejected: %+v", out.Rejected)
		}
	}
	step(command.ActivateAirport{Airport: "ABZ"}, command.ActivateAirport{Airport: "BFS"})
	if hub {
		step(command.DesignateHub{Airport: "BFS"})
	} else {
		step(command.DesignateHub{Airport: "ABZ"}, command.RemoveHub{Airport: "LHR"})
	}
	step(command.OpenRoute{From: "LHR", To: "ABZ"}, command.OpenRoute{From: "LHR", To: "BFS"})
	route := map[string]*state.Route{}
	for _, id := range state.SortedKeys(e.State.Routes) {
		r := e.State.Routes[id]
		route[r.To] = r
	}
	fares := func(r *state.Route) command.Command {
		return command.SetPrice{Route: r.ID, PriceCents: r.PriceEcoCents * 13 / 10, PriceBizCents: r.PriceBizCents * 13 / 10}
	}
	step(fares(route["ABZ"]), fares(route["BFS"]), command.AssignPlane{Plane: "pl1", Route: route["ABZ"].ID})
	e.Advance(10*state.TicksPerDay - int(e.State.Tick))
	// The second plane comes from the used market: the cheapest that flies the route.
	var offer state.ID
	var price int64
	for _, o := range e.State.UsedMarket.Offers {
		m, _ := e.Data.Content.Plane(o.ModelID)
		if m.RangeKm >= route["BFS"].Km && m.Tier <= 3 && (offer == "" || o.PriceCents < price) {
			offer, price = o.ID, o.PriceCents
		}
	}
	step(command.BuyUsedPlane{Offer: offer})
	var second state.ID
	for _, id := range state.SortedKeys(e.State.Planes) {
		if id != "pl1" {
			second = id
		}
	}
	step(command.AssignPlane{Plane: second, Route: route["BFS"].ID})
	e.Advance(40*state.TicksPerDay - int(e.State.Tick))
	// The network's own economics over the closed days from day 11: tickets,
	// fuel and fees (airport and hub costs are the same in both variants).
	var net int64
	for _, d := range e.State.Player().History {
		if d.Day >= 11 {
			net += d.Flows[state.CatTickets] + d.Flows[state.CatFuel] + d.Flows[state.CatFees]
		}
	}
	return e, net
}

// TestHubNetworkBeatsPointToPoint is the M6 exit check.
func TestHubNetworkBeatsPointToPoint(t *testing.T) {
	he, hubNet := network(t, true)
	_, p2pNet := network(t, false)
	t.Logf("tickets − fuel − fees, days 11–39: hub %d, point-to-point %d; flows %+v", hubNet, p2pNet, he.State.Player().Flows)
	if len(he.State.Player().Flows) == 0 || hubNet <= p2pNet {
		t.Errorf("hub network %d should beat point-to-point %d", hubNet, p2pNet)
	}
}
