package econ_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestClassDemandAndFares(t *testing.T) {
	b, a, z, km := ends(t, "LHR", "CDG")
	s := state.New(1)
	eco, biz := econ.ClassDemand(s, &b.Content, a, z, km)
	d := econ.Demand(s, &b.Content, a, z, km)
	share := econ.BusinessShare(&b.Content, a, z)
	if math.Abs(eco+biz-d) > 1e-9 || math.Abs(biz-d*share) > 1e-9 || share < b.Content.Balance.Demand.BusinessShareMin || share > b.Content.Balance.Demand.BusinessShareMax {
		t.Errorf("eco %v biz %v of %v (share %v)", eco, biz, d, share)
	}
	// A business season modifier moves demand between the classes, not the total.
	_ = effects.Add(s, state.Modifier{Source: "x", Scope: effects.ScopeGlobal, Stat: effects.StatBusinessDemand, Op: effects.OpMul, Value: 2})
	eco2, biz2 := econ.ClassDemand(s, &b.Content, a, z, km)
	if math.Abs(biz2-2*biz) > 1e-9 || math.Abs(eco2+biz2-d) > 1e-9 {
		t.Errorf("with business ×2: eco %v biz %v", eco2, biz2)
	}
	// Business never exceeds the whole market.
	_ = effects.Add(s, state.Modifier{Source: "y", Scope: effects.ScopeGlobal, Stat: effects.StatBusinessDemand, Op: effects.OpMul, Value: 3})
	if e, bz := econ.ClassDemand(s, &b.Content, a, z, km); e < 0 || bz > d+1e-9 {
		t.Errorf("capped: eco %v biz %v", e, bz)
	}

	if got := econ.RefPriceClass(&b.Content, 1000, 1, econ.Biz); got != econ.RefPriceClass(&b.Content, 1000, 1, econ.Eco)*35/10 {
		t.Errorf("business reference %d", got)
	}
	p := b.Content.Balance.Pricing
	if econ.Elasticity(p, econ.Biz) != p.ElasticityBiz || econ.Elasticity(p, econ.Eco) != p.ElasticityEco {
		t.Error("elasticity")
	}
	sb := content.ServiceBalance{Base: 0.7, ConditionWeight: 0.3, BusinessMultiplier: 2}
	if got := econ.ServiceFactorClass(sb, 0.5, 0, 0, econ.Biz); math.Abs(got-(0.7+0.3)) > 1e-12 {
		t.Errorf("business service = %v", got)
	}
	if got := econ.ServiceFactorClass(sb, 0.5, 0, 0, econ.Eco); math.Abs(got-0.85) > 1e-12 {
		t.Errorf("economy service = %v", got)
	}
}

func TestBusinessShareFormula(t *testing.T) {
	c := &content.Content{}
	c.Balance.Demand = content.DemandBalance{BusinessShareMin: 0.05, BusinessShareMax: 0.25}
	end := func(p float64) econ.End {
		return econ.End{Country: content.Country{Stats: content.CountryStats{Business: p}}}
	}
	for _, tc := range []struct{ a, b, want float64 }{{0, 0, 0.05}, {1, 1, 0.25}, {1, 0, 0.15}, {2, 2, 0.25}} {
		if got := econ.BusinessShare(c, end(tc.a), end(tc.b)); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("profiles %v/%v = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// Business attractiveness uses the business fare and elasticity.
func TestAttractivenessByClass(t *testing.T) {
	b, a, z, km := ends(t, "LHR", "CDG")
	s := state.New(1)
	s.Airlines["P"] = &state.Airline{ID: "P", Reputation: 50}
	w := econ.WealthAvg(a, z)
	r := &state.Route{ID: "rt1", AirlineID: "P", From: "LHR", To: "CDG", Km: km,
		PriceEcoCents: econ.RefPriceClass(&b.Content, km, w, econ.Eco), PriceBizCents: econ.RefPriceClass(&b.Content, km, w, econ.Biz)}
	base := econ.AttractivenessClass(s, &b.Content, &b.World, r, econ.Biz)
	r.PriceBizCents *= 2
	dear := econ.AttractivenessClass(s, &b.Content, &b.World, r, econ.Biz)
	if math.Abs(dear/base-math.Pow(0.5, b.Content.Balance.Pricing.ElasticityBiz)) > 1e-9 {
		t.Errorf("business at twice the fare: ×%v", dear/base)
	}
	if econ.AttractivenessClass(s, &b.Content, &b.World, r, econ.Eco) != econ.Attractiveness(s, &b.Content, &b.World, r) {
		t.Error("economy wrapper")
	}
	m, _ := b.Content.Plane("swift_90")
	if econ.PlaneSeatUnits(m, 1) != m.SeatUnits || econ.PlaneSeatUnits(m, 3) != m.SeatUnits+m.Levels[0].SeatUnits+m.Levels[1].SeatUnits || econ.PlaneSeatUnits(m, 9) != econ.PlaneSeatUnits(m, 3) {
		t.Error("seat units by level")
	}
}

func TestMarketSharesWithBackground(t *testing.T) {
	b, a, z, km := ends(t, "LHR", "CDG")
	s := state.New(1)
	s.Airlines["P"] = &state.Airline{ID: "P", Reputation: 50}
	w := econ.WealthAvg(a, z)
	ref := econ.RefPriceClass(&b.Content, km, w, econ.Eco)
	r := &state.Route{ID: "rt1", AirlineID: "P", From: "LHR", To: "CDG", Km: km, PriceEcoCents: ref, PriceBizCents: econ.RefPriceClass(&b.Content, km, w, econ.Biz)}
	mine := econ.AttractivenessClass(s, &b.Content, &b.World, r, econ.Eco)
	bg := []state.BackgroundCarrier{{PriceEcoCents: ref, PriceBizCents: r.PriceBizCents, Quality: 1, Weight: 1}, {PriceEcoCents: ref * 2, Quality: 1, Weight: 0.5}}
	bgA := econ.BackgroundAttractiveness(&b.Content, ref, bg[0], econ.Eco)
	bgB := econ.BackgroundAttractiveness(&b.Content, ref, bg[1], econ.Eco)
	if bgA != 1 || math.Abs(bgB-0.5*math.Pow(0.5, 1.5)) > 1e-12 {
		t.Errorf("background attractiveness %v %v", bgA, bgB)
	}
	got := econ.MarketShares(s, &b.Content, &b.World, []*state.Route{r}, bg, a, z, econ.Eco)
	if len(got) != 1 || math.Abs(got[0]-mine/(mine+bgA+bgB)) > 1e-12 {
		t.Errorf("share %v", got)
	}
	// Alone (no carriers): min(1, A).
	if alone := econ.MarketShares(s, &b.Content, &b.World, []*state.Route{r}, nil, a, z, econ.Eco); alone[0] != min(1, mine) {
		t.Errorf("alone %v", alone)
	}
	if len(econ.MarketShares(s, &b.Content, &b.World, nil, bg, a, z, econ.Eco)) != 0 {
		t.Error("no routes")
	}
}
