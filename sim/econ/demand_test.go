package econ_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func ends(t *testing.T, from, to string) (*bundle.Bundle, econ.End, econ.End, int) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	a, okA := econ.EndOf(&b.World, from)
	z, okZ := econ.EndOf(&b.World, to)
	if !okA || !okZ {
		t.Fatalf("unknown airports %s %s", from, to)
	}
	return &b, a, z, econ.RouteKm(a.Airport, z.Airport)
}

// balance.yaml calibrates d0 so London–Paris has about 10k passengers a day.
func TestBaseDemandCalibration(t *testing.T) {
	b, a, z, km := ends(t, "LHR", "CDG")
	d := econ.BaseDemand(&b.Content, a, z, km)
	if d < 3_000 || d > 30_000 {
		t.Errorf("LHR–CDG demand %.0f/day (km %d), want about 10k", d, km)
	}
	// Symmetric, and smaller for a far, small pair.
	if d2 := econ.BaseDemand(&b.Content, z, a, km); d2 != d {
		t.Errorf("not symmetric: %v vs %v", d, d2)
	}
	_, c, e, km2 := ends(t, "LHR", "JER")
	if far := econ.BaseDemand(&b.Content, c, e, km2); far >= d {
		t.Errorf("LHR–JER %.0f ≥ LHR–CDG %.0f", far, d)
	}
	if econ.BaseDemand(&b.Content, a, z, 0) <= d {
		t.Error("km 0 must be treated as 1")
	}
}

func TestBaseDemandFormula(t *testing.T) {
	c := &content.Content{}
	c.Balance.Demand = content.DemandBalance{D0: 2, MediumAirportShare: 0.5}
	a := econ.End{Airport: content.Airport{Size: "large"}, City: content.City{PopFactor: 100}, Country: content.Country{Stats: content.CountryStats{Wealth: 1}}}
	b := econ.End{Airport: content.Airport{Size: "medium"}, City: content.City{PopFactor: 50}, Country: content.Country{Stats: content.CountryStats{Wealth: 2}}}
	// 2 · 100 · 50 / 1^0.8 · 1.5 · 1 · 0.5 = 7500
	if got := econ.BaseDemand(c, a, b, 1); math.Abs(got-7500) > 1e-9 {
		t.Errorf("demand = %v", got)
	}
	// Both large: no size discount; both medium: 0.25.
	b.Airport.Size = "large"
	if got := econ.BaseDemand(c, a, b, 1); math.Abs(got-15000) > 1e-9 {
		t.Errorf("large–large = %v", got)
	}
	a.Airport.Size, b.Airport.Size = "medium", "medium"
	if got := econ.BaseDemand(c, a, b, 32); math.Abs(got-15000*0.25/16) > 1e-9 { // 32^0.8 = 16
		t.Errorf("medium–medium at 32 km = %v", got)
	}
}

func TestDemandMods(t *testing.T) {
	b, a, z, km := ends(t, "LHR", "CDG")
	s := state.New(1)
	base := econ.BaseDemand(&b.Content, a, z, km)
	if got := econ.Demand(s, &b.Content, a, z, km); got != base {
		t.Fatalf("no modifiers: %v vs %v", got, base)
	}
	mod := func(scope, target string, v float64) {
		if err := effects.Add(s, state.Modifier{Source: scope + target, Scope: scope, Target: target, Stat: effects.StatDemand, Op: effects.OpMul, Value: v}); err != nil {
			t.Fatal(err)
		}
	}
	mod(effects.ScopeGlobal, "", 1.2) // counts once
	if got := econ.Demand(s, &b.Content, a, z, km); math.Abs(got/base-1.2) > 1e-12 {
		t.Errorf("global ×1.2 gave ×%v", got/base)
	}
	mod(effects.ScopeCountry, "FR", 1.44) // one end: half in log terms → ×1.2
	if got := econ.Demand(s, &b.Content, a, z, km); math.Abs(got/base-1.44) > 1e-12 {
		t.Errorf("global ×1.2 and FR ×1.44 gave ×%v", got/base)
	}
}

func TestPricing(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := b.Content.Balance.Pricing
	// ($25 + $0.09 · 1000) · 1.2 = $138
	if got := econ.RefPrice(&b.Content, 1000, 1.2); got != 138_00 {
		t.Errorf("ref = %d", got)
	}
	for _, tc := range []struct {
		price int64
		want  float64
	}{
		{100_00, 1},
		{25_00, 2},     // 4^1.5 = 8 → clamped to max
		{400_00, 0.125}, // 0.25^1.5
		{10_000_00, 0.1},
		{0, 2},
	} {
		if got := econ.PriceFactor(p, 100_00, tc.price, 1.5); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("price %d: factor %v, want %v", tc.price, got, tc.want)
		}
	}
	sb := content.ServiceBalance{Base: 0.7, ConditionWeight: 0.3, PlaneLevelWeight: 0.05, AirportLevelWeight: 0.03}
	if got := econ.ServiceFactor(sb, 0.5, 2, 4); math.Abs(got-(0.7+0.15+0.1+0.12)) > 1e-12 {
		t.Errorf("service = %v", got)
	}
	if econ.RepFactor(50) != 1 || econ.RepFactor(0) != 0.5 {
		t.Error("reputation factor")
	}
}

func TestAttractivenessAndShares(t *testing.T) {
	b, a, z, km := ends(t, "LHR", "CDG")
	s := state.New(1)
	s.Airlines["P"] = &state.Airline{ID: "P", Reputation: 50}
	ref := econ.RefPrice(&b.Content, km, econ.WealthAvg(a, z))
	r := &state.Route{ID: "rt1", AirlineID: "P", From: "LHR", To: "CDG", Km: km, PriceEcoCents: ref}
	got := econ.Attractiveness(s, &b.Content, &b.World, r)
	sb := b.Content.Balance.Service
	want := sb.Base + sb.ConditionWeight + sb.PlaneLevelWeight + 3*sb.AirportLevelWeight // price 1, rep 1
	if math.Abs(got-want) > 1e-12 {
		t.Errorf("attractiveness = %v, want %v", got, want)
	}
	// Twice the reference price: price factor 0.5^1.5.
	r.PriceEcoCents = ref * 2
	if v := econ.Attractiveness(s, &b.Content, &b.World, r); math.Abs(v-want*math.Pow(0.5, 1.5)) > 1e-12 {
		t.Errorf("at twice the price = %v", v)
	}
	r.PriceEcoCents = ref
	s.Airlines["P"].Reputation = 80
	if v := econ.Attractiveness(s, &b.Content, &b.World, r); math.Abs(v-want*1.3) > 1e-12 {
		t.Errorf("reputation 80 = %v", v)
	}
	s.Airlines["P"].Reputation = 50
		// A worn fleet lowers it; a modifier raises it.
	s.Planes["pl1"] = &state.Plane{ID: "pl1", Condition: 0.5, Level: 3}
	r.PlaneIDs = []state.ID{"pl1", "pl9"} // pl9 missing: counted as an empty seat in the average
	if cond, lvl := econ.RouteFleet(s, r); cond != 0.25 || lvl != 1.5 {
		t.Errorf("fleet = %v %v", cond, lvl)
	}
	_ = effects.Add(s, state.Modifier{Source: "ad", Scope: effects.ScopeRoute, Target: "rt1", Stat: effects.StatAttractiveness, Op: effects.OpMul, Value: 2})
	if v := econ.Attractiveness(s, &b.Content, &b.World, r); v <= got {
		t.Errorf("attractiveness with ×2 modifier = %v", v)
	}
	if econ.Attractiveness(s, &b.Content, &b.World, &state.Route{AirlineID: "P", From: "ZZZ", To: "CDG"}) != 0 {
		t.Error("unknown airport")
	}
	if econ.Attractiveness(s, &b.Content, &b.World, &state.Route{AirlineID: "X", From: "LHR", To: "CDG"}) != 0 {
		t.Error("unknown airline")
	}

	for name, tc := range map[string]struct{ in, want []float64 }{
		"alone, weak":   {[]float64{0.8}, []float64{0.8}},
		"alone, strong": {[]float64{1.3}, []float64{1}},
		"two":           {[]float64{1, 3}, []float64{0.25, 0.75}},
		"all zero":      {[]float64{0, 0}, []float64{0, 0}},
	} {
		got := econ.Shares(tc.in)
		for i := range got {
			if math.IsNaN(got[i]) || math.Abs(got[i]-tc.want[i]) > 1e-12 {
				t.Errorf("%s: shares %v, want %v", name, got, tc.want)
			}
		}
	}
}
