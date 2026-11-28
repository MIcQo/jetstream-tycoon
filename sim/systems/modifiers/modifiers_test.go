package modifiers_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/modifiers"
)

func add(t *testing.T, s *state.State, m state.Modifier) {
	t.Helper()
	if err := effects.Add(s, m); err != nil {
		t.Fatal(err)
	}
}

func TestSystemPrunesEveryTick(t *testing.T) {
	s := state.New(1)
	add(t, s, state.Modifier{Source: "x", Scope: effects.ScopeGlobal, Stat: effects.StatDemand, Op: effects.OpMul, Value: 2, ExpiresTick: 3})
	e := engine.New(s, nil, modifiers.System{})
	e.Advance(2) // tick 2: still active
	if len(s.Modifiers) != 1 {
		t.Fatal("pruned too early")
	}
	e.Advance(1) // tick 3: expired
	if len(s.Modifiers) != 0 {
		t.Fatal("not pruned at its expiry tick")
	}
	if (modifiers.System{}).Name() != "effects" {
		t.Error("name")
	}
}
