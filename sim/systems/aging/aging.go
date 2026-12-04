// Package aging ages planes once a day: one day older and depreciated by the
// daily factor (TECH_DESIGN §7.0). Wear from flying is applied per flight.
package aging

import (
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System ages planes.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "aging" }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay implements engine.System.
func (System) OnDay(c *engine.TickCtx) {
	dep := c.Data.Content.Balance.Aging.DailyDepreciation
	for _, id := range state.SortedKeys(c.State.Planes) {
		p := c.State.Planes[id]
		p.AgeDays++
		p.DepFactor = float64(p.DepFactor * dep)
	}
}
