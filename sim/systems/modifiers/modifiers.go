// Package modifiers is the system that keeps the modifier list current.
package modifiers

import (
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
)

// System prunes expired modifiers. It runs first, so every later system sees only
// modifiers in force this tick.
type System struct{}

// Name implements engine.System. It keeps the name "effects", which seeds
// this system's RNG stream and appears in the system order.
func (System) Name() string { return "effects" }

// OnTick implements engine.System.
func (System) OnTick(c *engine.TickCtx) { effects.Prune(c.State) }

// OnDay implements engine.System.
func (System) OnDay(*engine.TickCtx) {}
