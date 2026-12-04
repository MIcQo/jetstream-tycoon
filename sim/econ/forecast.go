package econ

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// ClassForecast is one fare class of a route forecast.
type ClassForecast struct {
	Demand       float64 `json:"demand"`       // market demand per day, both directions
	Share        float64 `json:"share"`        // the route's share of it
	Pax          int     `json:"pax"`          // passengers per day the route would carry
	Seats        int     `json:"seats"`        // seats offered per day
	LoadFactor   float64 `json:"loadFactor"`   // pax / seats (0 without seats)
	RevenueCents int64   `json:"revenueCents"` // pax × fare
}

// Forecast is what a route would do over one full game day at given fares:
// the same demand, shares and capacity the Demand system uses, and the costs
// the Flights and Economy systems would book, if every flight went to plan.
type Forecast struct {
	Km           int           `json:"km"`
	RefEcoCents  int64         `json:"refEcoCents"`
	RefBizCents  int64         `json:"refBizCents"`
	PriceEco     int64         `json:"priceEcoCents"`
	PriceBiz     int64         `json:"priceBizCents"`
	Eco          ClassForecast `json:"eco"`
	Biz          ClassForecast `json:"biz"`
	Flights      int           `json:"flights"`
	RevenueCents int64         `json:"revenueCents"`
	FuelCents    int64         `json:"fuelCents"`
	FeesCents    int64         `json:"feesCents"`
	UpkeepCents  int64         `json:"upkeepCents"`
	ProfitCents  int64         `json:"profitCents"`
}

// ForecastInput describes the route to forecast and the window.
type ForecastInput struct {
	Route  *state.Route              // with the fares to try; its planes give the capacity
	Others []*state.Route            // other airlines' routes on the same pair
	Bg     []state.BackgroundCarrier // the market's background carriers
	// The plane schedule is simulated from Start and counted for [From, To].
	Start, From, To int64
}

// RouteForecast forecasts one route for one window (TECH_DESIGN §7.4).
func RouteForecast(s *state.State, c *content.Content, w *content.World, in ForecastInput) Forecast {
	r := in.Route
	a, okA := EndOf(w, r.From)
	b, okB := EndOf(w, r.To)
	if !okA || !okB {
		return Forecast{}
	}
	wealth := WealthAvg(a, b)
	f := Forecast{
		Km: r.Km, PriceEco: r.PriceEcoCents, PriceBiz: r.PriceBizCents,
		RefEcoCents: RefPriceClass(c, r.Km, wealth, Eco), RefBizCents: RefPriceClass(c, r.Km, wealth, Biz),
	}
	routes := append([]*state.Route{r}, in.Others...)
	eco, biz := ClassDemand(s, c, a, b, r.Km)
	shareEco := MarketShares(s, c, w, routes, in.Bg, a, b, Eco)[0]
	shareBiz := MarketShares(s, c, w, routes, in.Bg, a, b, Biz)[0]
	o := Offer(s, c.Plane, r, c.Balance.Flights.TurnaroundTicks, in.Start, in.To, in.From)
	f.Flights = o.DepsOut + o.DepsBack

	class := func(d, share float64, out, back int, price int64) (ClassForecast, int, int) {
		perDir := int(float64(d*share)/2 + 0.5)
		po, pb := min(perDir, out), min(perDir, back)
		cf := ClassForecast{Demand: d, Share: share, Pax: po + pb, Seats: out + back}
		if cf.Seats > 0 {
			cf.LoadFactor = float64(cf.Pax) / float64(cf.Seats)
		}
		cf.RevenueCents = detmath.RoundCents(float64(float64(cf.Pax) * float64(price)))
		return cf, po, pb
	}
	var ecoOut, ecoBack, bizOut, bizBack int
	f.Eco, ecoOut, ecoBack = class(eco, shareEco, o.EcoOut, o.EcoBack, r.PriceEcoCents)
	f.Biz, bizOut, bizBack = class(biz, shareBiz, o.BizOut, o.BizBack, r.PriceBizCents)
	f.RevenueCents = f.Eco.RevenueCents + f.Biz.RevenueCents

	// Fuel per leg, as Flights books it.
	target := func(p *state.Plane) effects.Target {
		return effects.Target{Airline: string(r.AirlineID), Route: string(r.ID), Plane: string(p.ID)}
	}
	for _, leg := range o.Legs {
		price := float64(s.Fuel.FuelPrice() * effects.Apply(s, effects.StatFuelPrice, 1, target(leg.Plane)))
		burn := float64(float64(float64(r.Km)*leg.Model.BurnPerKm) * float64(1-PlaneEfficiency(leg.Model, leg.Plane.Level)))
		f.FuelCents += detmath.RoundCents(float64(burn * price))
	}
	// Fees at each origin: per passenger and per landing, ×1.5 for a lessee.
	fees := func(end End, pax, deps int) int64 {
		lv := Level(c, AirportLevel(s, end.Airport))
		v := float64(lv.FeePerPaxCents*int64(pax) + lv.FeePerLandingCents*int64(deps))
		if CountryOwner(s, end.Airport.ISO2) != r.AirlineID {
			v = float64(v * c.Balance.Leases.LeasedFeeMultiplier)
		}
		return detmath.RoundCents(v)
	}
	f.FeesCents = fees(a, ecoOut+bizOut, o.DepsOut) + fees(b, ecoBack+bizBack, o.DepsBack)
	// A day of upkeep for the route's planes.
	for _, pid := range r.PlaneIDs {
		p, ok := s.Planes[pid]
		if !ok {
			continue
		}
		if m, ok := c.Plane(p.ModelID); ok {
			mod := effects.Apply(s, effects.StatUpkeep, 1, effects.Target{Airline: string(r.AirlineID), Plane: string(p.ID)})
			f.UpkeepCents += detmath.RoundCents(float64(PlaneUpkeep(m, p) * mod))
		}
	}
	f.ProfitCents = f.RevenueCents - f.FuelCents - f.FeesCents - f.UpkeepCents
	return f
}

// MonthOutlook is the seasonal demand of a market in one month.
type MonthOutlook struct {
	Year   int     `json:"year"`
	Month  int     `json:"month"`
	Demand float64 `json:"demand"` // passengers per day on the 15th
}

// Outlook returns the next 12 months of a market's demand from its seasons and
// holidays (TECH_DESIGN §7.1, VISION: "12-month demand outlook"). Other
// modifiers (events) are left out: they are not known in advance.
func Outlook(c *content.Content, a, b End, km int, day int64) []MonthOutlook {
	base := BaseDemand(c, a, b, km)
	out := make([]MonthOutlook, 0, 12)
	year, month, _ := Date(day)
	for range 12 {
		mid := int64(year-1)*DaysPerYear + int64(dayOfYear(month, 15))
		fa := Season(c, a.Country, mid)
		fb := Season(c, b.Country, mid)
		out = append(out, MonthOutlook{Year: year, Month: month, Demand: float64(base * detmath.Sqrt(float64(fa.Demand*fb.Demand)))})
		month++
		if month > 12 {
			month, year = 1, year+1
		}
	}
	return out
}
