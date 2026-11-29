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

// LandingRightsUpfront is the one-off price of landing rights at an airport:
// countryPrice · share, where the share grows linearly with the airport level
// from upfrontShareMin (level 1) to upfrontShareMax (top level) (TECH_DESIGN
// §7.1). It is never below the level's activation cost, so cheap or empty
// countries don't give free access.
func LandingRightsUpfront(c *content.Content, country content.Country, level int) int64 {
	b := c.Balance.Leases
	top := MaxAirportLevel(c)
	share := b.UpfrontShareMin
	if top > 1 {
		share += float64((b.UpfrontShareMax-b.UpfrontShareMin)*float64(level-1)) / float64(top-1)
	}
	upfront := detmath.RoundCents(float64(float64(CountryPrice(country, c.Balance.Countries)) * share))
	return max(upfront, Level(c, level).ActivateCostCents)
}

// LandingRightsYearly is the yearly lease: yearlyLeaseShare · upfront.
func LandingRightsYearly(c *content.Content, upfront int64) int64 {
	return detmath.RoundCents(float64(float64(upfront) * c.Balance.Leases.YearlyLeaseShare))
}

// HasAccess reports whether an airline may fly from an airport: it owns the
// country and has opened the airport, or it holds unexpired landing rights there.
func HasAccess(s *state.State, airline state.AirlineID, a content.Airport) bool {
	if CountryOwner(s, a.ISO2) == airline {
		return AirportActive(s, a.IATA)
	}
	lr, ok := s.LandingRights[state.LandingRightKey(airline, a.IATA)]
	return ok && s.Tick < lr.ExpiresTick
}

// RouteKm is the great-circle distance between two airports in whole km.
func RouteKm(a, b content.Airport) int {
	return int(detmath.GreatCircleKm(a.Lat, a.Lon, b.Lat, b.Lon) + 0.5)
}

// PlaneResale is what a plane sells for (TECH_DESIGN §7.0):
// price · (1 + 0.1·(level − 1)) · depFactor · condition. A level-1 plane counts
// no upgrade bonus, so a new plane never sells above its price.
func PlaneResale(m content.PlaneModel, p *state.Plane) int64 {
	bonus := 1 + float64(0.1*float64(p.Level-1))
	return detmath.RoundCents(float64(float64(float64(float64(m.PriceCents)*bonus)*p.DepFactor) * p.Condition))
}

// NetWorth is cash + resale value of planes + 0.8 · price of owned countries +
// 0.5 · upgrade spending at airports in owned countries − loan balances
// (TECH_DESIGN §7.0).
func NetWorth(s *state.State, c *content.Content, w *content.World, airline state.AirlineID) int64 {
	a, ok := s.Airlines[airline]
	if !ok {
		return 0
	}
	total := a.CashCents
	for _, id := range state.SortedKeys(s.Planes) {
		if p := s.Planes[id]; p.AirlineID == airline {
			if m, ok := c.Plane(p.ModelID); ok {
				total += PlaneResale(m, p)
			}
		}
	}
	for _, iso := range state.SortedKeys(s.Countries) {
		if s.Countries[iso].OwnerID != airline {
			continue
		}
		if country, ok := w.Country(iso); ok {
			total += detmath.RoundCents(float64(float64(CountryPrice(country, c.Balance.Countries)) * 0.8))
		}
	}
	for _, iata := range state.SortedKeys(s.Airports) {
		ap := s.Airports[iata]
		if info, ok := w.Airport(iata); ok && CountryOwner(s, info.ISO2) == airline {
			total += ap.InvestedCents / 2
		}
	}
	for _, id := range state.SortedKeys(s.Loans) {
		if l := s.Loans[id]; l.AirlineID == airline {
			total -= l.BalanceCents
		}
	}
	return total
}

// PlaneUpkeep is a plane's daily maintenance:
// upkeepDay · (1 + age/maxAge) · (2 − condition) (TECH_DESIGN §7.0).
func PlaneUpkeep(m content.PlaneModel, p *state.Plane) float64 {
	age := float64(p.AgeDays) / float64(max(1, m.MaxAgeDays))
	return float64(float64(float64(m.UpkeepDayCents)*float64(1+age)) * float64(2-p.Condition))
}

// CountryIdle reports whether an owned country is idle: bought more than
// activeServiceDays ago and with no departure of its owner from any of its
// airports in that time. Only idle countries cost upkeep (TECH_DESIGN §7.0:
// "owning idle countries costs money").
func CountryIdle(s *state.State, w *content.World, iso string, activeDays int) bool {
	c, ok := s.Countries[iso]
	if !ok || c.OwnerID == "" {
		return false
	}
	window := int64(activeDays * state.TicksPerDay)
	if s.Tick-c.PurchasedTick <= window {
		return false
	}
	for _, iata := range state.SortedKeys(s.Airports) {
		ap := s.Airports[iata]
		if info, ok := w.Airport(iata); ok && info.ISO2 == iso && ap.OwnerDepartedTick > 0 && s.Tick-ap.OwnerDepartedTick <= window {
			return false
		}
	}
	return true
}
