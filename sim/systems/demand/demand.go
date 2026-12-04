// Package demand turns daily O–D demand into each route's passenger pools at
// the start of a day (TECH_DESIGN §7.4 step 1). Demand is only computed for
// markets some airline flies.
package demand

import (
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

// update splits each market's demand per class (econ.ClassDemand) between the
// airlines flying it by attractiveness in that class (econ.Shares), then gives
// a route directional pools per class:
//
//	pool = min(round(D_class/2 · share_class · rest of day), class seats offered in that direction)
//
// and the departures scheduled in each direction, which spreads the pools over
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
	var legs map[state.ID]*legInfo // for connections, at day start only
	if all {
		legs = map[state.ID]*legInfo{}
	}

	for _, key := range state.SortedKeys(byMarket) {
		ids := byMarket[key]
		first := s.Routes[ids[0]]
		a, okA := econ.EndOf(&data.World, first.From)
		b, okB := econ.EndOf(&data.World, first.To)
		if !okA || !okB {
			continue
		}
		eco, biz := econ.ClassDemand(s, &data.Content, a, b, first.Km)
		m, ok := s.Markets[key]
		if !ok {
			m = &state.Market{Key: key}
			s.Markets[key] = m
		}
		rs := make([]*state.Route, len(ids))
		for i, id := range ids {
			rs[i] = s.Routes[id]
		}
		shares := econ.MarketShares(s, &data.Content, &data.World, rs, m.Background, a, b, econ.Eco)
		sharesBiz := econ.MarketShares(s, &data.Content, &data.World, rs, m.Background, a, b, econ.Biz)
		if all {
			m.RealSeats = 0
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
			perDir := int(float64(float64(float64(eco*shares[i])/2)*rest) + 0.5)
			perDirBiz := int(float64(float64(float64(biz*sharesBiz[i])/2)*rest) + 0.5)
			o := econ.Offer(s, data.Content.Plane, r, turnaround, s.Tick, dayEnd, s.Tick)
			next := pools(o, perDir, perDirBiz)
			if !all { // a mid-day recompute keeps today's counters and connections
				next.Pax, next.Seats, next.Flights, next.Revenue = r.Today.Pax, r.Today.Seats, r.Today.Flights, r.Today.Revenue
				next.PaxBiz, next.SeatsBiz, next.PaxConn = r.Today.PaxBiz, r.Today.SeatsBiz, r.Today.PaxConn
				next.ConnOut, next.ConnBack = r.Today.ConnOut, r.Today.ConnBack
			} else {
				legs[id] = &legInfo{
					share: [2]float64{shares[i], sharesBiz[i]},
					// eco out, eco back, biz out, biz back
					left: [4]int{o.EcoOut - next.PoolOut, o.EcoBack - next.PoolBack, o.BizOut - next.PoolOutBiz, o.BizBack - next.PoolBackBiz},
				}
			}
			r.Today = next
			r.Today.Day = today
			if all {
				m.RealSeats += next.Offered
			}
		}
	}
	if all {
		connect(c, legs)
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

// pools caps each directional pool at the seats of its class offered (econ.Offer).
func pools(o econ.Offered, perDir, perDirBiz int) state.RouteDay {
	return state.RouteDay{
		PoolOut: min(perDir, o.EcoOut), PoolBack: min(perDir, o.EcoBack),
		PoolOutBiz: min(perDirBiz, o.BizOut), PoolBackBiz: min(perDirBiz, o.BizBack),
		DepsOut: o.DepsOut, DepsBack: o.DepsBack,
		Offered: o.EcoOut + o.EcoBack + o.BizOut + o.BizBack,
	}
}
