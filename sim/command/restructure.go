package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/finance"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// ErrNoRestructureOffer: the airline has no restructuring offer to answer.
var ErrNoRestructureOffer = newError("errors.cmd.no_restructure_offer")

// AnswerRestructuring accepts (restructure and continue) or declines (go
// bankrupt) an open restructuring offer (M8.2, TECH_DESIGN §8).
type AnswerRestructuring struct {
	Accept bool `json:"accept"`
}

// Type implements Command.
func (AnswerRestructuring) Type() string { return "answerRestructuring" }

// Validate implements Command.
func (x AnswerRestructuring) Validate(c *Ctx) error {
	a := c.Actor()
	if a == nil {
		return ErrNoAirline
	}
	if a.Status != state.StatusRestructure {
		return ErrNoRestructureOffer
	}
	return nil
}

// Apply implements Command.
func (x AnswerRestructuring) Apply(c *Ctx) {
	a := c.Actor()
	if x.Accept {
		finance.Restructure(c.State, c.Data, a)
		events.AddNews(c.State, c.Data, state.News{Tick: c.State.Tick, Airline: a.ID, Key: "finance.news.restructured"})
		return
	}
	a.Status = state.StatusBankrupt
	a.RestructureTick = 0
	events.AddNews(c.State, c.Data, state.News{Tick: c.State.Tick, Airline: a.ID, Key: "finance.news.bankrupt"})
}
