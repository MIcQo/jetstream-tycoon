// Package season turns the game calendar into demand modifiers (ADR-0005,
// TECH_DESIGN §7.1): each day, every country at the end of a flown route gets a
// "demand" and a "businessDemand" modifier from its season and holidays.
// Countries nobody flies to get none, which keeps the modifier list short.
package season

import (
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Source is the modifier source of season modifiers.
const Source = "season"

// System keeps today's season modifiers in place.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "season" }

// OnDay sets the new day's modifiers before demand is computed.
func (System) OnDay(c *engine.TickCtx) { update(c) }

// OnTick adds modifiers for countries that became flown during the day (a new
// route) and on the first day of a game.
func (System) OnTick(c *engine.TickCtx) { update(c) }

func update(c *engine.TickCtx) {
	s := c.State
	day := s.Day()
	expires := (day + 1) * state.TicksPerDay
	for _, iso := range econ.FlownCountries(s, &c.Data.World) {
		if m, ok := s.Modifiers[key(effects.StatDemand, iso)]; ok && m.ExpiresTick == expires {
			continue // already set today
		}
		country, ok := c.Data.World.Country(iso)
		if !ok {
			continue
		}
		f := econ.Season(&c.Data.Content, country, day)
		add := func(stat string, v float64) {
			_ = effects.Add(s, state.Modifier{Source: Source, Scope: effects.ScopeCountry, Target: iso, Stat: stat, Op: effects.OpMul, Value: v, ExpiresTick: expires})
		}
		add(effects.StatDemand, f.Demand)
		add(effects.StatBusinessDemand, f.Business)
	}
}

func key(stat, iso string) string {
	return effects.Key(state.Modifier{Source: Source, Scope: effects.ScopeCountry, Target: iso, Stat: stat})
}
