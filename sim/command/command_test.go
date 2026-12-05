package command_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// world returns a state with the player (and an AI airline A1) and the real content.
func world(t *testing.T) (*state.State, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Airlines[state.PlayerID] = &state.Airline{ID: state.PlayerID, CashCents: 1_000_000_000_00, Status: state.StatusOK}
	s.Airlines["A1"] = &state.Airline{ID: "A1", CashCents: 1_000_000_000_00, Status: state.StatusOK}
	return s, &b
}

func ctx(s *state.State, b *bundle.Bundle, airline state.AirlineID) *command.Ctx {
	return &command.Ctx{State: s, Data: b, Airline: airline}
}

// run validates and, if valid, applies c as airline.
func run(s *state.State, b *bundle.Bundle, airline state.AirlineID, c command.Command) error {
	x := ctx(s, b, airline)
	if err := c.Validate(x); err != nil {
		return err
	}
	c.Apply(x)
	return nil
}

func TestSetSpeed(t *testing.T) {
	s, b := world(t)
	for _, v := range []int{0, 1, 2, 4} {
		if err := run(s, b, state.PlayerID, command.SetSpeed{Speed: v}); err != nil || s.Speed != v {
			t.Errorf("SetSpeed(%d): %v, speed %d", v, err, s.Speed)
		}
	}
	for _, v := range []int{-1, 3, 5, 8} {
		if err := run(s, b, state.PlayerID, command.SetSpeed{Speed: v}); !errors.Is(err, command.ErrInvalidSpeed) {
			t.Errorf("SetSpeed(%d) = %v, want ErrInvalidSpeed", v, err)
		}
	}
	if err := run(s, b, "A1", command.SetSpeed{Speed: 1}); !errors.Is(err, command.ErrNotPlayerAction) {
		t.Errorf("AI SetSpeed = %v", err)
	}
	if got := (command.SetSpeed{}).Type(); got != "setSpeed" {
		t.Errorf("Type() = %q", got)
	}
}

func TestErrorMessageIsKey(t *testing.T) {
	if got := command.ErrInvalidSpeed.Error(); got != "errors.cmd.invalid_speed" {
		t.Errorf("Error() = %q", got)
	}
}

// Every command error key has an English text for the UI (ADR-0016).
func TestErrorKeysHaveEnglishText(t *testing.T) {
	raw, err := os.ReadFile("../../content/i18n/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var en map[string]string
	if err := json.Unmarshal(raw, &en); err != nil {
		t.Fatal(err)
	}
	if len(command.Keys()) < 8 {
		t.Fatalf("only %d keys registered", len(command.Keys()))
	}
	for _, k := range command.Keys() {
		if en[k] == "" {
			t.Errorf("content/i18n/en.json has no text for %s", k)
		}
	}
}

func TestActiveAirlineRules(t *testing.T) {
	s, b := world(t)
	buy := command.BuyCountry{Country: "FR"}
	if err := run(s, b, "A9", buy); !errors.Is(err, command.ErrNoAirline) {
		t.Errorf("unknown airline: %v", err)
	}
	for _, st := range []string{state.StatusLiquidation, state.StatusBankrupt, state.StatusRestructure} {
		s.Airlines["A1"].Status = st
		if err := run(s, b, "A1", buy); !errors.Is(err, command.ErrAirlineInactive) {
			t.Errorf("%s airline: %v", st, err)
		}
	}
	for _, st := range []string{state.StatusWarning, state.StatusDistress} {
		s.Airlines["A1"].Status = st
		if err := buy.Validate(ctx(s, b, "A1")); err != nil {
			t.Errorf("%s airline may still buy: %v", st, err)
		}
	}
}
