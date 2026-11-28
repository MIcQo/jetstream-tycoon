package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// ErrCountryOwned is returned when buying a country someone already owns.
// Owned countries change hands only through buyout offers (M8.5).
var ErrCountryOwned = newError("errors.cmd.country_owned")

// BuyCountry buys an unowned country at its price (TECH_DESIGN §7.0). The owner
// can upgrade its airports and earns a share of other airlines' fees there.
type BuyCountry struct {
	Country string `json:"country"` // ISO2
}

// Type implements Command.
func (BuyCountry) Type() string { return "buyCountry" }

// Validate implements Command.
func (b BuyCountry) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	country, ok := c.Data.World.Country(b.Country)
	if !ok {
		return ErrUnknownCountry
	}
	if owned, ok := c.State.Countries[b.Country]; ok && owned.OwnerID != "" {
		return ErrCountryOwned
	}
	return afford(a, econ.CountryPrice(country, c.Data.Content.Balance.Countries))
}

// Apply implements Command.
func (b BuyCountry) Apply(c *Ctx) {
	country, _ := c.Data.World.Country(b.Country)
	c.Actor().Book(state.CatCountries, -econ.CountryPrice(country, c.Data.Content.Balance.Countries))
	c.State.Countries[b.Country] = &state.Country{ISO2: b.Country, OwnerID: c.Airline, PurchasedTick: c.State.Tick}
}
