// Package events is the daily event scheduler (TECH_DESIGN §5): it closes
// expired decisions with their default choice, reveals delayed outcomes, and
// may fire one new event per airline.
package events

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	ev "github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System schedules events.
type System struct{}

// Name implements engine.System. It is also the RNG stream name.
func (System) Name() string { return ev.Stream }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay settles due events, then rolls new ones.
func (System) OnDay(c *engine.TickCtx) {
	s, b := c.State, c.Data
	for _, id := range state.SortedKeys(s.Pending) {
		pe := s.Pending[id]
		switch {
		case pe.Chosen == "" && s.Tick >= pe.ExpiresTick:
			ev.Choose(s, b, pe, ev.Default(b.Content.Event(pe.EventID)).ID)
		case pe.Chosen != "" && s.Tick >= pe.RevealTick:
			ev.Reveal(s, b, pe)
		}
	}
	if len(b.Content.Events) == 0 {
		return
	}
	bal := b.Content.Balance.Events
	for _, aid := range state.SortedKeys(s.Airlines) {
		a := s.Airlines[aid]
		if a.Status == state.StatusBankrupt {
			continue
		}
		// Always three draws, in this order, so the stream stays stable.
		r := c.RNG(string(aid))
		uFire, uEvent, uTarget := r.Float64(), r.Float64(), r.Float64()
		if uFire >= bal.DailyChance || openDecisions(s, aid) >= bal.MaxPending {
			continue
		}
		cands := Eligible(s, b.Rules, &b.Content, &b.World, aid)
		if len(cands) == 0 {
			continue
		}
		total := 0.0
		for _, cd := range cands {
			total += cd.Event.Weight
		}
		pick := cands[len(cands)-1]
		acc, x := 0.0, float64(uEvent*total)
		for _, cd := range cands {
			acc += cd.Event.Weight
			if x < acc {
				pick = cd
				break
			}
		}
		target := pick.Targets[min(int(float64(uTarget*float64(len(pick.Targets)))), len(pick.Targets)-1)]
		ev.Fire(s, b, pick.Event, aid, target)
	}
}

// Candidate is an event that may fire for an airline now, with the targets
// that meet its conditions.
type Candidate struct {
	Event   *content.Event
	Targets []map[string]string
}

// Eligible lists, in content order, the events off cooldown whose conditions
// hold for at least one target. A condition that fails to evaluate is false.
func Eligible(s *state.State, p *rules.Programs, c *content.Content, w *content.World, airline state.AirlineID) []Candidate {
	a := s.Airlines[airline]
	env := rules.NewEnv(s, c, w, airline, nil)
	var out []Candidate
	for i := range c.Events {
		e := &c.Events[i]
		if last, ok := a.EventTicks[e.ID]; ok && s.Tick < last+int64(e.CooldownDays*state.TicksPerDay) {
			continue
		}
		var ok []map[string]string
		for _, t := range ev.Targets(s, w, airline, e.Target) {
			env.Params = t
			if pass, err := p.All(e.Conditions, env); err == nil && pass {
				ok = append(ok, t)
			}
		}
		if len(ok) > 0 {
			out = append(out, Candidate{Event: e, Targets: ok})
		}
	}
	return out
}

func openDecisions(s *state.State, airline state.AirlineID) int {
	n := 0
	for _, id := range state.SortedKeys(s.Pending) {
		if pe := s.Pending[id]; pe.Airline == airline && pe.Chosen == "" {
			n++
		}
	}
	return n
}
