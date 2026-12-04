package season_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/modifiers"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/season"
)

func TestSeasonModifiers(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Routes["rt1"] = &state.Route{ID: "rt1", From: "LHR", To: "PMI"}
	e := engine.New(s, &b, modifiers.System{}, season.System{})
	e.Advance(1) // day 0: set on the first tick
	gb, _ := b.World.Country("GB")
	es, _ := b.World.Country("ES")
	check := func(iso string, f econ.SeasonFactors, day int64) {
		t.Helper()
		target := effects.Target{Country: iso}
		if got := effects.Apply(s, effects.StatDemand, 1, target); got != f.Demand {
			t.Errorf("%s day %d demand = %v, want %v", iso, day, got, f.Demand)
		}
		if got := effects.Apply(s, effects.StatBusinessDemand, 1, target); got != f.Business {
			t.Errorf("%s day %d business = %v, want %v", iso, day, got, f.Business)
		}
	}
	check("GB", econ.Season(&b.Content, gb, 0), 0)
	check("ES", econ.Season(&b.Content, es, 0), 0)
	if len(s.Modifiers) != 4 {
		t.Fatalf("modifiers = %d, want 2 per flown country", len(s.Modifiers))
	}
	e.Advance(24 * 200) // August: values follow the day
	check("ES", econ.Season(&b.Content, es, s.Day()), s.Day())
	if len(s.Modifiers) != 4 {
		t.Errorf("modifiers piled up: %d", len(s.Modifiers))
	}
	// A route to a new country mid-day gets modifiers on the next tick.
	s.Routes["rt2"] = &state.Route{ID: "rt2", From: "LHR", To: "JFK"}
	e.Advance(1)
	if len(s.Modifiers) != 6 {
		t.Errorf("after a new route: %d modifiers", len(s.Modifiers))
	}
	// No routes: they expire at the end of the day.
	s.Routes = map[state.ID]*state.Route{}
	e.Advance(24)
	if len(s.Modifiers) != 0 {
		t.Errorf("modifiers of unflown countries remain: %d", len(s.Modifiers))
	}
	if (season.System{}).Name() != "season" {
		t.Error("name")
	}
}
