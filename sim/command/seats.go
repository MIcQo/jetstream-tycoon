package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Seat configuration errors.
var (
	ErrSeatConfig     = newError("errors.cmd.seat_config")
	ErrSameSeatConfig = newError("errors.cmd.same_seat_config")
)

// ConfigureSeats sets a plane's business seats; the rest of its seat units are
// economy seats (a business seat takes 2 units, TECH_DESIGN §7.1). It costs
// reconfigureCostShare of the list price and keeps the plane on the ground for
// reconfigureTicks. The plane stays on its route.
type ConfigureSeats struct {
	Plane state.ID `json:"plane"`
	Biz   int      `json:"biz"`
}

// Type implements Command.
func (ConfigureSeats) Type() string { return "configureSeats" }

// Validate implements Command.
func (x ConfigureSeats) Validate(c *Ctx) error {
	p, err := ownPlane(c, x.Plane)
	if err != nil {
		return err
	}
	m, ok := c.Data.Content.Plane(p.ModelID)
	if !ok {
		return ErrUnknownModel
	}
	if x.Biz < 0 || 2*x.Biz > econ.PlaneSeatUnits(m, p.Level) {
		return ErrSeatConfig
	}
	if x.Biz == p.SeatsBiz {
		return ErrSameSeatConfig
	}
	return afford(c.Actor(), reconfigureCost(c, m.PriceCents))
}

// Apply implements Command.
func (x ConfigureSeats) Apply(c *Ctx) {
	p := c.State.Planes[x.Plane]
	m, _ := c.Data.Content.Plane(p.ModelID)
	c.Actor().Book(state.CatPlanes, -reconfigureCost(c, m.PriceCents))
	p.SeatsBiz = x.Biz
	p.SeatsEco = econ.PlaneSeatUnits(m, p.Level) - 2*x.Biz
	p.State = state.PlaneReconfig
	p.BusyUntil = c.State.Tick + int64(c.Data.Content.Balance.Aging.ReconfigureTicks)
	if r, ok := c.State.Routes[p.RouteID]; ok {
		markStale(r)
	}
}

func reconfigureCost(c *Ctx, price int64) int64 {
	return detmath.RoundCents(float64(float64(price) * c.Data.Content.Balance.Aging.ReconfigureCostShare))
}

// ErrOverhaulNotNeeded: the plane is already in perfect condition.
var ErrOverhaulNotNeeded = newError("errors.cmd.overhaul_not_needed")

// OverhaulPlane sends an idle plane to the hangar for overhaulDays: it costs
// overhaulCostShare of the list price and restores condition to 1 when the
// plane comes back (not its age). The plane stays on its route.
type OverhaulPlane struct {
	Plane state.ID `json:"plane"`
}

// Type implements Command.
func (OverhaulPlane) Type() string { return "overhaulPlane" }

// Validate implements Command.
func (x OverhaulPlane) Validate(c *Ctx) error {
	p, err := ownPlane(c, x.Plane)
	if err != nil {
		return err
	}
	m, ok := c.Data.Content.Plane(p.ModelID)
	if !ok {
		return ErrUnknownModel
	}
	if p.Condition >= 1 {
		return ErrOverhaulNotNeeded
	}
	return afford(c.Actor(), OverhaulCost(c, m.PriceCents))
}

// Apply implements Command.
func (x OverhaulPlane) Apply(c *Ctx) {
	p := c.State.Planes[x.Plane]
	m, _ := c.Data.Content.Plane(p.ModelID)
	c.Actor().Book(state.CatPlanes, -OverhaulCost(c, m.PriceCents))
	p.State = state.PlaneOverhaul
	p.BusyUntil = c.State.Tick + int64(c.Data.Content.Balance.Aging.OverhaulDays*state.TicksPerDay)
	if r, ok := c.State.Routes[p.RouteID]; ok {
		markStale(r)
	}
}

// OverhaulCost is overhaulCostShare of a model's list price.
func OverhaulCost(c *Ctx, price int64) int64 {
	return detmath.RoundCents(float64(float64(price) * c.Data.Content.Balance.Aging.OverhaulCostShare))
}
