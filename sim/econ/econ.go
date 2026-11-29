// Package econ holds the economy formulas of TECH_DESIGN §7 as pure functions of
// content and state. Commands and systems share them, so a price shown in the UI
// is exactly the price charged.
package econ

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// CountryPrice is the purchase price of a country: priceK · priceBase (TECH_DESIGN §7.0).
func CountryPrice(c content.Country, b content.CountryBalance) int64 {
	return detmath.RoundCents(float64(b.PriceK * c.Stats.PriceBase))
}

// StartCash is startCash · (maxCountryPrice / homePrice)^exponent, clamped to
// [min, max] (TECH_DESIGN §7.0). A home country without a price gets the maximum.
func StartCash(w *content.World, home content.Country, b content.CountryBalance) int64 {
	homePrice := CountryPrice(home, b)
	if homePrice <= 0 {
		return b.StartCashMaxCents
	}
	var maxPrice int64
	for _, c := range w.Countries {
		maxPrice = max(maxPrice, CountryPrice(c, b))
	}
	ratio := float64(maxPrice) / float64(homePrice)
	cash := detmath.RoundCents(float64(float64(b.StartCashCents) * detmath.Pow(ratio, b.StartCashExponent)))
	return min(max(cash, b.StartCashMinCents), b.StartCashMaxCents)
}

// AirportLevel is an airport's current level: its state level once it has one,
// otherwise its real-world base level (TECH_DESIGN §4).
func AirportLevel(s *state.State, a content.Airport) int {
	if st, ok := s.Airports[a.IATA]; ok && st.Level > 0 {
		return st.Level
	}
	return a.BaseLevel
}

// Level returns the content of an airport level (1..5).
func Level(c *content.Content, level int) content.AirportLevel {
	return c.AirportLevels[level-1]
}

// MaxAirportLevel is the highest airport level in content.
func MaxAirportLevel(c *content.Content) int { return len(c.AirportLevels) }

// CountryOwner returns the owner of a country, or "" if it is unowned.
func CountryOwner(s *state.State, iso2 string) state.AirlineID {
	if c, ok := s.Countries[iso2]; ok {
		return c.OwnerID
	}
	return ""
}

// AirportActive reports whether the country owner has opened the airport.
func AirportActive(s *state.State, iata string) bool {
	a, ok := s.Airports[iata]
	return ok && a.Active
}
