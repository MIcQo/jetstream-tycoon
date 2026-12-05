// Package finance holds the state changes of an airline's money trouble
// (TECH_DESIGN §8) that commands and systems share: selling a plane,
// liquidation and restructuring.
package finance

import (
	"slices"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// SellPlane sells a plane at its resale value (econ.PlaneResale): it leaves
// its route (a plane in the air is sold where it is), the money is booked as
// investment, and the plane is listed on the used market at the markup, the
// oldest listing dropped when the market is full.
func SellPlane(s *state.State, b *bundle.Bundle, p *state.Plane) int64 {
	m, _ := b.Content.Plane(p.ModelID)
	if r, ok := s.Routes[p.RouteID]; ok {
		r.PlaneIDs = slices.DeleteFunc(r.PlaneIDs, func(id state.ID) bool { return id == p.ID })
		r.Today.Day = 0 // its seats changed: Demand recomputes the pools
	}
	resale := econ.PlaneResale(m, p)
	s.Airlines[p.AirlineID].Book(state.CatInvest, resale)
	delete(s.Planes, p.ID)
	um := &s.UsedMarket
	um.Offers = append(um.Offers, state.PlaneOffer{
		ID: "s" + p.ID, ModelID: p.ModelID, Level: p.Level, AgeDays: p.AgeDays, Condition: p.Condition, DepFactor: p.DepFactor,
		PriceCents: detmath.RoundCents(float64(float64(resale) * b.Content.Balance.UsedMarket.Markup)),
	})
	if n := b.Content.Balance.UsedMarket.MaxOffers; len(um.Offers) > n {
		um.Offers = um.Offers[len(um.Offers)-n:]
	}
	return resale
}

// PlanesByValue lists an airline's planes, lowest resale value first (ties by ID).
func PlanesByValue(s *state.State, b *bundle.Bundle, airline state.AirlineID) []*state.Plane {
	var ps []*state.Plane
	value := map[state.ID]int64{}
	for _, id := range state.SortedKeys(s.Planes) {
		if p := s.Planes[id]; p.AirlineID == airline {
			m, _ := b.Content.Plane(p.ModelID)
			value[id] = econ.PlaneResale(m, p)
			ps = append(ps, p)
		}
	}
	slices.SortStableFunc(ps, func(x, y *state.Plane) int {
		switch {
		case value[x.ID] < value[y.ID]:
			return -1
		case value[x.ID] > value[y.ID]:
			return 1
		}
		return 0
	})
	return ps
}

// Liquidate sells planes, lowest value first, until cash is no longer
// negative. It reports whether cash is back at or above zero.
func Liquidate(s *state.State, b *bundle.Bundle, a *state.Airline) bool {
	for _, p := range PlanesByValue(s, b, a.ID) {
		if a.CashCents >= 0 {
			break
		}
		SellPlane(s, b, p)
	}
	return a.CashCents >= 0
}

// Restructure is the soft bankruptcy (TECH_DESIGN §8): all debt (loans and
// overdraft) becomes one long loan at the restructuring rate; the lowest-value
// half of the fleet is sold; airports in owned countries that are not hubs
// lose a level (never below their base level); reputation falls, the credit
// score is reset low and the airline starts over in good standing. The home
// country and hubs are kept.
func Restructure(s *state.State, b *bundle.Bundle, a *state.Airline) {
	f := b.Content.Balance.Finance
	debt := econ.Debt(s, a.ID)
	for _, id := range state.SortedKeys(s.Loans) {
		if s.Loans[id].AirlineID == a.ID {
			delete(s.Loans, id)
		}
	}
	if a.CashCents < 0 {
		a.Book(state.CatFinancing, -a.CashCents)
	}
	if debt > 0 {
		id := s.NewID("ln")
		s.Loans[id] = &state.Loan{
			ID: id, AirlineID: a.ID, PrincipalCents: debt, BalanceCents: debt, AnnualRate: f.RestructureRate,
			WeeksLeft: f.RestructureWeeks, InstalmentCents: econ.Instalment(debt, f.RestructureRate, f.RestructureWeeks),
			TakenTick: s.Tick, NextDueTick: s.Tick + 7*state.TicksPerDay,
		}
	}
	planes := PlanesByValue(s, b, a.ID)
	for _, p := range planes[:len(planes)/2] {
		SellPlane(s, b, p)
	}
	for _, iata := range state.SortedKeys(s.Airports) {
		ap := s.Airports[iata]
		info, ok := b.World.Airport(iata)
		if !ok || econ.CountryOwner(s, info.ISO2) != a.ID || slices.Contains(a.Hubs, iata) {
			continue
		}
		ap.Level = max(ap.Level-1, info.BaseLevel)
	}
	a.Reputation = detmath.Clamp(a.Reputation-f.RestructureReputation, 0, 100)
	a.CreditScore = f.RestructureCreditScore
	a.RestructuringsLeft--
	a.MissedTicks = nil
	a.NegativeDays = 0
	a.RestructureTick = 0
	a.Status = state.StatusOK
}
