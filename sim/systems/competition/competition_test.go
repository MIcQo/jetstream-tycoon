package competition_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/competition"
)

func setup(t *testing.T, from, to string) (*engine.Engine, *bundle.Bundle, *state.Market) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(3)
	s.Airlines["P"] = &state.Airline{ID: "P", Reputation: 50}
	a, _ := b.World.Airport(from)
	z, _ := b.World.Airport(to)
	key := state.MarketKey(from, to)
	s.Routes["rt1"] = &state.Route{ID: "rt1", AirlineID: "P", From: from, To: to, Km: econ.RouteKm(a, z), PriceEcoCents: 100_00, PriceBizCents: 350_00}
	m := &state.Market{Key: key, LastShares: map[state.AirlineID]float64{}}
	s.Markets[key] = m
	return engine.New(s, &b, competition.System{}), &b, m
}

func TestSeedingBySize(t *testing.T) {
	// A big market (London–Paris) gets 2–3 carriers, seeded on the next tick.
	e, b, m := setup(t, "LHR", "CDG")
	e.Advance(1)
	if !m.Seeded || len(m.Background) < 2 || len(m.Background) > 3 {
		t.Fatalf("LHR–CDG carriers: %+v", m.Background)
	}
	s := e.State
	lhr, _ := econ.EndOf(&b.World, "LHR")
	cdg, _ := econ.EndOf(&b.World, "CDG")
	r := s.Routes["rt1"]
	ref := econ.RefPriceClass(&b.Content, r.Km, econ.WealthAvg(lhr, cdg), econ.Eco)
	co := b.Content.Balance.Competition
	for _, bg := range m.Background {
		if bg.Quality < co.QualityMin || bg.Quality > co.QualityMax || bg.Weight != 1 || bg.SeatsPerDay <= 0 ||
			float64(bg.PriceEcoCents) < float64(ref)*(1-co.PriceSpread)-1 || float64(bg.PriceEcoCents) > float64(ref)*(1+co.PriceSpread)+1 {
			t.Errorf("carrier %+v (ref %d)", bg, ref)
		}
	}
	before := append([]state.BackgroundCarrier(nil), m.Background...)
	e.Advance(5) // seeding happens once
	for i := range before {
		if m.Background[i] != before[i] {
			t.Error("reseeded within the day")
		}
	}
	// A tiny market gets at most one.
	small, _, sm := setup(t, "IUE", "SEA") // Niue–Seattle: about 12 passengers a day
	small.Advance(1)
	if !sm.Seeded || len(sm.Background) > 1 {
		t.Errorf("tiny market carriers: %d", len(sm.Background))
	}
}

func TestDailyDriftShrinkAndUndercut(t *testing.T) {
	e, b, m := setup(t, "LHR", "CDG")
	s := e.State
	e.Advance(1)
	m.Background[0].PriceEcoCents = 1 // far below: drifts up toward the reference
	r := s.Routes["rt1"]
	lhr, _ := econ.EndOf(&b.World, "LHR")
	cdg, _ := econ.EndOf(&b.World, "CDG")
	d := econ.Demand(s, &b.Content, lhr, cdg, r.Km)
	m.RealSeats = int(d) // real airlines cover all demand: carriers shrink to the minimum
	e.Advance(23)
	co := b.Content.Balance.Competition
	if m.Background[0].PriceEcoCents <= 1 {
		t.Errorf("fare did not drift: %+v", m.Background[0])
	}
	for _, bg := range m.Background {
		if bg.Weight != co.MinWeight {
			t.Errorf("weight %v, want %v", bg.Weight, co.MinWeight)
		}
	}

	// The player holds 80% for undercutDays: carriers undercut its fare.
	m.LastShares = map[state.AirlineID]float64{"P": 0.8}
	var notes []engine.Notification
	for range 40 {
		out := e.Advance(24)
		notes = append(notes, out.Notifications...)
		m.LastShares = map[state.AirlineID]float64{"P": 0.8}
		if len(notes) > 0 {
			break
		}
	}
	if len(notes) == 0 || notes[0].Key != "notifications.competitor.undercut" || notes[0].Params["from"] != "LHR" {
		t.Fatalf("notifications %+v", notes)
	}
	for _, bg := range m.Background {
		if float64(bg.PriceEcoCents) > float64(r.PriceEcoCents)*(1-co.UndercutMin)+1 || float64(bg.PriceBizCents) > float64(r.PriceBizCents)*(1-co.UndercutMin)+1 {
			t.Errorf("not undercut: %+v (player %d/%d)", bg, r.PriceEcoCents, r.PriceBizCents)
		}
	}
	if m.LeaderDays != 0 {
		t.Errorf("leader days not reset: %d", m.LeaderDays)
	}
	// A balanced market resets the count.
	m.LeaderDays = 3
	m.LastShares = map[state.AirlineID]float64{"P": 0.3}
	e.Advance(24)
	if m.LeaderDays != 0 {
		t.Error("count not reset")
	}
}

func TestMarketWithoutRouteOrCarriers(t *testing.T) {
	e, _, m := setup(t, "LHR", "CDG")
	delete(e.State.Routes, "rt1")
	e.Advance(1)
	if m.Seeded {
		t.Error("seeded a market nobody flies")
	}
	// An AI leader is undercut silently; a market with no carriers never undercuts.
	e2, _, m2 := setup(t, "LHR", "CDG")
	e2.State.Routes["rt1"].AirlineID = "A1"
	e2.Advance(1)
	m2.Background = nil
	m2.LastShares = map[state.AirlineID]float64{"A1": 0.9}
	out := e2.Advance(24 * 10)
	if len(out.Notifications) != 0 || m2.LeaderDays < 7 {
		t.Errorf("notes %v leader days %d", out.Notifications, m2.LeaderDays)
	}
	_ = effects.StatDemand
	if (competition.System{}).Name() != "competition" {
		t.Error("name")
	}
}
