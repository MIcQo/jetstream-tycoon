package rules

import (
	"strconv"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Env is what an expression can read. Money is in cents.
type Env struct {
	Day     int                `expr:"day"`   // game day
	Month   int                `expr:"month"` // 1..12
	Airline Airline            `expr:"airline"`
	Params  map[string]string  `expr:"params"` // the event's target or the mission's parameters
	Nums    map[string]float64 `expr:"nums"`   // the params that are numbers

	HasRoute     func(a, b string) bool    `expr:"hasRoute"`     // the airline flies a–b (either way)
	DistanceKm   func(a, b string) int     `expr:"distanceKm"`   // great-circle km, 0 for unknown airports
	OwnsCountry  func(iso2 string) bool    `expr:"ownsCountry"`  // the airline owns the country
	AirportLevel func(iata string) int     `expr:"airportLevel"` // current level, 0 for unknown
	RoutePax     func(a, b string) int     `expr:"routePax"`     // the airline's passengers on a–b today
	RouteLoad    func(a, b string) float64 `expr:"routeLoad"`    // its load factor on a–b today (0 without seats)
	Rank         func() int                `expr:"rank"`         // place by net worth among airlines not bankrupt (1 = first)
}

// Airline is the facts about the airline the expression is about.
type Airline struct {
	Cash       int     `expr:"cash"`
	NetWorth   int     `expr:"netWorth"`
	Reputation float64 `expr:"reputation"`
	Routes     int     `expr:"routes"`
	Planes     int     `expr:"planes"`
	Airports   int     `expr:"airports"` // airports it can fly from: open in owned countries, or leased
	Countries  int     `expr:"countries"`
	Hubs       int     `expr:"hubs"`
	Revenue30d int     `expr:"revenue30d"` // ticket revenue of the last 30 closed days
	Profit30d  int     `expr:"profit30d"`  // operating result of the last 30 closed days
	PaxToday   int     `expr:"paxToday"`
	Debt       int     `expr:"debt"` // loan balances + overdraft
	Credit     int     `expr:"creditScore"`
	Loans      int     `expr:"loans"`
	Regions    int     `expr:"regions"`         // world regions (continents) its routes touch
	Assigned   int     `expr:"assigned"`        // planes on a route
	Rights     int     `expr:"landingRights"`   // landing rights it leases now
	Missions   int     `expr:"missions"`        // accepted missions (the player's board)
	ProfitDay  int     `expr:"profitYesterday"` // operating result of the last closed day
}

// NewEnv builds the view of an airline. params may be nil.
func NewEnv(s *state.State, c *content.Content, w *content.World, airline state.AirlineID, params map[string]string) *Env {
	a := s.Airlines[airline]
	e := &Env{Day: int(s.Day()), Params: params}
	_, e.Month, _ = econ.Date(s.Day())
	if e.Params == nil {
		e.Params = map[string]string{}
	}
	e.Nums = map[string]float64{}
	for _, k := range state.SortedKeys(e.Params) {
		if v, err := strconv.ParseFloat(e.Params[k], 64); err == nil {
			e.Nums[k] = v
		}
	}
	if a != nil {
		e.Airline = facts(s, c, w, a)
	}
	route := func(x, y string) *state.Route {
		key := state.MarketKey(x, y)
		for _, id := range state.SortedKeys(s.Routes) {
			if r := s.Routes[id]; r.AirlineID == airline && state.MarketKey(r.From, r.To) == key {
				return r
			}
		}
		return nil
	}
	e.HasRoute = func(x, y string) bool { return route(x, y) != nil }
	e.DistanceKm = func(x, y string) int {
		ax, ok1 := w.Airport(x)
		ay, ok2 := w.Airport(y)
		if !ok1 || !ok2 {
			return 0
		}
		return econ.RouteKm(ax, ay)
	}
	e.OwnsCountry = func(iso string) bool { return econ.CountryOwner(s, iso) == airline }
	e.AirportLevel = func(iata string) int {
		ap, ok := w.Airport(iata)
		if !ok {
			return 0
		}
		return econ.AirportLevel(s, ap)
	}
	e.RoutePax = func(x, y string) int {
		if r := route(x, y); r != nil {
			return r.Today.Pax
		}
		return 0
	}
	e.RouteLoad = func(x, y string) float64 {
		if r := route(x, y); r != nil && r.Today.Seats > 0 {
			return float64(r.Today.Pax) / float64(r.Today.Seats)
		}
		return 0
	}
	e.Rank = func() int {
		mine, rank := econ.NetWorth(s, c, w, airline), 1
		for _, id := range state.SortedKeys(s.Airlines) {
			o := s.Airlines[id]
			if o.ID != airline && o.Status != state.StatusBankrupt && econ.NetWorth(s, c, w, o.ID) > mine {
				rank++
			}
		}
		return rank
	}
	return e
}

func facts(s *state.State, c *content.Content, w *content.World, a *state.Airline) Airline {
	f := Airline{Cash: int(a.CashCents), Reputation: a.Reputation, Hubs: len(a.Hubs), Credit: a.CreditScore, Debt: int(econ.Debt(s, a.ID))}
	for _, id := range state.SortedKeys(s.Loans) {
		if s.Loans[id].AirlineID == a.ID {
			f.Loans++
		}
	}
	f.NetWorth = int(econ.NetWorth(s, c, w, a.ID))
	regions := map[string]bool{}
	region := func(iata string) {
		if ap, ok := w.Airport(iata); ok {
			if co, ok := w.Country(ap.ISO2); ok && co.Region != "" {
				regions[co.Region] = true
			}
		}
	}
	for _, id := range state.SortedKeys(s.Routes) {
		if r := s.Routes[id]; r.AirlineID == a.ID {
			f.Routes++
			f.PaxToday += r.Today.Pax
			region(r.From)
			region(r.To)
		}
	}
	f.Regions = len(regions)
	for _, id := range state.SortedKeys(s.Planes) {
		if p := s.Planes[id]; p.AirlineID == a.ID {
			f.Planes++
			if p.RouteID != "" {
				f.Assigned++
			}
		}
	}
	if a.ID == state.PlayerID {
		for _, id := range state.SortedKeys(s.Missions) {
			if s.Missions[id].Status == state.MissionActive {
				f.Missions++
			}
		}
	}
	for _, iso := range state.SortedKeys(s.Countries) {
		if s.Countries[iso].OwnerID == a.ID {
			f.Countries++
		}
	}
	for _, iata := range state.SortedKeys(s.Airports) {
		ap, ok := w.Airport(iata)
		if ok && s.Airports[iata].Active && econ.CountryOwner(s, ap.ISO2) == a.ID {
			f.Airports++
		}
	}
	for _, k := range state.SortedKeys(s.LandingRights) {
		if lr := s.LandingRights[k]; lr.AirlineID == a.ID && lr.ExpiresTick > s.Tick {
			f.Airports++
			f.Rights++
		}
	}
	n := len(a.History)
	if n > 0 {
		f.ProfitDay = int(a.History[n-1].OperatingCents)
	}
	for _, d := range a.History[max(0, n-30):] {
		f.Revenue30d += int(d.Flows[state.CatTickets])
		f.Profit30d += int(d.OperatingCents)
	}
	return f
}
