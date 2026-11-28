package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Airport command errors.
var (
	ErrUnknownAirport  = newError("errors.cmd.unknown_airport")
	ErrNotCountryOwner = newError("errors.cmd.not_country_owner")
	ErrAirportActive   = newError("errors.cmd.airport_active")
	ErrAirportInactive = newError("errors.cmd.airport_inactive")
	ErrMaxAirportLevel = newError("errors.cmd.max_airport_level")
)

// ownedAirport checks that the acting airline owns the airport's country.
func ownedAirport(c *Ctx, iata string) (*state.Airline, content.Airport, error) {
	a, err := active(c)
	if err != nil {
		return nil, content.Airport{}, err
	}
	ap, ok := c.Data.World.Airport(iata)
	if !ok {
		return nil, content.Airport{}, ErrUnknownAirport
	}
	if econ.CountryOwner(c.State, ap.ISO2) != c.Airline {
		return nil, content.Airport{}, ErrNotCountryOwner
	}
	return a, ap, nil
}

// ActivateAirport opens an airport in a country the airline owns for operations
// (M3.3). It costs the level's activation price once; upkeep then runs daily.
type ActivateAirport struct {
	Airport string `json:"airport"` // IATA
}

// Type implements Command.
func (ActivateAirport) Type() string { return "activateAirport" }

// Validate implements Command.
func (x ActivateAirport) Validate(c *Ctx) error {
	a, ap, err := ownedAirport(c, x.Airport)
	if err != nil {
		return err
	}
	if econ.AirportActive(c.State, x.Airport) {
		return ErrAirportActive
	}
	return afford(a, econ.Level(&c.Data.Content, econ.AirportLevel(c.State, ap)).ActivateCostCents)
}

// Apply implements Command.
func (x ActivateAirport) Apply(c *Ctx) {
	ap, _ := c.Data.World.Airport(x.Airport)
	level := econ.AirportLevel(c.State, ap)
	c.Actor().Book(state.CatAirports, -econ.Level(&c.Data.Content, level).ActivateCostCents)
	st := airportState(c.State, ap)
	st.Level, st.Active = level, true
}

// UpgradeAirport raises an active airport in an owned country by one level,
// up to the highest level. Only the owner can go above the base level, and an
// airport never drops below it (TECH_DESIGN §4).
type UpgradeAirport struct {
	Airport string `json:"airport"` // IATA
}

// Type implements Command.
func (UpgradeAirport) Type() string { return "upgradeAirport" }

// Validate implements Command.
func (x UpgradeAirport) Validate(c *Ctx) error {
	a, ap, err := ownedAirport(c, x.Airport)
	if err != nil {
		return err
	}
	if !econ.AirportActive(c.State, x.Airport) {
		return ErrAirportInactive
	}
	level := econ.AirportLevel(c.State, ap)
	if level >= econ.MaxAirportLevel(&c.Data.Content) {
		return ErrMaxAirportLevel
	}
	return afford(a, econ.Level(&c.Data.Content, level+1).UpgradeCostCents)
}

// Apply implements Command.
func (x UpgradeAirport) Apply(c *Ctx) {
	ap, _ := c.Data.World.Airport(x.Airport)
	st := airportState(c.State, ap)
	cost := econ.Level(&c.Data.Content, econ.AirportLevel(c.State, ap)+1).UpgradeCostCents
	c.Actor().Book(state.CatAirports, -cost)
	st.Level++
	st.InvestedCents += cost
}

// airportState returns the airport's state entry, creating it at the base level.
func airportState(s *state.State, ap content.Airport) *state.Airport {
	st, ok := s.Airports[ap.IATA]
	if !ok {
		st = &state.Airport{IATA: ap.IATA, Level: ap.BaseLevel}
		s.Airports[ap.IATA] = st
	}
	if st.Level == 0 {
		st.Level = ap.BaseLevel
	}
	return st
}
