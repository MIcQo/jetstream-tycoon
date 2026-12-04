package econ

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// MinRouteKm is the shortest route (as tools/datagen's candidate pairs).
const MinRouteKm = 100

// End is one end of a market: the airport with its city and country.
type End struct {
	Airport content.Airport
	City    content.City
	Country content.Country
}

// EndOf looks up an airport's city and country. ok is false for an unknown airport.
func EndOf(w *content.World, iata string) (End, bool) {
	a, ok := w.Airport(iata)
	if !ok {
		return End{}, false
	}
	city, _ := w.City(a.CityID)
	country, _ := w.Country(a.ISO2)
	return End{Airport: a, City: city, Country: country}, true
}

// WealthAvg is the mean of the two countries' wealth (already clamped by datagen).
func WealthAvg(a, b End) float64 {
	return float64(a.Country.Stats.Wealth+b.Country.Stats.Wealth) / 2
}

func sizeFactor(d content.DemandBalance, a content.Airport) float64 {
	if a.Size == "medium" {
		return d.MediumAirportShare
	}
	return 1
}

// BaseDemand is the daily O–D demand in passengers, both directions together
// (TECH_DESIGN §7.0):
//
//	d0 · popFactor_A · popFactor_B / km^0.8 · wealthAvg · size_A · size_B
func BaseDemand(c *content.Content, a, b End, km int) float64 {
	d := c.Balance.Demand
	if km < 1 {
		km = 1
	}
	distFactor := detmath.Pow(float64(km), 0.8)
	v := float64(float64(float64(d.D0*a.City.PopFactor)*b.City.PopFactor) / distFactor)
	v = float64(float64(float64(v*WealthAvg(a, b))*sizeFactor(d, a.Airport)) * sizeFactor(d, b.Airport))
	return detmath.Finite(v, "base_demand")
}

// DemandMods is the demand modifier for a market. A market has two ends, each
// evaluated with its airport and country (and global modifiers); the result is
// the geometric mean of the two, so a global modifier counts once and a
// modifier on one end counts half (in log terms).
func DemandMods(s *state.State, a, b End) float64 {
	ma := effects.Apply(s, effects.StatDemand, 1, effects.Target{Country: a.Airport.ISO2, Airport: a.Airport.IATA})
	mb := effects.Apply(s, effects.StatDemand, 1, effects.Target{Country: b.Airport.ISO2, Airport: b.Airport.IATA})
	return detmath.Sqrt(float64(ma * mb))
}

// Demand is today's O–D demand per day for a market, both directions together.
func Demand(s *state.State, c *content.Content, a, b End, km int) float64 {
	return float64(BaseDemand(c, a, b, km) * DemandMods(s, a, b))
}

// Class is a fare class.
type Class int

// Fare classes.
const (
	Eco Class = iota
	Biz
)

// BusinessShare is the business part of a market's demand: from
// businessShareMin to businessShareMax by the two countries' average business
// profile (0–1) (TECH_DESIGN §7.1).
func BusinessShare(c *content.Content, a, b End) float64 {
	d := c.Balance.Demand
	profile := (a.Country.Stats.Business + b.Country.Stats.Business) / 2
	return d.BusinessShareMin + float64((d.BusinessShareMax-d.BusinessShareMin)*detmath.Clamp(profile, 0, 1))
}

// BusinessMods is the season's business-class multiplier for a market: the
// geometric mean of the two ends' businessDemand modifiers (as DemandMods).
func BusinessMods(s *state.State, a, b End) float64 {
	ma := effects.Apply(s, effects.StatBusinessDemand, 1, effects.Target{Country: a.Airport.ISO2, Airport: a.Airport.IATA})
	mb := effects.Apply(s, effects.StatBusinessDemand, 1, effects.Target{Country: b.Airport.ISO2, Airport: b.Airport.IATA})
	return detmath.Sqrt(float64(ma * mb))
}

// ClassDemand splits a market's daily demand into economy and business:
// D_biz = D · businessShare · businessMods (at most D), D_eco = D − D_biz.
func ClassDemand(s *state.State, c *content.Content, a, b End, km int) (eco, biz float64) {
	d := Demand(s, c, a, b, km)
	biz = min(d, float64(float64(d*BusinessShare(c, a, b))*BusinessMods(s, a, b)))
	return d - biz, biz
}

// RefPrice is the reference economy fare: ($25 + $0.09/km) · wealthAvg, in cents.
func RefPrice(c *content.Content, km int, wealthAvg float64) int64 {
	p := c.Balance.Pricing
	return detmath.RoundCents(float64(float64(float64(p.RefBaseCents)+float64(p.RefPerKmCents*float64(km))) * wealthAvg))
}

// RefPriceClass is the reference fare of a class: business is bizMultiplier ×
// the economy fare.
func RefPriceClass(c *content.Content, km int, wealthAvg float64, class Class) int64 {
	ref := RefPrice(c, km, wealthAvg)
	if class == Biz {
		return detmath.RoundCents(float64(float64(ref) * c.Balance.Pricing.BizMultiplier))
	}
	return ref
}

// Elasticity of a class's price factor.
func Elasticity(p content.PricingBalance, class Class) float64 {
	if class == Biz {
		return p.ElasticityBiz
	}
	return p.ElasticityEco
}

// PriceFactor is clamp((ref/price)^elasticity, min, max): cheaper than the
// reference attracts more passengers.
func PriceFactor(p content.PricingBalance, ref, price int64, elasticity float64) float64 {
	if price <= 0 {
		return p.PriceFactorMax
	}
	x := float64(ref) / float64(price)
	return detmath.Clamp(detmath.Pow(x, elasticity), p.PriceFactorMin, p.PriceFactorMax)
}

// ServiceFactor is base + w_c·avgCondition + w_l·avgPlaneLevel + w_a·airportLevel.
func ServiceFactor(sb content.ServiceBalance, avgCondition, avgPlaneLevel, airportLevel float64) float64 {
	return sb.Base + float64(sb.ConditionWeight*avgCondition) + float64(sb.PlaneLevelWeight*avgPlaneLevel) + float64(sb.AirportLevelWeight*airportLevel)
}

// ServiceFactorClass weighs the non-constant part businessMultiplier times for
// business passengers, who care more about the product.
func ServiceFactorClass(sb content.ServiceBalance, avgCondition, avgPlaneLevel, airportLevel float64, class Class) float64 {
	v := ServiceFactor(sb, avgCondition, avgPlaneLevel, airportLevel)
	if class == Biz {
		return sb.Base + float64((v-sb.Base)*sb.BusinessMultiplier)
	}
	return v
}

// RepFactor is 0.5 + reputation/100.
func RepFactor(reputation float64) float64 { return 0.5 + reputation/100 }

// RouteFleet returns the average condition and level of a route's planes
// (1 and 1 when it has none).
func RouteFleet(s *state.State, r *state.Route) (avgCondition, avgLevel float64) {
	if len(r.PlaneIDs) == 0 {
		return 1, 1
	}
	for _, id := range r.PlaneIDs {
		if p, ok := s.Planes[id]; ok {
			avgCondition += p.Condition
			avgLevel += float64(p.Level)
		}
	}
	n := float64(len(r.PlaneIDs))
	return avgCondition / n, avgLevel / n
}

// Attractiveness of an airline's route in economy class (TECH_DESIGN §7.0):
// priceFactor · serviceFactor · repFactor · modifiers.
func Attractiveness(s *state.State, c *content.Content, w *content.World, r *state.Route) float64 {
	return AttractivenessClass(s, c, w, r, Eco)
}

// AttractivenessClass is a route's attractiveness in a fare class, with that
// class's fare, reference fare, elasticity and service weight.
func AttractivenessClass(s *state.State, c *content.Content, w *content.World, r *state.Route, class Class) float64 {
	a, okA := EndOf(w, r.From)
	b, okB := EndOf(w, r.To)
	airline := s.Airlines[r.AirlineID]
	if !okA || !okB || airline == nil {
		return 0
	}
	ref := RefPriceClass(c, r.Km, WealthAvg(a, b), class)
	price := r.PriceEcoCents
	if class == Biz {
		price = r.PriceBizCents
	}
	pf := PriceFactor(c.Balance.Pricing, ref, price, Elasticity(c.Balance.Pricing, class))
	cond, lvl := RouteFleet(s, r)
	apLevel := float64(AirportLevel(s, a.Airport)+AirportLevel(s, b.Airport)) / 2
	sf := ServiceFactorClass(c.Balance.Service, cond, lvl, apLevel, class)
	mods := effects.Apply(s, effects.StatAttractiveness, 1, effects.Target{Airline: string(r.AirlineID), Route: string(r.ID)})
	v := float64(float64(float64(pf*sf)*RepFactor(airline.Reputation)) * mods)
	return detmath.Finite(v, "attractiveness")
}

// Shares splits a market between competitors by attractiveness:
// A_i / ΣA when there are several, and min(1, A) for a single one (TECH_DESIGN §7.1).
func Shares(attractiveness []float64) []float64 {
	out := make([]float64, len(attractiveness))
	if len(attractiveness) == 1 {
		out[0] = min(1, attractiveness[0])
		return out
	}
	total := 0.0
	for _, a := range attractiveness {
		total += a
	}
	if total <= 0 {
		return out
	}
	for i, a := range attractiveness {
		out[i] = a / total
	}
	return out
}
