package aging_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/aging"
)

func TestOneYearOfAging(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Planes["pl1"] = &state.Plane{ID: "pl1", DepFactor: 1, Condition: 0.9}
	engine.New(s, &b, aging.System{}).Advance(365 * 24)
	p := s.Planes["pl1"]
	// dailyDepreciation ≈ 0.88^(1/365) (8 digits in balance.yaml): 12% of value lost per year.
	if p.AgeDays != 365 || math.Abs(p.DepFactor-0.88) > 1e-5 || p.Condition != 0.9 {
		t.Errorf("after a year: %+v", p)
	}
	if (aging.System{}).Name() != "aging" {
		t.Error("name")
	}
}
