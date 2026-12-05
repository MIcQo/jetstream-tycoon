package events_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/events"
)

const payCents = 100_000_00

// strike: a route decision, pay now or wait for a 50/50 outcome in 2 days.
func setup(t *testing.T) (*engine.Engine, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	b.Content.Balance.Events.DailyChance = 1
	b.Content.Events = []content.Event{{
		ID: "strike", Kind: content.EventIncident, Weight: 1, CooldownDays: 30, ExpiresDays: 3,
		Target: content.TargetRoute, Conditions: []string{"airline.routes >= 1", "params.from != 'XXX'"},
		Choices: []content.Choice{
			{ID: "pay", Cost: "airline.cash > 0 ? 1000 : 0", MinCostCents: payCents, Outcomes: []content.Outcome{
				{ID: "ended", Chance: 1, MessageKey: "events.strike.ended", Actions: []content.ActionSpec{{Action: "reputation", Formula: "1"}}},
			}},
			{ID: "wait", Default: true, RevealAfterDays: 2, Outcomes: []content.Outcome{
				{ID: "short", Chance: 0.5, MessageKey: "events.strike.short"},
				{ID: "long", Chance: 0.5, MessageKey: "events.strike.long", Effects: []content.EffectSpec{
					{Scope: rules.ScopeTarget, Stat: "routeSuspended", Op: "set", Value: 1, Days: 5},
				}},
			}},
		},
	}}
	if b.Rules, err = rules.Validate(&b.Content); err != nil {
		t.Fatal(err)
	}
	s := state.New(7)
	for _, id := range []state.AirlineID{state.PlayerID, "A1"} {
		ctrl := state.ControllerAI
		if id == state.PlayerID {
			ctrl = state.ControllerHuman
		}
		s.Airlines[id] = &state.Airline{ID: id, Controller: ctrl, CashCents: 1_000_000_00, Status: state.StatusOK, Reputation: 50}
		rid := state.ID("r" + string(id))
		s.Routes[rid] = &state.Route{ID: rid, AirlineID: id, From: "LHR", To: "CDG"}
	}
	return engine.New(s, &b, events.System{}), &b
}

func pendingOf(s *state.State, a state.AirlineID) *state.PendingEvent {
	for _, id := range state.SortedKeys(s.Pending) {
		if s.Pending[id].Airline == a {
			return s.Pending[id]
		}
	}
	return nil
}

func TestEventLifecycle(t *testing.T) {
	e, b := setup(t)
	s := e.State
	e.Advance(24) // the first day boundary fires for both airlines

	p := pendingOf(s, state.PlayerID)
	if p == nil || p.EventID != "strike" || p.Chosen != "" || p.ExpiresTick != 24+3*24 || p.Params["route"] != "rP" || p.Params["from"] != "LHR" {
		t.Fatalf("player prompt = %+v", p)
	}
	ai := pendingOf(s, "A1") // the AI took the default (wait): revealed in 2 days
	if ai == nil || ai.Chosen != "wait" || ai.RevealTick != 24+2*24 {
		t.Fatalf("AI = %+v", ai)
	}
	if s.Airlines[state.PlayerID].EventTicks["strike"] != 24 {
		t.Error("cooldown not recorded")
	}

	x := &command.Ctx{State: s, Data: b, Airline: state.PlayerID}
	if err := (command.ResolveEvent{Pending: p.ID, Choice: "nope"}).Validate(x); !errors.Is(err, command.ErrNoChoice) {
		t.Errorf("bad choice: %v", err)
	}
	if err := (command.ResolveEvent{Pending: ai.ID, Choice: "pay"}).Validate(x); !errors.Is(err, command.ErrNoEvent) {
		t.Errorf("someone else's event: %v", err)
	}
	cash := s.Airlines[state.PlayerID].CashCents
	e.Enqueue(command.ResolveEvent{Pending: p.ID, Choice: "pay"})
	if out := e.Advance(1); len(out.Rejected) > 0 {
		t.Fatal(out.Rejected)
	}
	pl := s.Airlines[state.PlayerID]
	if pl.CashCents != cash-payCents || pl.Reputation != 51 || pendingOf(s, state.PlayerID) != nil {
		t.Errorf("after pay: cash %d rep %v pending %+v", cash-pl.CashCents, pl.Reputation, pendingOf(s, state.PlayerID))
	}
	if n := s.News[len(s.News)-1]; n.Key != "events.strike.ended" || n.Airline != state.PlayerID || n.Params["outcome"] != "ended" || n.Params["route"] != "rP" {
		t.Errorf("news = %+v", n)
	}

	e.Advance(2*24 - 1) // day 3: the AI outcome is revealed; cooldowns hold
	if pendingOf(s, "A1") != nil || len(s.News) != 2 || s.News[1].Airline != "A1" {
		t.Errorf("AI reveal: pending %+v news %+v", pendingOf(s, "A1"), s.News)
	}
	if len(s.Pending) != 0 {
		t.Errorf("fired during cooldown: %+v", s.Pending)
	}
	if (events.System{}).Name() != "events" || (command.ResolveEvent{}).Type() != "resolveEvent" {
		t.Error("names")
	}
}

func TestExpiryTakesDefault(t *testing.T) {
	e, _ := setup(t)
	s := e.State
	e.Advance(24)
	id := pendingOf(s, state.PlayerID).ID
	e.Advance(3 * 24) // expires at the day boundary 3 days later
	p := s.Pending[id]
	if p == nil || p.Chosen != "wait" || p.RevealTick != 4*24+2*24 {
		t.Fatalf("after expiry: %+v", p)
	}
	e.Advance(2 * 24)
	if _, ok := s.Pending[id]; ok {
		t.Error("not revealed")
	}
}

func TestConditionsAndCap(t *testing.T) {
	e, b := setup(t)
	s := e.State
	b.Content.Events[0].Conditions = []string{"airline.routes >= 5"}
	cands := events.Eligible(s, b.Rules, &b.Content, &b.World, state.PlayerID)
	if len(cands) != 0 {
		t.Errorf("condition ignored: %+v", cands)
	}
	b.Content.Events[0].Conditions = nil
	if c := events.Eligible(s, b.Rules, &b.Content, &b.World, state.PlayerID); len(c) != 1 || len(c[0].Targets) != 1 {
		t.Errorf("eligible = %+v", c)
	}
	b.Content.Balance.Events.MaxPending = 0 // at the cap: no new decisions
	e.Advance(24)
	if pendingOf(s, state.PlayerID) != nil {
		t.Error("fired over the cap")
	}
}

func TestDeterministic(t *testing.T) {
	run := func() *state.State {
		e, _ := setup(t)
		e.Advance(40 * 24)
		return e.State
	}
	a, b := run(), run()
	if !reflect.DeepEqual(a.News, b.News) || !reflect.DeepEqual(a.Pending, b.Pending) {
		t.Error("runs differ")
	}
}
