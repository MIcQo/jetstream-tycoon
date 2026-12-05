package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Event command errors.
var (
	ErrNoEvent  = newError("errors.cmd.no_event")
	ErrNoChoice = newError("errors.cmd.no_choice")
)

// ResolveEvent answers a pending event or investment with one of its choices
// (M7). The cost is paid now; the outcome is rolled now or after the choice's
// revealAfterDays.
type ResolveEvent struct {
	Pending state.ID `json:"pending"`
	Choice  string   `json:"choice"`
}

// Type implements Command.
func (ResolveEvent) Type() string { return "resolveEvent" }

// Validate implements Command.
func (x ResolveEvent) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	pe, ok := c.State.Pending[x.Pending]
	if !ok || pe.Airline != c.Airline || pe.Chosen != "" {
		return ErrNoEvent
	}
	e := c.Data.Content.Event(pe.EventID)
	if e == nil {
		return ErrNoEvent
	}
	ch := events.Choice(e, x.Choice)
	if ch == nil {
		return ErrNoChoice
	}
	cost, err := events.Cost(c.State, c.Data, pe, ch)
	if err != nil {
		return ErrNoChoice
	}
	return afford(a, cost)
}

// Apply implements Command.
func (x ResolveEvent) Apply(c *Ctx) {
	events.Choose(c.State, c.Data, c.State.Pending[x.Pending], x.Choice)
}
