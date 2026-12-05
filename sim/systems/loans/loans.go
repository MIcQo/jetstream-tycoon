// Package loans collects weekly loan instalments and updates credit scores
// (TECH_DESIGN §7, VISION: loans and bankruptcy). It runs at day start after
// the Economy and Leases systems.
package loans

import (
	"strconv"

	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// News keys (params: loan, amountCents).
const (
	KeyRepaid = "finance.news.loan_repaid"
	KeyMissed = "finance.news.payment_missed"
)

// System collects instalments.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "loans" }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay collects the instalments due, then sets every airline's credit score.
func (System) OnDay(c *engine.TickCtx) {
	s := c.State
	for _, id := range state.SortedKeys(s.Loans) {
		if l := s.Loans[id]; s.Tick >= l.NextDueTick {
			collect(c, l)
		}
	}
	for _, id := range state.SortedKeys(s.Airlines) {
		a := s.Airlines[id]
		kept := a.MissedTicks[:0]
		for _, t := range a.MissedTicks {
			if s.Tick-t < 365*state.TicksPerDay {
				kept = append(kept, t)
			}
		}
		a.MissedTicks = kept
		if len(kept) == 0 {
			a.MissedTicks = nil
		}
		a.CreditScore = econ.CreditScore(s, &c.Data.Content, &c.Data.World, a)
	}
}

// collect accrues a week's interest on the balance, then takes the instalment
// (all of the balance in the last week). Interest is an operating cost, the
// rest repays principal. Without the cash the instalment is missed: the
// interest stays on the balance, the term runs a week longer, the rate rises
// by missedRatePenalty and the miss counts against the credit score.
func collect(c *engine.TickCtx, l *state.Loan) {
	s, f := c.State, c.Data.Content.Balance.Finance
	a := s.Airlines[l.AirlineID]
	l.NextDueTick += 7 * state.TicksPerDay
	interest := detmath.RoundCents(float64(float64(l.BalanceCents)*l.AnnualRate) / 52)
	l.BalanceCents += interest
	due := min(l.InstalmentCents, l.BalanceCents)
	if l.WeeksLeft <= 1 {
		due = l.BalanceCents
	}
	if a == nil || a.CashCents < due {
		l.MissedPayments++
		l.AnnualRate += f.MissedRatePenalty
		if a != nil {
			a.MissedTicks = append(a.MissedTicks, s.Tick)
			l.InstalmentCents = econ.Instalment(l.BalanceCents, l.AnnualRate, max(1, l.WeeksLeft))
			news(c, a, KeyMissed, l, due)
		}
		return
	}
	paidInterest := min(interest, due)
	a.Book(state.CatInterest, -paidInterest)
	a.Book(state.CatFinancing, -(due - paidInterest))
	l.BalanceCents -= due
	l.WeeksLeft = max(0, l.WeeksLeft-1)
	if l.BalanceCents == 0 {
		delete(s.Loans, l.ID)
		news(c, a, KeyRepaid, l, l.PrincipalCents)
	}
}

func news(c *engine.TickCtx, a *state.Airline, key string, l *state.Loan, cents int64) {
	events.AddNews(c.State, c.Data, state.News{Tick: c.State.Tick, Airline: a.ID, Key: key,
		Params: map[string]string{"loan": string(l.ID), "amountCents": itoa(cents)}})
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
