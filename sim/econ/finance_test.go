package econ_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestInstalment(t *testing.T) {
	// $1M over 52 weeks at 5.2%/year: r = 0.1% a week.
	if got := econ.Instalment(1_000_000_00, 0.052, 52); got < 1_974_000 || got > 1_975_000 {
		t.Errorf("annuity = %d, want ≈ 1_974_47x", got)
	}
	if got := econ.Instalment(1000, 0, 3); got != 334 {
		t.Errorf("no interest: %d", got)
	}
	if got := econ.Instalment(1000, 0.1, 0); got != 1000 {
		t.Errorf("no weeks: %d", got)
	}
	// Paying the instalment for n weeks repays the loan.
	bal, pay := int64(5_000_000_00), econ.Instalment(5_000_000_00, 0.1, 104)
	for range 104 {
		bal += int64(float64(bal)*0.1/52 + 0.5)
		bal -= pay
	}
	if bal < -200 || bal > 200 {
		t.Errorf("balance after the term: %d", bal)
	}
}

func TestLoanRate(t *testing.T) {
	f := content.FinanceBalance{BaseRate: 0.04, CreditTiers: []content.CreditTier{
		{MinScore: 800, Spread: 0.01}, {MinScore: 350, Spread: 0.1}, {MinScore: 0, Spread: 0.1, NoLoans: true},
	}}
	for _, c := range []struct {
		score int
		rate  float64
		ok    bool
	}{{1000, 0.05, true}, {800, 0.05, true}, {799, 0.14, true}, {350, 0.14, true}, {349, 0.14, false}, {0, 0.14, false}} {
		if r, ok := econ.LoanRate(f, c.score); ok != c.ok || r < c.rate-1e-12 || r > c.rate+1e-12 {
			t.Errorf("score %d: %v %v", c.score, r, ok)
		}
	}
	if _, ok := econ.LoanRate(content.FinanceBalance{}, 500); ok {
		t.Error("no tiers")
	}
}

func TestDebtAndCreditScore(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	a := &state.Airline{ID: "P", CashCents: 1_000_000_00}
	s.Airlines["P"] = a
	if econ.Debt(s, "P") != 0 {
		t.Error("no debt")
	}
	// No debt, no history: equity 1, coverage 3, nothing missed, flat trend.
	if got := econ.CreditScore(s, &b.Content, &b.World, a); got != 100+350+250+200+50 {
		t.Errorf("clean score %d", got)
	}
	s.Loans["l1"] = &state.Loan{ID: "l1", AirlineID: "P", BalanceCents: 500_000_00}
	s.Loans["l2"] = &state.Loan{ID: "l2", AirlineID: "X", BalanceCents: 7}
	a.CashCents = -100_000_00
	if d := econ.Debt(s, "P"); d != 600_000_00 {
		t.Errorf("debt %d", d)
	}
	// Debt above assets, missed payments, falling cash, losses with debt service.
	a.MissedTicks = []int64{0, 1, 2, 3}
	s.Tick = 10
	a.History = []state.DaySummary{
		{CashCents: 900_000_00, OperatingCents: -50_000_00, Flows: map[string]int64{state.CatInterest: -1_000_00, state.CatFinancing: -2_000_00, state.CatTickets: 30_000_00}},
	}
	if got := econ.CreditScore(s, &b.Content, &b.World, a); got != 100 {
		t.Errorf("worst score %d, want 100", got)
	}
	// Old misses no longer count; profits cover the debt service.
	s.Tick = 400 * state.TicksPerDay
	a.CashCents = 2_000_000_00
	a.History[0].OperatingCents = 6_000_00
	got := econ.CreditScore(s, &b.Content, &b.World, a)
	if got <= 100+200+250+90 || got > 1000 {
		t.Errorf("recovered score %d", got)
	}
}
