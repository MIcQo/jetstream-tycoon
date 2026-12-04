// Package demand turns daily O–D demand into each route's passenger pools at
// the start of a day (TECH_DESIGN §7.4 step 1). Demand is only computed for
// markets some airline flies.
package demand

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System sets today's pools.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "demand" }

// OnDay sets every route's pools for the new day.
func (System) OnDay(c *engine.TickCtx) { update(c, true) }

// OnTick gives a route without today's pools (opened during the day, on the
// first day, or whose planes changed: commands mark it stale) pools for the
// rest of the day, pro rata; other routes keep theirs.
func (System) OnTick(c *engine.TickCtx) { update(c, false) }

// update splits each market's demand between the airlines flying it by
// attractiveness (econ.Shares), then gives a route two directional pools:
//
//	pool = min(round(D/2 · share · rest of day), seats its planes offer in that direction)
//
// and the departures scheduled in each direction, which spreads the pool over
// the day's flights. With all false, only routes without today's pools are set.
func update(c *engine.TickCtx, all bool) {
	s, data := c.State, c.Data
	today := s.Day() + 1
	if !all && !anyStale(s, today) {
		return // the common case on every tick: nothing to allocate
	}
	byMarket := map[string][]state.ID{}
	for _, id := range state.SortedKeys(s.Routes) {
		r := s.Routes[id]
		key := state.MarketKey(r.From, r.To)
		byMarket[key] = append(byMarket[key], id)
	}
	dayEnd := s.Day()*state.TicksPerDay + state.TicksPerDay - 1
	rest := float64(dayEnd-s.Tick+1) / state.TicksPerDay
	turnaround := data.Content.Balance.Flights.TurnaroundTicks

	for _, key := range state.SortedKeys(byMarket) {
		ids := byMarket[key]
		first := s.Routes[ids[0]]
		a, okA := econ.EndOf(&data.World, first.From)
		b, okB := econ.EndOf(&data.World, first.To)
		if !okA || !okB {
			continue
		}
		total := econ.Demand(s, &data.Content, a, b, first.Km)
		attr := make([]float64, len(ids))
		for i, id := range ids {
			attr[i] = econ.Attractiveness(s, &data.Content, &data.World, s.Routes[id])
		}
		shares := econ.Shares(attr)

		m, ok := s.Markets[key]
		if !ok {
			m = &state.Market{Key: key}
			s.Markets[key] = m
		}
		if all || m.LastShares == nil {
			m.LastShares = map[state.AirlineID]float64{}
		}
		for i, id := range ids {
			r := s.Routes[id]
			if !all && r.Today.Day == today {
				continue
			}
			m.LastShares[r.AirlineID] = shares[i]
			perDir := int(float64(float64(float64(total*shares[i])/2)*rest) + 0.5)
			next := pools(s, data.Content.Plane, r, turnaround, s.Tick, dayEnd, perDir)
			if !all { // a mid-day recompute keeps today's counters
				next.Pax, next.Seats, next.Flights, next.Revenue = r.Today.Pax, r.Today.Seats, r.Today.Flights, r.Today.Revenue
			}
			r.Today = next
			r.Today.Day = today
		}
	}
}

// anyStale reports whether some route lacks today's pools. Map order doesn't
// matter for a yes/no answer, but game logic never ranges over maps, so the
// keys are walked in order.
func anyStale(s *state.State, today int64) bool {
	for _, id := range state.SortedKeys(s.Routes) {
		if s.Routes[id].Today.Day != today {
			return true
		}
	}
	return false
}

// pools counts the seats and departures a route's planes offer in each
// direction in ticks [from, to] and caps each directional pool at its seats.
func pools(s *state.State, plane func(string) (content.PlaneModel, bool), r *state.Route, turnaround int, from, to int64, perDir int) state.RouteDay {
	seatsOut, seatsBack, depsOut, depsBack := 0, 0, 0, 0
	for _, pid := range r.PlaneIDs {
		p, ok := s.Planes[pid]
		if !ok {
			continue
		}
		model, ok := plane(p.ModelID)
		if !ok {
			continue
		}
		for _, leg := range econ.Schedule(p, r, model, turnaround, from, to) {
			if leg.Out {
				seatsOut += econ.Seats(p)
				depsOut++
			} else {
				seatsBack += econ.Seats(p)
				depsBack++
			}
		}
	}
	return state.RouteDay{
		PoolOut: min(perDir, seatsOut), PoolBack: min(perDir, seatsBack),
		DepsOut: depsOut, DepsBack: depsBack,
	}
}
