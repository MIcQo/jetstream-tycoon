// Package economy closes each airline's day and charges the daily running
// costs (TECH_DESIGN §7.0): the day's ledger goes into the history with cash
// and net worth, reputation drifts with the on-time rate, and today's upkeep and
// overdraft interest are booked.
package economy

import (
	"strconv"

	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System runs at the start of each day.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "economy" }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay closes yesterday for every airline, then books today's running costs.
func (System) OnDay(c *engine.TickCtx) {
	s := c.State
	for _, id := range state.SortedKeys(s.Airlines) {
		a := s.Airlines[id]
		closeDay(c, a)
		driftReputation(c, a)
		chargeUpkeep(c, a)
	}
	c.Notify("notifications.day.started", map[string]string{"day": strconv.FormatInt(s.Day(), 10)})
}

// closeDay moves yesterday's ledger into the history.
func closeDay(c *engine.TickCtx, a *state.Airline) {
	flows := map[string]int64{}
	var operating int64
	for _, cat := range state.SortedKeys(a.Today) {
		flows[cat] = a.Today[cat]
		if cat != state.CatInvest && cat != state.CatFinancing {
			operating += a.Today[cat]
		}
	}
	a.History = append(a.History, state.DaySummary{
		Day: c.State.Day() - 1, Flows: flows, OperatingCents: operating, CashCents: a.CashCents,
		NetWorthCents: econ.NetWorth(c.State, &c.Data.Content, &c.Data.World, a.ID), Ops: a.Ops,
	})
	if n := len(a.History); n > state.HistoryDays {
		a.History = append([]state.DaySummary(nil), a.History[n-state.HistoryDays:]...)
	}
	a.Today = nil
}

// driftReputation: +gainPerPoint per on-time percentage point above the target
// rate yesterday, then a pull of decayPerDay toward the starting reputation.
func driftReputation(c *engine.TickCtx, a *state.Airline) {
	rb := c.Data.Content.Balance.Reputation
	rep := a.Reputation
	if a.Ops.Flights > 0 {
		rate := float64(a.Ops.OnTime) / float64(a.Ops.Flights)
		if rate > rb.OnTimeTarget {
			rep += float64(float64(float64(rate-rb.OnTimeTarget)*100) * rb.GainPerPoint)
		}
	}
	rep += float64(float64(rb.Start-rep) * rb.DecayPerDay)
	a.Reputation = detmath.Clamp(rep, 0, 100)
	a.Ops = state.Ops{}
}

// chargeUpkeep books today's plane upkeep, upkeep of active airports in owned
// countries, upkeep of idle owned countries (econ.CountryIdle) and overdraft
// interest. Each item is rounded to cents on its own.
func chargeUpkeep(c *engine.TickCtx, a *state.Airline) {
	s, data := c.State, c.Data
	upkeep := func(t effects.Target) float64 { return effects.Apply(s, effects.StatUpkeep, 1, t) }
	for _, id := range state.SortedKeys(s.Planes) {
		p := s.Planes[id]
		if p.AirlineID != a.ID {
			continue
		}
		if m, ok := data.Content.Plane(p.ModelID); ok {
			cost := float64(econ.PlaneUpkeep(m, p) * upkeep(effects.Target{Airline: string(a.ID), Plane: string(p.ID)}))
			a.Book(state.CatPlanes, -detmath.RoundCents(cost))
		}
	}
	for _, iata := range state.SortedKeys(s.Airports) {
		ap := s.Airports[iata]
		info, ok := data.World.Airport(iata)
		if !ok || !ap.Active || econ.CountryOwner(s, info.ISO2) != a.ID {
			continue
		}
		level := econ.Level(&data.Content, econ.AirportLevel(s, info))
		cost := float64(float64(level.UpkeepDayCents) * upkeep(effects.Target{Airline: string(a.ID), Country: info.ISO2, Airport: iata}))
		a.Book(state.CatAirports, -detmath.RoundCents(cost))
	}
	cb := data.Content.Balance.Countries
	for _, iso := range state.SortedKeys(s.Countries) {
		if s.Countries[iso].OwnerID != a.ID || !econ.CountryIdle(s, &data.World, iso, cb.ActiveServiceDays) {
			continue
		}
		if country, ok := data.World.Country(iso); ok {
			cost := float64(float64(float64(econ.CountryPrice(country, cb))*cb.UpkeepShare) * upkeep(effects.Target{Airline: string(a.ID), Country: iso}))
			a.Book(state.CatCountries, -detmath.RoundCents(cost))
		}
	}
	if a.CashCents < 0 {
		rate := data.Content.Balance.Finance.OverdraftRate / 365
		a.Book(state.CatInterest, -detmath.RoundCents(float64(float64(-a.CashCents)*rate)))
	}
}
