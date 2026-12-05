package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestTakeLoan(t *testing.T) {
	s, b := world(t)
	p := s.Player()
	p.CashCents = 10_000_000_00 // $10M, no other assets
	p.CreditScore = 900
	f := b.Content.Balance.Finance

	cases := []struct {
		cmd  command.TakeLoan
		want error
	}{
		{command.TakeLoan{AmountCents: f.MinLoanCents - 1, Weeks: 52}, command.ErrLoanAmount},
		{command.TakeLoan{AmountCents: f.MinLoanCents, Weeks: f.MinLoanWeeks - 1}, command.ErrLoanWeeks},
		{command.TakeLoan{AmountCents: f.MinLoanCents, Weeks: f.MaxLoanWeeks + 1}, command.ErrLoanWeeks},
	}
	for _, c := range cases {
		if err := run(s, b, state.PlayerID, c.cmd); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v, want %v", c.cmd, err, c.want)
		}
	}
	// share 0.6: x ≤ 0.6·10M / 0.4 = $15M.
	room := command.DebtRoom(&command.Ctx{State: s, Data: b, Airline: state.PlayerID}, state.PlayerID)
	if room < 14_999_999_00 || room > 15_000_000_00 {
		t.Errorf("room %d", room)
	}
	if err := run(s, b, state.PlayerID, command.TakeLoan{AmountCents: room + 1, Weeks: 52}); !errors.Is(err, command.ErrDebtLimit) {
		t.Errorf("over the limit: %v", err)
	}
	p.CreditScore = 100
	if err := run(s, b, state.PlayerID, command.TakeLoan{AmountCents: f.MinLoanCents, Weeks: 52}); !errors.Is(err, command.ErrNoCredit) {
		t.Errorf("no credit: %v", err)
	}
	p.CreditScore = 900
	s.Tick = 30
	if err := run(s, b, state.PlayerID, command.TakeLoan{AmountCents: 1_000_000_00, Weeks: f.MinLoanWeeks}); err != nil {
		t.Fatal(err)
	}
	if err := run(s, b, state.PlayerID, command.TakeLoan{AmountCents: 1_000_000_00, Weeks: f.MaxLoanWeeks}); err != nil {
		t.Fatal(err)
	}
	rate, _ := econ.LoanRate(f, 900)
	var l *state.Loan
	for _, id := range state.SortedKeys(s.Loans) {
		if s.Loans[id].WeeksLeft == f.MinLoanWeeks {
			l = s.Loans[id]
		}
	}
	if l == nil || l.AirlineID != state.PlayerID || l.BalanceCents != 1_000_000_00 || l.PrincipalCents != 1_000_000_00 || l.AnnualRate != rate ||
		l.InstalmentCents != econ.Instalment(1_000_000_00, rate, f.MinLoanWeeks) || l.TakenTick != 30 || l.NextDueTick != 30+7*24 {
		t.Fatalf("loan %+v", l)
	}
	if p.CashCents != 12_000_000_00 || p.Today[state.CatFinancing] != 2_000_000_00 {
		t.Errorf("cash %d today %v", p.CashCents, p.Today)
	}
	if (command.TakeLoan{}).Type() != "takeLoan" || (command.RepayLoan{}).Type() != "repayLoan" {
		t.Error("types")
	}
}

func TestRepayLoan(t *testing.T) {
	s, b := world(t)
	p := s.Player()
	p.CashCents = 300_00
	s.Loans["l1"] = &state.Loan{ID: "l1", AirlineID: state.PlayerID, BalanceCents: 1000_00, AnnualRate: 0.1, WeeksLeft: 10, InstalmentCents: 1}
	s.Loans["l2"] = &state.Loan{ID: "l2", AirlineID: "A1", BalanceCents: 100}

	for _, c := range []struct {
		cmd  command.RepayLoan
		want error
	}{
		{command.RepayLoan{Loan: "zz"}, command.ErrNoLoan},
		{command.RepayLoan{Loan: "l2"}, command.ErrNoLoan},
		{command.RepayLoan{Loan: "l1", AmountCents: -1}, command.ErrLoanAmount},
		{command.RepayLoan{Loan: "l1", AmountCents: 1000_01}, command.ErrLoanAmount},
		{command.RepayLoan{Loan: "l1"}, command.ErrInsufficientCash}, // all of it
	} {
		if err := run(s, b, state.PlayerID, c.cmd); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v, want %v", c.cmd, err, c.want)
		}
	}
	if err := run(s, b, state.PlayerID, command.RepayLoan{Loan: "l1", AmountCents: 300_00}); err != nil {
		t.Fatal(err)
	}
	l := s.Loans["l1"]
	if p.CashCents != 0 || l.BalanceCents != 700_00 || l.InstalmentCents != econ.Instalment(700_00, 0.1, 10) || p.Today[state.CatFinancing] != -300_00 {
		t.Errorf("partial: cash %d loan %+v", p.CashCents, l)
	}
	p.CashCents = 700_00
	if err := run(s, b, state.PlayerID, command.RepayLoan{Loan: "l1"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Loans["l1"]; ok || p.CashCents != 0 {
		t.Errorf("full: %v cash %d", ok, p.CashCents)
	}
}
