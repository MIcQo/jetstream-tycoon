package command

import (
	"slices"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Plane errors.
var (
	ErrUnknownModel    = newError("errors.cmd.unknown_model")
	ErrUnknownPlane    = newError("errors.cmd.unknown_plane")
	ErrPlaneBusy       = newError("errors.cmd.plane_busy")
	ErrPlaneUnassigned = newError("errors.cmd.plane_unassigned")
	ErrUnknownRoute    = newError("errors.cmd.unknown_route")
	ErrOutOfRange      = newError("errors.cmd.out_of_range")
	ErrAirportTooSmall = newError("errors.cmd.airport_too_small")
	ErrRunwayTooShort  = newError("errors.cmd.runway_too_short")
	ErrAlreadyOnRoute  = newError("errors.cmd.already_on_route")
)

// BuyPlane buys a new plane of a model at its list price. It starts idle and
// unassigned, with all seats in economy.
type BuyPlane struct {
	Model string `json:"model"`
}

// Type implements Command.
func (BuyPlane) Type() string { return "buyPlane" }

// Validate implements Command.
func (x BuyPlane) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	m, ok := c.Data.Content.Plane(x.Model)
	if !ok {
		return ErrUnknownModel
	}
	return afford(a, m.PriceCents)
}

// Apply implements Command.
func (x BuyPlane) Apply(c *Ctx) {
	m, _ := c.Data.Content.Plane(x.Model)
	c.Actor().Book(state.CatInvest, -m.PriceCents)
	id := c.State.NewID("pl")
	c.State.Planes[id] = &state.Plane{
		ID: id, AirlineID: c.Airline, ModelID: m.ID, Level: 1,
		Condition: 1, DepFactor: 1, SeatsEco: m.SeatUnits, State: state.PlaneIdle,
	}
}

// ownPlane returns the acting airline's plane, which must be idle (not flying,
// in overhaul or being reconfigured).
func ownPlane(c *Ctx, id state.ID) (*state.Plane, error) {
	if _, err := active(c); err != nil {
		return nil, err
	}
	p, ok := c.State.Planes[id]
	if !ok || p.AirlineID != c.Airline {
		return nil, ErrUnknownPlane
	}
	if p.State != state.PlaneIdle {
		return nil, ErrPlaneBusy
	}
	return p, nil
}

// SellPlane sells an idle plane at its resale value (econ.PlaneResale).
type SellPlane struct {
	Plane state.ID `json:"plane"`
}

// Type implements Command.
func (SellPlane) Type() string { return "sellPlane" }

// Validate implements Command.
func (x SellPlane) Validate(c *Ctx) error {
	_, err := ownPlane(c, x.Plane)
	return err
}

// Apply implements Command.
func (x SellPlane) Apply(c *Ctx) {
	p := c.State.Planes[x.Plane]
	m, _ := c.Data.Content.Plane(p.ModelID)
	detach(c.State, p)
	resale := econ.PlaneResale(m, p)
	c.Actor().Book(state.CatInvest, resale)
	delete(c.State.Planes, x.Plane)
	// The plane goes on the used market, oldest listing dropped when full.
	um := &c.State.UsedMarket
	um.Offers = append(um.Offers, state.PlaneOffer{
		ID: "s" + x.Plane, ModelID: p.ModelID, Level: p.Level, AgeDays: p.AgeDays, Condition: p.Condition, DepFactor: p.DepFactor,
		PriceCents: detmath.RoundCents(float64(float64(resale) * c.Data.Content.Balance.UsedMarket.Markup)),
	})
	if n := c.Data.Content.Balance.UsedMarket.MaxOffers; len(um.Offers) > n {
		um.Offers = um.Offers[len(um.Offers)-n:]
	}
}

// ErrUnknownOffer: the used-market offer is gone (bought or refreshed).
var ErrUnknownOffer = newError("errors.cmd.unknown_offer")

// BuyUsedPlane buys a plane from the used market at its asking price. It keeps
// its model, level, age, condition and depreciation; all seats are economy.
type BuyUsedPlane struct {
	Offer state.ID `json:"offer"`
}

// Type implements Command.
func (BuyUsedPlane) Type() string { return "buyUsedPlane" }

func findOffer(s *state.State, id state.ID) int {
	return slices.IndexFunc(s.UsedMarket.Offers, func(o state.PlaneOffer) bool { return o.ID == id })
}

// Validate implements Command.
func (x BuyUsedPlane) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	i := findOffer(c.State, x.Offer)
	if i < 0 {
		return ErrUnknownOffer
	}
	if _, ok := c.Data.Content.Plane(c.State.UsedMarket.Offers[i].ModelID); !ok {
		return ErrUnknownModel
	}
	return afford(a, c.State.UsedMarket.Offers[i].PriceCents)
}

// Apply implements Command.
func (x BuyUsedPlane) Apply(c *Ctx) {
	um := &c.State.UsedMarket
	i := findOffer(c.State, x.Offer)
	o := um.Offers[i]
	um.Offers = slices.Delete(um.Offers, i, i+1)
	m, _ := c.Data.Content.Plane(o.ModelID)
	c.Actor().Book(state.CatInvest, -o.PriceCents)
	id := c.State.NewID("pl")
	c.State.Planes[id] = &state.Plane{
		ID: id, AirlineID: c.Airline, ModelID: o.ModelID, Level: o.Level, AgeDays: o.AgeDays,
		Condition: o.Condition, DepFactor: o.DepFactor, SeatsEco: econ.PlaneSeatUnits(m, o.Level), State: state.PlaneIdle,
	}
}

// AssignPlane puts an idle plane on one of the airline's routes, moving it off
// its current route. The plane must reach the route's distance, and both
// airports must take its tier and runway needs (TECH_DESIGN §4). Repositioning
// is instant and free.
type AssignPlane struct {
	Plane state.ID `json:"plane"`
	Route state.ID `json:"route"`
}

// Type implements Command.
func (AssignPlane) Type() string { return "assignPlane" }

// Validate implements Command.
func (x AssignPlane) Validate(c *Ctx) error {
	p, err := ownPlane(c, x.Plane)
	if err != nil {
		return err
	}
	r, ok := c.State.Routes[x.Route]
	if !ok || r.AirlineID != c.Airline {
		return ErrUnknownRoute
	}
	if p.RouteID == x.Route {
		return ErrAlreadyOnRoute
	}
	m, ok := c.Data.Content.Plane(p.ModelID)
	if !ok {
		return ErrUnknownModel
	}
	return CanFly(c.State, &c.Data.Content, &c.Data.World, m, r)
}

// Apply implements Command.
func (x AssignPlane) Apply(c *Ctx) {
	p := c.State.Planes[x.Plane]
	detach(c.State, p)
	r := c.State.Routes[x.Route]
	r.PlaneIDs = append(r.PlaneIDs, p.ID)
	slices.Sort(r.PlaneIDs)
	p.RouteID = r.ID
	markStale(r)
}

// UnassignPlane takes an idle plane off its route.
type UnassignPlane struct {
	Plane state.ID `json:"plane"`
}

// Type implements Command.
func (UnassignPlane) Type() string { return "unassignPlane" }

// Validate implements Command.
func (x UnassignPlane) Validate(c *Ctx) error {
	p, err := ownPlane(c, x.Plane)
	if err != nil {
		return err
	}
	if p.RouteID == "" {
		return ErrPlaneUnassigned
	}
	return nil
}

// Apply implements Command.
func (x UnassignPlane) Apply(c *Ctx) { detach(c.State, c.State.Planes[x.Plane]) }

// detach removes a plane from its route, if any.
func detach(s *state.State, p *state.Plane) {
	if r, ok := s.Routes[p.RouteID]; ok {
		r.PlaneIDs = slices.DeleteFunc(r.PlaneIDs, func(id state.ID) bool { return id == p.ID })
		markStale(r)
	}
	p.RouteID = ""
}

// markStale makes the Demand system recompute the route's pools for the rest
// of the day, because its seats changed.
func markStale(r *state.Route) { r.Today.Day = 0 }

// CanFly checks that a plane model can serve a route: the distance is within its
// range, and at both ends the airport level is at least the model's minimum, the
// level allows its tier, and the runway is long enough.
func CanFly(s *state.State, c *content.Content, w *content.World, m content.PlaneModel, r *state.Route) error {
	if r.Km > m.RangeKm {
		return ErrOutOfRange
	}
	for _, iata := range []string{r.From, r.To} {
		ap, ok := w.Airport(iata)
		if !ok {
			return ErrUnknownAirport
		}
		level := econ.AirportLevel(s, ap)
		if level < m.MinAirportLevel || econ.Level(c, level).MaxPlaneTier < m.Tier {
			return ErrAirportTooSmall
		}
		if ap.RunwayFt < m.MinRunwayFt {
			return ErrRunwayTooShort
		}
	}
	return nil
}
