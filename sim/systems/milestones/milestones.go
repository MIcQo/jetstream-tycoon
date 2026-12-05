// Package milestones marks the player's achievements (content/milestones.yaml,
// VISION: milestones): at the end of every day each milestone not yet reached
// is checked; the first day its condition holds it is recorded in
// State.Milestones with the tick, its reward is applied and a news item added.
package milestones

import (
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// KeyReached is the news key; params: milestone (its ID).
const KeyReached = "milestones.news.reached"

// System checks milestones.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "milestones" }

// OnDay implements engine.System.
func (System) OnDay(*engine.TickCtx) {}

// OnTick checks the milestones on the last tick of each day, in content order.
func (System) OnTick(c *engine.TickCtx) {
	s, b := c.State, c.Data
	p := s.Airlines[state.PlayerID]
	if (s.Tick+1)%state.TicksPerDay != 0 || p == nil || p.Status == state.StatusBankrupt {
		return
	}
	var env *rules.Env // built once, when the first open milestone is checked
	for _, m := range b.Content.Milestones {
		if _, done := s.Milestones[m.ID]; done {
			continue
		}
		if env == nil {
			env = rules.NewEnv(s, &b.Content, &b.World, state.PlayerID, nil)
		}
		if ok, err := b.Rules.Check(m.Condition, env); err != nil || !ok {
			continue
		}
		s.Milestones[m.ID] = s.Tick
		_ = b.Rules.Apply(s, env, rules.Subject{Airline: state.PlayerID}, "milestone:"+m.ID, nil, m.Reward)
		events.AddNews(s, b, state.News{Tick: s.Tick, Airline: state.PlayerID, Key: KeyReached, Params: map[string]string{"milestone": m.ID}})
	}
}
