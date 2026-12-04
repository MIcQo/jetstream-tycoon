package bridge

import (
	"encoding/json"
	"fmt"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Query answers read-only requests from the UI (TECH_DESIGN §3), as JSON:
//
//	{"type":"catalog"}                                   → Catalog
//	{"type":"quote","command":{...}}                     → Quote
//	{"type":"routeForecast","from","to","priceCents"?}   → RouteForecast
//
// Queries never change the running game.
func (s *Session) Query(requestJSON string) (string, error) {
	if s.engine == nil {
		return "", ErrNotStarted
	}
	var req struct {
		Type       string          `json:"type"`
		Command    json.RawMessage `json:"command"`
		From       string          `json:"from"`
		To         string          `json:"to"`
		PriceCents int64           `json:"priceCents"`
	}
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return "", fmt.Errorf("query: %w", err)
	}
	switch req.Type {
	case "catalog":
		c := &s.engine.Data.Content
		return marshal(Catalog{Planes: c.Planes, AirportLevels: c.AirportLevels})
	case "quote":
		return marshal(s.quote(req.Command))
	case "routeForecast":
		return marshal(s.routeForecast(req.From, req.To, req.PriceCents))
	}
	return "", fmt.Errorf("query: unknown type %q", req.Type)
}

// Catalog is the static content the UI lists in its buy flows.
type Catalog struct {
	Planes        []content.PlaneModel   `json:"planes"`
	AirportLevels []content.AirportLevel `json:"airportLevels"`
}

// Quote says whether the player could issue a command now and what it would do
// to cash: the command is validated, then applied to a copy of the state, so
// the amount shown is exactly what the command will cost.
type Quote struct {
	OK             bool   `json:"ok"`
	ErrorKey       string `json:"errorKey,omitempty"`
	CashDeltaCents int64  `json:"cashDeltaCents"`
}

func (s *Session) quote(raw json.RawMessage) Quote {
	c, err := command.Decode(raw)
	if err == nil {
		err = c.Validate(s.engine.CommandCtx(state.PlayerID))
	}
	if err != nil {
		return Quote{ErrorKey: errorKey(err)}
	}
	copied, err := cloneState(s.engine.State)
	if err != nil {
		return Quote{ErrorKey: "errors.cmd.unknown"}
	}
	before := copied.Player().CashCents
	c.Apply(&command.Ctx{State: copied, Data: s.engine.Data, Airline: state.PlayerID})
	return Quote{OK: true, CashDeltaCents: copied.Player().CashCents - before}
}

// cloneState deep-copies a state through its JSON form.
func cloneState(st *state.State) (*state.State, error) {
	b, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	out := state.New(0)
	return out, json.Unmarshal(b, out)
}

// RouteForecast describes a possible route for the player: its distance, the
// reference economy fare, the market's daily demand (both directions) and the
// player's share at the given price if nobody else flew it.
type RouteForecast struct {
	OK            bool    `json:"ok"`
	Km            int     `json:"km"`
	RefPriceCents int64   `json:"refPriceCents"`
	PriceCents    int64   `json:"priceCents"`
	DemandPerDay  float64 `json:"demandPerDay"`
	Share         float64 `json:"share"`
}

func (s *Session) routeForecast(from, to string, price int64) RouteForecast {
	st, data := s.engine.State, s.engine.Data
	a, okA := econ.EndOf(&data.World, from)
	b, okB := econ.EndOf(&data.World, to)
	if !okA || !okB || from == to {
		return RouteForecast{}
	}
	km := econ.RouteKm(a.Airport, b.Airport)
	ref := econ.RefPrice(&data.Content, km, econ.WealthAvg(a, b))
	if price <= 0 {
		price = ref
	}
	r := &state.Route{ID: "forecast", AirlineID: state.PlayerID, From: from, To: to, Km: km, PriceEcoCents: price}
	share := econ.Shares([]float64{econ.Attractiveness(st, &data.Content, &data.World, r)})[0]
	return RouteForecast{
		OK: true, Km: km, RefPriceCents: ref, PriceCents: price,
		DemandPerDay: econ.Demand(st, &data.Content, a, b, km), Share: share,
	}
}
