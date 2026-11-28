// Package engine runs the deterministic tick loop (TECH_DESIGN §3): queued
// commands are applied at the tick boundary, then every registered System runs in
// its fixed order.
package engine

import (
	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/rng"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System is one game mechanic. Systems run in registration order every tick. On
// the first tick of each game day, every system's OnDay runs first (in the same
// order), then every OnTick: day-start work such as closing yesterday's ledger,
// today's fuel price and today's passenger pools is done before the day's first
// departures.
type System interface {
	Name() string
	OnTick(c *TickCtx)
	OnDay(c *TickCtx)
}

// Notification is a message for the player, as an i18n key plus raw parameters
// that the UI formats (ADR-0016).
type Notification struct {
	Key    string            `json:"key"`
	Params map[string]string `json:"params,omitempty"`
}

// TickCtx gives a system access to the state, the content and to deterministic services.
type TickCtx struct {
	State         *state.State
	Data          *bundle.Bundle
	system        string
	notifications *[]Notification
}

// RNG returns the calling system's random stream for this tick. Extra keys (such
// as an airline ID) give independent sub-streams.
func (c *TickCtx) RNG(extra ...string) *rng.Stream {
	return rng.For(c.State.Seed, c.system, c.State.Tick, extra...)
}

// Notify queues a notification for the UI.
func (c *TickCtx) Notify(key string, params map[string]string) {
	*c.notifications = append(*c.notifications, Notification{Key: key, Params: params})
}

// Rejection records a command that failed validation.
type Rejection struct {
	Airline  state.AirlineID `json:"airline"`
	Type     string          `json:"type"`
	ErrorKey string          `json:"errorKey"`
}

type queued struct {
	airline state.AirlineID
	cmd     command.Command
}

// Output is everything produced by Advance.
type Output struct {
	Notifications []Notification `json:"notifications"`
	Rejected      []Rejection    `json:"rejected"`
}

// Engine owns the state, the ordered systems and the command queue.
type Engine struct {
	State   *state.State
	Data    *bundle.Bundle
	systems []System
	queue   []queued
}

// New creates an engine over a state and the content it was created with.
// Systems run in the given order.
func New(s *state.State, data *bundle.Bundle, systems ...System) *Engine {
	return &Engine{State: s, Data: data, systems: systems}
}

// Enqueue adds a player command to be applied, in FIFO order, at the next tick boundary.
func (e *Engine) Enqueue(c command.Command) { e.EnqueueAs(state.PlayerID, c) }

// EnqueueAs adds a command issued by an airline (the player or an AI airline).
func (e *Engine) EnqueueAs(airline state.AirlineID, c command.Command) {
	e.queue = append(e.queue, queued{airline: airline, cmd: c})
}

// CommandCtx returns the context a command issued by airline is validated in.
func (e *Engine) CommandCtx(airline state.AirlineID) *command.Ctx {
	return &command.Ctx{State: e.State, Data: e.Data, Airline: airline}
}

// Advance applies queued commands at the current tick boundary, then runs n ticks.
// Advance(0) applies commands without advancing time, so a paused game still
// responds to the player.
func (e *Engine) Advance(n int) Output {
	var out Output
	e.applyQueued(&out)
	for i := 0; i < n; i++ {
		e.State.Tick++
		dayStart := e.State.Tick%state.TicksPerDay == 0
		if dayStart {
			for _, sys := range e.systems {
				sys.OnDay(e.ctx(sys, &out))
			}
		}
		for _, sys := range e.systems {
			sys.OnTick(e.ctx(sys, &out))
		}
	}
	return out
}

func (e *Engine) ctx(sys System, out *Output) *TickCtx {
	return &TickCtx{State: e.State, Data: e.Data, system: sys.Name(), notifications: &out.Notifications}
}

func (e *Engine) applyQueued(out *Output) {
	for _, q := range e.queue {
		ctx := e.CommandCtx(q.airline)
		if err := q.cmd.Validate(ctx); err != nil {
			key := "errors.cmd.unknown"
			if ce, ok := err.(*command.Error); ok { //nolint:errorlint // command errors are never wrapped
				key = ce.Key
			}
			out.Rejected = append(out.Rejected, Rejection{Airline: q.airline, Type: q.cmd.Type(), ErrorKey: key})
			continue
		}
		q.cmd.Apply(ctx)
	}
	e.queue = e.queue[:0]
}
