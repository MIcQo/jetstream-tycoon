package econ

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Debt is an airline's loan balances plus its overdraft.
func Debt(s *state.State, airline state.AirlineID) int64 {
	var d int64
	for _, id := range state.SortedKeys(s.Loans) {
		if l := s.Loans[id]; l.AirlineID == airline {
			d += l.BalanceCents
		}
	}
	if a := s.Airlines[airline]; a != nil && a.CashCents < 0 {
		d -= a.CashCents
	}
	return d
}

// LoanRate is the annual rate a credit score borrows at: baseRate + the
// spread of the first tier the score reaches. ok is false in a no-loans tier.
func LoanRate(f content.FinanceBalance, score int) (rate float64, ok bool) {
	for _, t := range f.CreditTiers {
		if score >= t.MinScore {
			return f.BaseRate + t.Spread, !t.NoLoans
		}
	}
	return 0, false
}

// Instalment is the weekly annuity payment of a loan (TECH_DESIGN §7):
// P·r / (1 − (1+r)^−n) with r = annual/52, written P·r·q / (q − 1) with
// q = (1+r)^n by repeated multiplication; P/n without interest.
func Instalment(principal int64, annual float64, weeks int) int64 {
	if weeks <= 0 {
		return principal
	}
	r := annual / 52
	if r <= 0 {
		return (principal + int64(weeks) - 1) / int64(weeks)
	}
	q := detmath.PowInt(1+r, weeks)
	return detmath.RoundCents(float64(float64(float64(principal)*r)*q) / (q - 1))
}

// CreditScore (0–1000, TECH_DESIGN §7):
//
//	100 + 350·equityRatio + 250·min(coverage, 3)/3 + max(0, 200 − 60·missed365) + 100·cashTrend
//
// equityRatio = (assets − debt)/assets over gross assets; coverage = operating
// result over debt service (interest and principal paid), both over the last
// 90 closed days; cashTrend compares cash with 30 days ago.
func CreditScore(s *state.State, c *content.Content, w *content.World, a *state.Airline) int {
	debt := Debt(s, a.ID)
	assets := NetWorth(s, c, w, a.ID) + debt
	equity := 0.0
	if assets > 0 {
		equity = detmath.Clamp(float64(assets-debt)/float64(assets), 0, 1)
	}

	h := a.History
	var op, service, revenue int64
	for _, d := range h[max(0, len(h)-90):] {
		op += d.OperatingCents
		service += max(0, -d.Flows[state.CatInterest]) + max(0, -d.Flows[state.CatFinancing])
	}
	coverage := 0.0
	switch {
	case service == 0 && op >= 0:
		coverage = 3
	case service > 0:
		coverage = min(float64(op)/float64(service), 3)
	}
	coverage = max(coverage, 0)

	missed := 0
	for _, t := range a.MissedTicks {
		if s.Tick-t < 365*state.TicksPerDay {
			missed++
		}
	}

	for _, d := range h[max(0, len(h)-30):] {
		revenue += d.Flows[state.CatTickets]
	}
	trend := 0.5
	if len(h) > 0 {
		then := h[max(0, len(h)-30)].CashCents
		scale := max(float64(max(a.CashCents, -a.CashCents)), float64(revenue)/30, 100_00)
		trend = detmath.Clamp(float64(a.CashCents-then)/scale+0.5, 0, 1)
	}

	score := 100 + float64(350*equity) + float64(250*coverage)/3 + max(0, float64(200-60*missed)) + float64(100*trend)
	return int(detmath.Clamp(score+0.5, 0, 1000))
}
