package tutorial_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/tutorial"
)

func setup(t *testing.T, steps ...content.TutorialStep) (*engine.Engine, *state.Airline) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	b.Content.Tutorial = steps
	if b.Rules, err = rules.Validate(&b.Content); err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	p := &state.Airline{ID: state.PlayerID, Controller: state.ControllerHuman, CashCents: 100, Status: state.StatusOK}
	s.Airlines[p.ID] = p
	s.Tutorial = state.Tutorial{Active: true}
	return engine.New(s, &b, tutorial.System{}), p
}

func TestStepsCompleteOnePerTick(t *testing.T) {
	e, p := setup(t,
		content.TutorialStep{ID: "rich", CompleteWhen: "airline.cash >= 1000"},
		content.TutorialStep{ID: "also", CompleteWhen: "airline.cash >= 1000"},
		content.TutorialStep{ID: "manual"},
		content.TutorialStep{ID: "last", CompleteWhen: "true"},
	)
	tu := &e.State.Tutorial
	e.Advance(5)
	if tu.Step != 0 || !tu.Active {
		t.Fatalf("waiting: %+v", tu)
	}
	p.CashCents = 5000
	e.Advance(1)
	if tu.Step != 1 {
		t.Fatalf("one step per tick: %+v", tu)
	}
	e.Advance(1)
	if tu.Step != 2 {
		t.Fatalf("second: %+v", tu)
	}
	e.Advance(10)
	if tu.Step != 2 || !tu.Active {
		t.Fatalf("a manual step waits: %+v", tu)
	}
	tu.Next(4, e.State.Tick) // the player's next
	e.Advance(1)
	if tu.Active || tu.Skipped || tu.Step != 4 || tu.DoneAt != e.State.Tick {
		t.Fatalf("finished: %+v at %d", tu, e.State.Tick)
	}
	if (tutorial.System{}).Name() != "tutorial" {
		t.Error("name")
	}
}

func TestInactiveOrOutOfRange(t *testing.T) {
	e, _ := setup(t, content.TutorialStep{ID: "a", CompleteWhen: "true"})
	e.State.Tutorial.Active = false
	e.Advance(3)
	if e.State.Tutorial.Step != 0 {
		t.Error("inactive tutorial moved")
	}
	e.State.Tutorial = state.Tutorial{Active: true, Step: 7} // content lost steps
	e.Advance(1)
	if e.State.Tutorial.Active {
		t.Error("out of range not finished")
	}
	e.State.Tutorial = state.Tutorial{Active: true}
	delete(e.State.Airlines, state.PlayerID)
	e.Advance(1)
	if e.State.Tutorial.Step != 0 {
		t.Error("moved without a player")
	}
}

func TestRealTutorialIsValid(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	steps := b.Content.Tutorial
	if len(steps) < 8 || steps[0].CompleteWhen != "" || steps[len(steps)-1].CompleteWhen != "" {
		t.Errorf("tutorial starts and ends with a manual step: %+v", steps)
	}
}
