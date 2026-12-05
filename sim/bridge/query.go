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
//	{"type":"routeForecast","from","to","route"?,"priceCents"?,"priceBizCents"?} → RouteForecast
//	{"type":"loanOffer","amountCents"?,"weeks"?}         → LoanOffer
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
		PriceBiz   int64           `json:"priceBizCents"`
		Route      state.ID        `json:"route"`
		Amount     int64           `json:"amountCents"`
		Weeks      int             `json:"weeks"`
	}
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return "", fmt.Errorf("query: %w", err)
	}
	switch req.Type {
	case "catalog":
		c := &s.engine.Data.Content
		cat := Catalog{Planes: c.Planes, AirportLevels: c.AirportLevels, Events: make([]EventInfo, len(c.Events)), Tutorial: c.Tutorial}
		for i, e := range c.Events {
			cat.Events[i] = EventInfo{ID: e.ID, Kind: e.Kind}
			for _, ch := range e.Choices {
				cat.Events[i].Choices = append(cat.Events[i].Choices, ch.ID)
			}
		}
		for _, m := range c.Milestones {
			cat.Milestones = append(cat.Milestones, m.ID)
		}
		return marshal(cat)
	case "quote":
		return marshal(s.quote(req.Command))
	case "loanOffer":
		return marshal(s.loanOffer(req.Amount, req.Weeks))
	case "routeForecast":
		return marshal(s.routeForecast(forecastReq{From: req.From, To: req.To, Route: req.Route, PriceCents: req.PriceCents, PriceBizCents: req.PriceBiz}))
	}
	return "", fmt.Errorf("query: unknown type %q", req.Type)
}

// Catalog is the static content the UI lists in its buy flows.
type Catalog struct {
	Planes        []content.PlaneModel   `json:"planes"`
	AirportLevels []content.AirportLevel `json:"airportLevels"`
	Events        []EventInfo            `json:"events"`
	Milestones    []string               `json:"milestones"` // IDs, in content order
	Tutorial      []content.TutorialStep `json:"tutorial"`
}

// EventInfo is what the UI needs to show an event prompt: its choices, in
// order. Outcomes and their chances stay hidden.
type EventInfo struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Choices []string `json:"choices"`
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

// RouteForecast is the forecast for a route the player has or might open,
// at the given fares, for the next full game day (econ.RouteForecast), with
// the market's competitors and its 12-month demand outlook.
type RouteForecast struct {
	OK            bool    `json:"ok"`
	Km            int     `json:"km"`
	RefPriceCents int64   `json:"refPriceCents"`
	PriceCents    int64   `json:"priceCents"`
	DemandPerDay  float64 `json:"demandPerDay"` // economy, both directions
	Share         float64 `json:"share"`        // economy

	Forecast    econ.Forecast       `json:"forecast"`
	Competitors []Competitor        `json:"competitors"`
	Outlook     []econ.MonthOutlook `json:"outlook"`
}

// Competitor is another seller on the market: an airline's route or a
// background carrier (Airline empty, Name its i18n-free id).
type Competitor struct {
	Airline       state.AirlineID `json:"airline,omitempty"`
	Carrier       string          `json:"carrier,omitempty"`
	PriceEcoCents int64           `json:"priceEcoCents"`
	PriceBizCents int64           `json:"priceBizCents"`
	SeatsPerDay   int             `json:"seatsPerDay"`
	Share         float64         `json:"share"` // economy, at the player's tried fares
}

type forecastReq struct {
	From, To      string
	Route         state.ID
	PriceCents    int64
	PriceBizCents int64
}

func (s *Session) routeForecast(q forecastReq) RouteForecast {
	st, data := s.engine.State, s.engine.Data
	c, w := &data.Content, &data.World
	r := &state.Route{ID: "forecast", AirlineID: state.PlayerID, From: q.From, To: q.To}
	if q.Route != "" {
		existing, ok := st.Routes[q.Route]
		if !ok || existing.AirlineID != state.PlayerID {
			return RouteForecast{}
		}
		copied := *existing
		r = &copied
	}
	a, okA := econ.EndOf(w, r.From)
	b, okB := econ.EndOf(w, r.To)
	if !okA || !okB || r.From == r.To {
		return RouteForecast{}
	}
	if r.Km == 0 {
		r.Km = econ.RouteKm(a.Airport, b.Airport)
	}
	wealth := econ.WealthAvg(a, b)
	if q.PriceCents > 0 {
		r.PriceEcoCents = q.PriceCents
	} else if r.PriceEcoCents <= 0 {
		r.PriceEcoCents = econ.RefPriceClass(c, r.Km, wealth, econ.Eco)
	}
	if q.PriceBizCents > 0 {
		r.PriceBizCents = q.PriceBizCents
	} else if r.PriceBizCents <= 0 {
		r.PriceBizCents = econ.RefPriceClass(c, r.Km, wealth, econ.Biz)
	}

	key := state.MarketKey(r.From, r.To)
	var others []*state.Route
	for _, id := range state.SortedKeys(st.Routes) {
		o := st.Routes[id]
		if id != r.ID && state.MarketKey(o.From, o.To) == key {
			others = append(others, o)
		}
	}
	var bg []state.BackgroundCarrier
	if m, ok := st.Markets[key]; ok {
		bg = m.Background
	}
	from := (st.Day() + 1) * state.TicksPerDay
	f := econ.RouteForecast(st, c, w, econ.ForecastInput{
		Route: r, Others: others, Bg: bg, Start: st.Tick, From: from, To: from + state.TicksPerDay - 1,
	})

	all := append([]*state.Route{r}, others...)
	shares := econ.MarketSharesAll(st, c, w, all, bg, a, b, econ.Eco)
	comps := make([]Competitor, 0, len(others)+len(bg))
	for i, o := range others {
		seats := econ.Offer(st, c.Plane, o, c.Balance.Flights.TurnaroundTicks, st.Tick, from+state.TicksPerDay-1, from)
		comps = append(comps, Competitor{
			Airline: o.AirlineID, PriceEcoCents: o.PriceEcoCents, PriceBizCents: o.PriceBizCents,
			SeatsPerDay: seats.EcoOut + seats.EcoBack + seats.BizOut + seats.BizBack, Share: shares[1+i],
		})
	}
	for i, carrier := range bg {
		comps = append(comps, Competitor{
			Carrier: carrier.ID, PriceEcoCents: carrier.PriceEcoCents, PriceBizCents: carrier.PriceBizCents,
			SeatsPerDay: carrier.SeatsPerDay, Share: shares[1+len(others)+i],
		})
	}
	return RouteForecast{
		OK: true, Km: r.Km, RefPriceCents: f.RefEcoCents, PriceCents: r.PriceEcoCents,
		DemandPerDay: f.Eco.Demand, Share: f.Eco.Share,
		Forecast: f, Competitors: comps, Outlook: econ.Outlook(c, a, b, r.Km, st.Day()),
	}
}

// LoanOffer is what the bank offers the player now (M8.1): the rate for its
// credit score, the loan limits and, for an amount and term, the weekly
// instalment.
type LoanOffer struct {
	OK              bool    `json:"ok"` // the credit score allows a loan
	CreditScore     int     `json:"creditScore"`
	AnnualRate      float64 `json:"annualRate"`
	MinCents        int64   `json:"minCents"`
	MaxCents        int64   `json:"maxCents"` // the room under the debt limit
	MinWeeks        int     `json:"minWeeks"`
	MaxWeeks        int     `json:"maxWeeks"`
	InstalmentCents int64   `json:"instalmentCents"`
}

func (s *Session) loanOffer(amount int64, weeks int) LoanOffer {
	p := s.engine.State.Player()
	f := s.engine.Data.Content.Balance.Finance
	if p == nil {
		return LoanOffer{}
	}
	rate, ok := econ.LoanRate(f, p.CreditScore)
	o := LoanOffer{
		OK: ok, CreditScore: p.CreditScore, AnnualRate: rate, MinCents: f.MinLoanCents,
		MaxCents: max(0, command.DebtRoom(s.engine.CommandCtx(state.PlayerID), state.PlayerID)),
		MinWeeks: f.MinLoanWeeks, MaxWeeks: f.MaxLoanWeeks,
	}
	if ok && amount > 0 && weeks > 0 {
		o.InstalmentCents = econ.Instalment(amount, rate, weeks)
	}
	return o
}
