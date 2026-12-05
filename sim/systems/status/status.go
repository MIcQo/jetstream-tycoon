// Package status runs each airline's financial status (TECH_DESIGN §8):
//
//	OK → WARNING (cash < 0) → DISTRESS (a missed instalment) → LIQUIDATION
//	(cash negative for liquidationDays: planes are sold) → RESTRUCTURING offer
//	(while restructurings are left) → BANKRUPT
//
// It runs at day start after the Loans system, when the day's costs and
// instalments are booked.
package status

import (
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/finance"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// News keys (params: previous, status; restructured and bankrupt have none).
const (
	KeyChanged      = "finance.news.status_changed"
	KeyOffer        = "finance.news.restructure_offer"
	KeyRestructured = "finance.news.restructured"
	KeyBankrupt     = "finance.news.bankrupt"
)

// System updates statuses.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "status" }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay moves every airline along the status chain.
func (System) OnDay(c *engine.TickCtx) {
	s := c.State
	for _, id := range state.SortedKeys(s.Airlines) {
		Update(c, s.Airlines[id])
	}
}

// Update sets one airline's status for the day.
func Update(c *engine.TickCtx, a *state.Airline) {
	s, b := c.State, c.Data
	f := b.Content.Balance.Finance
	switch a.Status {
	case state.StatusBankrupt:
		return
	case state.StatusRestructure:
		if s.Tick >= a.RestructureTick { // unanswered: taken by default
			finance.Restructure(s, b, a)
			news(c, a, KeyRestructured, nil)
		}
		return
	}
	if a.CashCents < 0 {
		a.NegativeDays++
	} else {
		a.NegativeDays = 0
	}
	from := a.Status
	switch {
	case a.CashCents < 0 && (a.NegativeDays >= f.LiquidationDays || a.Status == state.StatusLiquidation):
		if from != state.StatusLiquidation {
			news(c, a, KeyChanged, map[string]string{"previous": from, "status": state.StatusLiquidation})
			from = state.StatusLiquidation
		}
		a.Status = state.StatusLiquidation
		if !finance.Liquidate(s, b, a) {
			fail(c, a)
			return
		}
		a.Status, a.NegativeDays = state.StatusWarning, 0
		if missedRecently(s, a, f.DistressDays) {
			a.Status = state.StatusDistress
		}
		if a.CashCents >= 0 && a.Status == state.StatusWarning {
			a.Status = state.StatusOK
		}
	case missedRecently(s, a, f.DistressDays):
		a.Status = state.StatusDistress
	case a.CashCents < 0:
		a.Status = state.StatusWarning
	default:
		a.Status = state.StatusOK
	}
	if a.Status != from {
		news(c, a, KeyChanged, map[string]string{"previous": from, "status": a.Status})
	}
}

// fail is the end of liquidation with debts left: a restructuring offer while
// restructurings are left (AI airlines accept at once), else bankruptcy.
func fail(c *engine.TickCtx, a *state.Airline) {
	s, b := c.State, c.Data
	if a.RestructuringsLeft <= 0 {
		a.Status = state.StatusBankrupt
		news(c, a, KeyBankrupt, nil)
		return
	}
	if a.Controller != state.ControllerHuman {
		finance.Restructure(s, b, a)
		news(c, a, KeyRestructured, nil)
		return
	}
	a.Status = state.StatusRestructure
	a.RestructureTick = s.Tick + int64(b.Content.Balance.Finance.RestructureOfferDays*state.TicksPerDay)
	news(c, a, KeyOffer, nil)
}

func missedRecently(s *state.State, a *state.Airline, days int) bool {
	for _, t := range a.MissedTicks {
		if s.Tick-t < int64(days*state.TicksPerDay) {
			return true
		}
	}
	return false
}

func news(c *engine.TickCtx, a *state.Airline, key string, params map[string]string) {
	events.AddNews(c.State, c.Data, state.News{Tick: c.State.Tick, Airline: a.ID, Key: key, Params: params})
}
