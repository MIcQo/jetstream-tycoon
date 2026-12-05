// Package command defines state-changing commands (ADR-0020). Every change to the
// game state, from the player, an AI airline or an ad reward, is a Command that is
// validated and then applied at a tick boundary. The issuing airline comes from
// the caller (the bridge for the player, the AI controller for its airline), never
// from the command's own fields.
package command

import (
	"slices"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Ctx is what a command sees: the state, the content, and the acting airline.
type Ctx struct {
	State   *state.State
	Data    *bundle.Bundle
	Airline state.AirlineID
}

// Actor returns the acting airline, or nil if it doesn't exist.
func (c *Ctx) Actor() *state.Airline { return c.State.Airlines[c.Airline] }

// Command is a validated state change.
type Command interface {
	// Type is the stable wire name. It must never change once shipped.
	Type() string
	// Validate reports whether the command can be applied, without changing anything.
	Validate(c *Ctx) error
	// Apply changes the state. It is only called after Validate returned nil.
	Apply(c *Ctx)
}

// Error is a validation failure carrying an i18n key for the UI (ADR-0016).
type Error struct {
	Key string
}

func (e *Error) Error() string { return e.Key }

var keys []string

// newError declares an error key. Keys() lists them so a test can check that
// every key has an English text in content/i18n/en.json.
func newError(key string) *Error {
	keys = append(keys, key)
	return &Error{Key: key}
}

// Keys returns every declared command error key, sorted.
func Keys() []string { return slices.Sorted(slices.Values(keys)) }

// Errors shared by many commands.
var (
	ErrNoAirline        = newError("errors.cmd.no_airline")
	ErrAirlineInactive  = newError("errors.cmd.airline_inactive")
	ErrInsufficientCash = newError("errors.cmd.insufficient_cash")
	ErrUnknownCountry   = newError("errors.cmd.unknown_country")
	ErrNotPlayerAction  = newError("errors.cmd.not_player_action")
	ErrInvalidSpeed     = newError("errors.cmd.invalid_speed")
)

// active returns the acting airline if it may spend money and change its
// network: it exists and is not in liquidation or bankrupt (TECH_DESIGN §8).
func active(c *Ctx) (*state.Airline, error) {
	a := c.Actor()
	if a == nil {
		return nil, ErrNoAirline
	}
	if a.Status == state.StatusLiquidation || a.Status == state.StatusBankrupt || a.Status == state.StatusRestructure {
		return nil, ErrAirlineInactive
	}
	return a, nil
}

// afford checks that a can pay cost from its cash. Purchases never overdraw;
// only running costs can push cash below zero.
func afford(a *state.Airline, cost int64) error {
	if a.CashCents < cost {
		return ErrInsufficientCash
	}
	return nil
}

// SetSpeed changes the game speed: 0 = paused, 1, 2 or 4 = multiplier. Only the
// player controls time.
type SetSpeed struct {
	Speed int `json:"speed"`
}

// Type implements Command.
func (SetSpeed) Type() string { return "setSpeed" }

// Validate implements Command.
func (c SetSpeed) Validate(ctx *Ctx) error {
	if ctx.Airline != state.PlayerID {
		return ErrNotPlayerAction
	}
	switch c.Speed {
	case 0, 1, 2, 4:
		return nil
	}
	return ErrInvalidSpeed
}

// Apply implements Command.
func (c SetSpeed) Apply(ctx *Ctx) { ctx.State.Speed = c.Speed }
