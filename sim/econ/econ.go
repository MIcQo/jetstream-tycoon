// Package econ holds the economy formulas of TECH_DESIGN §7 as pure functions of
// content and state. Commands and systems share them, so a price shown in the UI
// is exactly the price charged.
package econ

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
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
