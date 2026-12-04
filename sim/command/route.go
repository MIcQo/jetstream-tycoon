package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Route errors.
var (
	ErrSameAirport     = newError("errors.cmd.same_airport")
	ErrRouteTooShort   = newError("errors.cmd.route_too_short")
	ErrNoAccess        = newError("errors.cmd.no_access")
	ErrRouteExists     = newError("errors.cmd.route_exists")
	ErrNoRouteSlot     = newError("errors.cmd.no_route_slot")
	ErrPriceOutOfRange = newError("errors.cmd.price_out_of_range")
	ErrRouteUsesIt     = newError("errors.cmd.route_uses_airport")
)

// Ticket prices must stay within [ref/10, ref·10] of the reference fare.
const priceRangeFactor = 10

// OpenRoute opens a route between two airports the airline may fly from: it owns
// the country and has opened the airport, or holds landing rights there. Each
// end needs a free route slot (the airport level's routeSlots, counted per
// airline). Opening is free; PriceCents 0 means the reference fare.
type OpenRoute struct {
	From          string `json:"from"`
	To            string `json:"to"`
	PriceCents    int64  `json:"priceCents,omitempty"`    // economy; 0 = reference fare
	PriceBizCents int64  `json:"priceBizCents,omitempty"` // business; 0 = reference fare
}

// Type implements Command.
func (OpenRoute) Type() string { return "openRoute" }

// Validate implements Command.
func (x OpenRoute) Validate(c *Ctx) error {
	if _, err := active(c); err != nil {
		return err
	}
	a, okA := econ.EndOf(&c.Data.World, x.From)
	b, okB := econ.EndOf(&c.Data.World, x.To)
	if !okA || !okB {
		return ErrUnknownAirport
	}
	if x.From == x.To {
		return ErrSameAirport
	}
	km := econ.RouteKm(a.Airport, b.Airport)
	if km < econ.MinRouteKm {
		return ErrRouteTooShort
	}
	if !econ.HasAccess(c.State, c.Airline, a.Airport) || !econ.HasAccess(c.State, c.Airline, b.Airport) {
		return ErrNoAccess
	}
	key := state.MarketKey(x.From, x.To)
	for _, id := range state.SortedKeys(c.State.Routes) {
		if r := c.State.Routes[id]; r.AirlineID == c.Airline && state.MarketKey(r.From, r.To) == key {
			return ErrRouteExists
		}
	}
	for _, end := range []econ.End{a, b} {
		slots := econ.Level(&c.Data.Content, econ.AirportLevel(c.State, end.Airport)).RouteSlots
		if routesAt(c.State, c.Airline, end.Airport.IATA) >= slots {
			return ErrNoRouteSlot
		}
	}
	return checkPrices(c, km, econ.WealthAvg(a, b), x.PriceCents, x.PriceBizCents)
}

// checkPrices checks the given (non-zero) fares against each class's reference.
func checkPrices(c *Ctx, km int, wealth float64, eco, biz int64) error {
	if eco != 0 {
		if err := checkPrice(econ.RefPriceClass(&c.Data.Content, km, wealth, econ.Eco), eco); err != nil {
			return err
		}
	}
	if biz != 0 {
		return checkPrice(econ.RefPriceClass(&c.Data.Content, km, wealth, econ.Biz), biz)
	}
	return nil
}

// Apply implements Command.
func (x OpenRoute) Apply(c *Ctx) {
	a, _ := econ.EndOf(&c.Data.World, x.From)
	b, _ := econ.EndOf(&c.Data.World, x.To)
	km := econ.RouteKm(a.Airport, b.Airport)
	wealth := econ.WealthAvg(a, b)
	price, priceBiz := x.PriceCents, x.PriceBizCents
	if price == 0 {
		price = econ.RefPriceClass(&c.Data.Content, km, wealth, econ.Eco)
	}
	if priceBiz == 0 {
		priceBiz = econ.RefPriceClass(&c.Data.Content, km, wealth, econ.Biz)
	}
	id := c.State.NewID("rt")
	c.State.Routes[id] = &state.Route{
		ID: id, AirlineID: c.Airline, From: x.From, To: x.To,
		PriceEcoCents: price, PriceBizCents: priceBiz,
		PlaneIDs: []state.ID{}, OpenedTick: c.State.Tick, Km: km,
	}
	key := state.MarketKey(x.From, x.To)
	if _, ok := c.State.Markets[key]; !ok {
		c.State.Markets[key] = &state.Market{Key: key, LastShares: map[state.AirlineID]float64{}}
	}
}

func checkPrice(ref, price int64) error {
	if price <= 0 || price*priceRangeFactor < ref || price > ref*priceRangeFactor {
		return ErrPriceOutOfRange
	}
	return nil
}

// routesAt counts the airline's routes that start or end at an airport.
func routesAt(s *state.State, airline state.AirlineID, iata string) int {
	n := 0
	for _, id := range state.SortedKeys(s.Routes) {
		if r := s.Routes[id]; r.AirlineID == airline && (r.From == iata || r.To == iata) {
			n++
		}
	}
	return n
}

// ownRoute returns one of the acting airline's routes.
func ownRoute(c *Ctx, id state.ID) (*state.Route, error) {
	if _, err := active(c); err != nil {
		return nil, err
	}
	r, ok := c.State.Routes[id]
	if !ok || r.AirlineID != c.Airline {
		return nil, ErrUnknownRoute
	}
	return r, nil
}

// CloseRoute closes a route. Its planes become unassigned; a plane in the air
// finishes its flight first.
type CloseRoute struct {
	Route state.ID `json:"route"`
}

// Type implements Command.
func (CloseRoute) Type() string { return "closeRoute" }

// Validate implements Command.
func (x CloseRoute) Validate(c *Ctx) error {
	_, err := ownRoute(c, x.Route)
	return err
}

// Apply implements Command.
func (x CloseRoute) Apply(c *Ctx) {
	r := c.State.Routes[x.Route]
	for _, id := range r.PlaneIDs {
		if p, ok := c.State.Planes[id]; ok {
			p.RouteID = ""
		}
	}
	delete(c.State.Routes, x.Route)
	key := state.MarketKey(r.From, r.To)
	for _, id := range state.SortedKeys(c.State.Routes) {
		if o := c.State.Routes[id]; state.MarketKey(o.From, o.To) == key {
			return
		}
	}
	delete(c.State.Markets, key)
}

// SetPrice sets a route's fares. A class whose price is 0 keeps its fare.
type SetPrice struct {
	Route         state.ID `json:"route"`
	PriceCents    int64    `json:"priceCents,omitempty"`    // economy
	PriceBizCents int64    `json:"priceBizCents,omitempty"` // business
}

// Type implements Command.
func (SetPrice) Type() string { return "setPrice" }

// Validate implements Command.
func (x SetPrice) Validate(c *Ctx) error {
	r, err := ownRoute(c, x.Route)
	if err != nil {
		return err
	}
	if x.PriceCents == 0 && x.PriceBizCents == 0 {
		return ErrPriceOutOfRange
	}
	a, _ := econ.EndOf(&c.Data.World, r.From)
	b, _ := econ.EndOf(&c.Data.World, r.To)
	return checkPrices(c, r.Km, econ.WealthAvg(a, b), x.PriceCents, x.PriceBizCents)
}

// Apply implements Command.
func (x SetPrice) Apply(c *Ctx) {
	r := c.State.Routes[x.Route]
	if x.PriceCents != 0 {
		r.PriceEcoCents = x.PriceCents
	}
	if x.PriceBizCents != 0 {
		r.PriceBizCents = x.PriceBizCents
	}
}
