// Package leases renews or ends landing rights when their year is up (M3.2).
package leases

import (
	"strconv"

	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System checks landing rights once a day.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "leases" }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay renews every expired lease whose airline can pay the yearly fee from
// cash, for another year at the airport's current departures cap; otherwise the
// rights end. The player is notified either way. Notification parameters ending
// in "Cents" are amounts the UI formats as money.
func (System) OnDay(c *engine.TickCtx) {
	s := c.State
	for _, key := range state.SortedKeys(s.LandingRights) {
		lr := s.LandingRights[key]
		if s.Tick < lr.ExpiresTick {
			continue
		}
		a := s.Airlines[lr.AirlineID]
		params := map[string]string{"airport": lr.IATA, "costCents": strconv.FormatInt(lr.YearlyLeaseCents, 10)}
		if a == nil || a.CashCents < lr.YearlyLeaseCents || a.Status == state.StatusLiquidation || a.Status == state.StatusBankrupt {
			delete(s.LandingRights, key)
			if lr.AirlineID == state.PlayerID {
				c.Notify("notifications.lease.expired", params)
			}
			continue
		}
		a.Book(state.CatLeases, -lr.YearlyLeaseCents)
		lr.ExpiresTick += state.TicksPerYear
		if ap, ok := c.Data.World.Airport(lr.IATA); ok {
			lr.DeparturesCap = econ.Level(&c.Data.Content, econ.AirportLevel(s, ap)).LeasedDeparturesCap
		}
		if lr.AirlineID == state.PlayerID {
			c.Notify("notifications.lease.renewed", params)
		}
	}
}
