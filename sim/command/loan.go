package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Loan command errors.
var (
	ErrLoanAmount = newError("errors.cmd.loan_amount")
	ErrLoanWeeks  = newError("errors.cmd.loan_weeks")
	ErrNoCredit   = newError("errors.cmd.no_credit")
	ErrDebtLimit  = newError("errors.cmd.debt_limit")
	ErrNoLoan     = newError("errors.cmd.no_loan")
)

// TakeLoan borrows AmountCents over Weeks weekly instalments (M8.1) at the
// rate of the airline's credit tier. Total debt afterwards must stay within
// finance.maxDebtShare of the airline's gross assets.
type TakeLoan struct {
	AmountCents int64 `json:"amountCents"`
	Weeks       int   `json:"weeks"`
}

// Type implements Command.
func (TakeLoan) Type() string { return "takeLoan" }

// Validate implements Command.
func (x TakeLoan) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	f := c.Data.Content.Balance.Finance
	if x.AmountCents < f.MinLoanCents {
		return ErrLoanAmount
	}
	if x.Weeks < f.MinLoanWeeks || x.Weeks > f.MaxLoanWeeks {
		return ErrLoanWeeks
	}
	if _, ok := econ.LoanRate(f, a.CreditScore); !ok {
		return ErrNoCredit
	}
	if x.AmountCents > DebtRoom(c, a.ID) {
		return ErrDebtLimit
	}
	return nil
}

// DebtRoom is how much more an airline may borrow: maxDebtShare · gross
// assets − debt, where a new loan adds the same amount to both.
//
//	debt + x ≤ share · (assets + x)  ⇔  x ≤ (share · assets − debt) / (1 − share)
func DebtRoom(c *Ctx, airline state.AirlineID) int64 {
	s, share := c.State, c.Data.Content.Balance.Finance.MaxDebtShare
	debt := econ.Debt(s, airline)
	assets := econ.NetWorth(s, &c.Data.Content, &c.Data.World, airline) + debt
	if share >= 1 {
		return 1 << 62
	}
	return max(0, int64(float64(float64(share*float64(assets))-float64(debt))/(1-share)))
}

// Apply implements Command.
func (x TakeLoan) Apply(c *Ctx) {
	a, s := c.Actor(), c.State
	rate, _ := econ.LoanRate(c.Data.Content.Balance.Finance, a.CreditScore)
	id := s.NewID("ln")
	s.Loans[id] = &state.Loan{
		ID: id, AirlineID: a.ID, PrincipalCents: x.AmountCents, BalanceCents: x.AmountCents,
		AnnualRate: rate, WeeksLeft: x.Weeks, InstalmentCents: econ.Instalment(x.AmountCents, rate, x.Weeks),
		TakenTick: s.Tick, NextDueTick: s.Tick + 7*state.TicksPerDay,
	}
	a.Book(state.CatFinancing, x.AmountCents)
}

// RepayLoan repays part of a loan early, or all of it (AmountCents 0). The
// weekly instalment is recomputed over the weeks left.
type RepayLoan struct {
	Loan        state.ID `json:"loan"`
	AmountCents int64    `json:"amountCents,omitempty"`
}

// Type implements Command.
func (RepayLoan) Type() string { return "repayLoan" }

func (x RepayLoan) amount(l *state.Loan) int64 {
	if x.AmountCents == 0 {
		return l.BalanceCents
	}
	return x.AmountCents
}

// Validate implements Command.
func (x RepayLoan) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	l, ok := c.State.Loans[x.Loan]
	if !ok || l.AirlineID != a.ID {
		return ErrNoLoan
	}
	if x.AmountCents < 0 || x.amount(l) > l.BalanceCents {
		return ErrLoanAmount
	}
	return afford(a, x.amount(l))
}

// Apply implements Command.
func (x RepayLoan) Apply(c *Ctx) {
	l := c.State.Loans[x.Loan]
	amt := x.amount(l)
	c.Actor().Book(state.CatFinancing, -amt)
	l.BalanceCents -= amt
	if l.BalanceCents == 0 {
		delete(c.State.Loans, l.ID)
		return
	}
	l.InstalmentCents = econ.Instalment(l.BalanceCents, l.AnnualRate, l.WeeksLeft)
}
