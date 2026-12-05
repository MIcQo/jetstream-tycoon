// Package tutorial runs the player's tutorial (content/tutorial.yaml, M8.4):
// on every tick, the current step's completeWhen expression is checked and the
// tutorial moves on the first tick it holds. Steps without one wait for the
// player's "next" (command.Tutorial). Finishing the last step ends it.
package tutorial

import (
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System advances the tutorial.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "tutorial" }

// OnDay implements engine.System.
func (System) OnDay(*engine.TickCtx) {}

// OnTick completes the current step when its condition holds. One step per
// tick at most, so each step is seen.
func (System) OnTick(c *engine.TickCtx) {
	s, b := c.State, c.Data
	t := &s.Tutorial
	if !t.Active || s.Airlines[state.PlayerID] == nil {
		return
	}
	steps := b.Content.Tutorial
	if t.Step < 0 || t.Step >= len(steps) {
		t.Finish(false, s.Tick)
		return
	}
	when := steps[t.Step].CompleteWhen
	if when == "" {
		return
	}
	if ok, err := b.Rules.Check(when, rules.NewEnv(s, &b.Content, &b.World, state.PlayerID, nil)); err == nil && ok {
		t.Next(len(steps), s.Tick)
	}
}
