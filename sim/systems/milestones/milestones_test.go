package milestones_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/milestones"
)

func setup(t *testing.T, ms ...content.Milestone) (*engine.Engine, *state.Airline) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	b.Content.Milestones = ms
	if b.Rules, err = rules.Validate(&b.Content); err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	p := &state.Airline{ID: state.PlayerID, Controller: state.ControllerHuman, CashCents: 100, Reputation: 50, Status: state.StatusOK}
	s.Airlines[p.ID] = p
	return engine.New(s, &b, milestones.System{}), p
}

func TestReachedOnceAtDayEnd(t *testing.T) {
	e, p := setup(t,
		content.Milestone{ID: "rich", Condition: "airline.cash >= 1000", Reward: []content.ActionSpec{{Action: "reputation", Formula: "2"}}},
		content.Milestone{ID: "routed", Condition: "airline.routes >= 1"},
		content.Milestone{ID: "always", Condition: "true"},
	)
	s := e.State
	e.Advance(22)
	if len(s.Milestones) != 0 {
		t.Fatal("checked before the day's end")
	}
	e.Advance(1) // tick 23: the day ends
	if s.Milestones["always"] != 23 || len(s.Milestones) != 1 {
		t.Fatalf("day 0: %v", s.Milestones)
	}
	if n := s.News[len(s.News)-1]; n.Key != milestones.KeyReached || n.Params["milestone"] != "always" || n.Airline != state.PlayerID {
		t.Errorf("news %+v", n)
	}
	p.CashCents = 5000
	e.Advance(24)
	if s.Milestones["rich"] != 47 || p.Reputation != 52 {
		t.Errorf("rich: %v rep %v", s.Milestones, p.Reputation)
	}
	e.Advance(24)
	if p.Reputation != 52 || s.Milestones["always"] != 23 || len(s.News) != 2 {
		t.Errorf("reached twice: rep %v news %d", p.Reputation, len(s.News))
	}
	if (milestones.System{}).Name() != "milestones" {
		t.Error("name")
	}
}

func TestBankruptReachesNothing(t *testing.T) {
	e, p := setup(t, content.Milestone{ID: "always", Condition: "true"})
	p.Status = state.StatusBankrupt
	e.Advance(48)
	if len(e.State.Milestones) != 0 {
		t.Error("bankrupt airline reached a milestone")
	}
	delete(e.State.Airlines, state.PlayerID)
	e.Advance(48)
}

func TestRealMilestonesAreValid(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Content.Milestones) < 10 {
		t.Errorf("%d milestones", len(b.Content.Milestones))
	}
}
