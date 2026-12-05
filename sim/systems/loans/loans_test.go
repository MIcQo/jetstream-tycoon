package loans_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/loans"
)

func setup(t *testing.T, cash int64) (*engine.Engine, *state.Airline, *state.Loan) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	a := &state.Airline{ID: state.PlayerID, CashCents: cash, CreditScore: 500}
	s.Airlines[a.ID] = a
	l := &state.Loan{ID: "l1", AirlineID: a.ID, PrincipalCents: 52_000_00, BalanceCents: 52_000_00, AnnualRate: 0.052,
		WeeksLeft: 2, InstalmentCents: econ.Instalment(52_000_00, 0.052, 2), NextDueTick: 7 * 24}
	s.Loans[l.ID] = l
	return engine.New(s, &b, loans.System{}), a, l
}

func TestInstalmentsRepayTheLoan(t *testing.T) {
	e, a, l := setup(t, 1_000_000_00)
	e.Advance(6*24 + 1) // before the due day: nothing paid
	if a.CashCents != 1_000_000_00 || l.WeeksLeft != 2 {
		t.Fatalf("paid early: %d", a.CashCents)
	}
	if a.CreditScore == 500 {
		t.Error("credit score not updated")
	}
	e.Advance(24) // week 1: 52_00 interest
	if l.WeeksLeft != 1 || l.NextDueTick != 14*24 || a.Today[state.CatInterest] != -52_00 ||
		a.Today[state.CatFinancing] != -(l.InstalmentCents-52_00) || l.BalanceCents != 52_000_00+52_00-l.InstalmentCents {
		t.Fatalf("week 1: loan %+v today %v", l, a.Today)
	}
	e.Advance(7 * 24) // week 2: the rest
	if _, ok := e.State.Loans["l1"]; ok {
		t.Fatalf("not repaid: %+v", l)
	}
	if paid := 1_000_000_00 - a.CashCents; paid <= 52_000_00 || paid > 52_200_00 {
		t.Errorf("paid %d for a $52k loan over 2 weeks", paid)
	}
	if n := e.State.News[len(e.State.News)-1]; n.Key != loans.KeyRepaid || n.Params["loan"] != "l1" || n.Params["amountCents"] != "5200000" {
		t.Errorf("news %+v", n)
	}
	if (loans.System{}).Name() != "loans" {
		t.Error("name")
	}
}

func TestMissedPayment(t *testing.T) {
	e, a, l := setup(t, 100)
	e.Advance(7*24 + 1)
	if l.MissedPayments != 1 || len(a.MissedTicks) != 1 || l.WeeksLeft != 2 || l.BalanceCents != 52_000_00+52_00 ||
		l.AnnualRate <= 0.052 || a.CashCents != 100 || l.NextDueTick != 14*24 {
		t.Fatalf("missed: loan %+v airline %+v", l, a)
	}
	if n := e.State.News[0]; n.Key != loans.KeyMissed {
		t.Errorf("news %+v", n)
	}
	missedScore := a.CreditScore
	a.CashCents = 1_000_000_00
	e.Advance(7 * 24)
	if l.MissedPayments != 1 || l.WeeksLeft != 1 {
		t.Errorf("after paying: %+v", l)
	}
	// The miss stops counting after 365 days.
	e.State.Tick = a.MissedTicks[0] + 365*24 - 1
	e.Advance(1)
	if len(a.MissedTicks) != 0 || a.CreditScore <= missedScore {
		t.Errorf("old miss kept: %v score %d (was %d)", a.MissedTicks, a.CreditScore, missedScore)
	}
}
