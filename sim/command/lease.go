package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Landing-rights errors.
var (
	ErrOwnCountry      = newError("errors.cmd.own_country")
	ErrAlreadyLeased   = newError("errors.cmd.already_leased")
	ErrNoLandingRights = newError("errors.cmd.no_landing_rights")
)

// LeaseLandingRights lets an airline fly from an airport in a country it doesn't
// own (TECH_DESIGN §7.1). It pays the upfront fee and the first year's lease;
// the Leases system renews it every year while the airline can pay. Fees there
// are higher, departures per day are capped by the airport's level, and the
// airport can't be upgraded by the lessee.
type LeaseLandingRights struct {
	Airport string `json:"airport"` // IATA
}

// Type implements Command.
func (LeaseLandingRights) Type() string { return "leaseLandingRights" }

// Validate implements Command.
func (x LeaseLandingRights) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	ap, ok := c.Data.World.Airport(x.Airport)
	if !ok {
		return ErrUnknownAirport
	}
	if econ.CountryOwner(c.State, ap.ISO2) == c.Airline {
		return ErrOwnCountry
	}
	if _, ok := c.State.LandingRights[state.LandingRightKey(c.Airline, x.Airport)]; ok {
		return ErrAlreadyLeased
	}
	upfront, yearly := leaseCost(c, x.Airport)
	return afford(a, upfront+yearly)
}

// Apply implements Command.
func (x LeaseLandingRights) Apply(c *Ctx) {
	upfront, yearly := leaseCost(c, x.Airport)
	ap, _ := c.Data.World.Airport(x.Airport)
	level := econ.AirportLevel(c.State, ap)
	c.Actor().Book(state.CatInvest, -upfront)
	c.Actor().Book(state.CatLeases, -yearly)
	c.State.LandingRights[state.LandingRightKey(c.Airline, x.Airport)] = &state.LandingRight{
		AirlineID:        c.Airline,
		IATA:             x.Airport,
		YearlyLeaseCents: yearly,
		ExpiresTick:      c.State.Tick + state.TicksPerYear,
		DeparturesCap:    econ.Level(&c.Data.Content, level).LeasedDeparturesCap,
	}
}

func leaseCost(c *Ctx, iata string) (upfront, yearly int64) {
	ap, _ := c.Data.World.Airport(iata)
	country, _ := c.Data.World.Country(ap.ISO2)
	upfront = econ.LandingRightsUpfront(&c.Data.Content, country, econ.AirportLevel(c.State, ap))
	return upfront, econ.LandingRightsYearly(&c.Data.Content, upfront)
}

// EndLandingRights gives up landing rights at once, without a refund.
type EndLandingRights struct {
	Airport string `json:"airport"` // IATA
}

// Type implements Command.
func (EndLandingRights) Type() string { return "endLandingRights" }

// Validate implements Command.
func (x EndLandingRights) Validate(c *Ctx) error {
	if _, err := active(c); err != nil {
		return err
	}
	if _, ok := c.State.LandingRights[state.LandingRightKey(c.Airline, x.Airport)]; !ok {
		return ErrNoLandingRights
	}
	if routesAt(c.State, c.Airline, x.Airport) > 0 {
		return ErrRouteUsesIt
	}
	return nil
}

// Apply implements Command.
func (x EndLandingRights) Apply(c *Ctx) {
	delete(c.State.LandingRights, state.LandingRightKey(c.Airline, x.Airport))
}
