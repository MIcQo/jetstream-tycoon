package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestTutorialCommand(t *testing.T) {
	s, b := world(t)
	b.Content.Tutorial = []content.TutorialStep{{ID: "a"}, {ID: "b", CompleteWhen: "true"}, {ID: "c"}}
	s.Tick = 9
	cases := []struct {
		who  state.AirlineID
		cmd  command.Tutorial
		want error
	}{
		{"A9", command.Tutorial{Action: "next"}, command.ErrNoAirline},
		{state.PlayerID, command.Tutorial{Action: "jump"}, command.ErrTutorialAction},
		{state.PlayerID, command.Tutorial{Action: "next"}, command.ErrNoTutorial}, // not running
		{"A1", command.Tutorial{Action: "restart"}, command.ErrNoTutorial},
	}
	for _, c := range cases {
		if err := run(s, b, c.who, c.cmd); !errors.Is(err, c.want) {
			t.Errorf("%s %+v: %v, want %v", c.who, c.cmd, err, c.want)
		}
	}
	if err := run(s, b, state.PlayerID, command.Tutorial{Action: "restart"}); err != nil || s.Tutorial != (state.Tutorial{Active: true}) {
		t.Fatalf("restart: %v %+v", err, s.Tutorial)
	}
	if err := run(s, b, "A1", command.Tutorial{Action: "skip"}); !errors.Is(err, command.ErrNoTutorial) {
		t.Errorf("AI skip: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.Tutorial{Action: "next"}); err != nil || s.Tutorial.Step != 1 {
		t.Fatalf("next: %v %+v", err, s.Tutorial)
	}
	if err := run(s, b, state.PlayerID, command.Tutorial{Action: "next"}); !errors.Is(err, command.ErrTutorialStep) {
		t.Errorf("next on a step with a condition: %v", err)
	}
	s.Tutorial.Step = 2
	if err := run(s, b, state.PlayerID, command.Tutorial{Action: "next"}); err != nil || s.Tutorial.Active || s.Tutorial.Skipped || s.Tutorial.DoneAt != 9 {
		t.Fatalf("last next: %v %+v", err, s.Tutorial)
	}
	s.Tutorial = state.Tutorial{Active: true}
	if err := run(s, b, state.PlayerID, command.Tutorial{Action: "skip"}); err != nil || s.Tutorial.Active || !s.Tutorial.Skipped || s.Tutorial.DoneAt != 9 {
		t.Fatalf("skip: %v %+v", err, s.Tutorial)
	}
	b.Content.Tutorial = nil
	if err := run(s, b, state.PlayerID, command.Tutorial{Action: "restart"}); !errors.Is(err, command.ErrNoTutorial) {
		t.Errorf("restart without steps: %v", err)
	}
	if (command.Tutorial{}).Type() != "tutorial" {
		t.Error("type")
	}
}
