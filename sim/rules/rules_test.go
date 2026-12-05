package rules_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func world(t *testing.T) (*state.State, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(1)
	s.Tick = 40*24 + 5
	s.Airlines["P"] = &state.Airline{ID: "P", CashCents: 5_000_000_00, Reputation: 60, Hubs: []string{"LHR"}, Status: state.StatusOK,
		History: []state.DaySummary{{Flows: map[string]int64{state.CatTickets: 100_00}, OperatingCents: 40_00}, {Flows: map[string]int64{state.CatTickets: 200_00}, OperatingCents: -10_00}}}
	s.Countries["GB"] = &state.Country{ISO2: "GB", OwnerID: "P"}
	s.Airports["LHR"] = &state.Airport{IATA: "LHR", Level: 4, Active: true}
	s.Airports["EDI"] = &state.Airport{IATA: "EDI", Level: 3, Active: true}
	s.LandingRights["P:CDG"] = &state.LandingRight{AirlineID: "P", IATA: "CDG", ExpiresTick: 1e9}
	s.Routes["rt1"] = &state.Route{ID: "rt1", AirlineID: "P", From: "LHR", To: "EDI", Today: state.RouteDay{Pax: 80, Seats: 100}}
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: "P", ModelID: "skylark_50", Level: 1, Condition: 0.5, DepFactor: 1, RouteID: "rt1"}
	s.Planes["pl2"] = &state.Plane{ID: "pl2", AirlineID: "A1", ModelID: "skylark_50", Level: 1, Condition: 0.5, DepFactor: 1, RouteID: "rtx"}
	s.Missions["m1"] = &state.Mission{ID: "m1", Status: state.MissionActive}
	s.Missions["m2"] = &state.Mission{ID: "m2", Status: state.MissionOffered}
	s.LandingRights["P:FRA"] = &state.LandingRight{AirlineID: "P", IATA: "FRA", ExpiresTick: 1}
	return s, &b
}

func TestEnvAndExpressions(t *testing.T) {
	s, b := world(t)
	env := rules.NewEnv(s, &b.Content, &b.World, "P", map[string]string{"airport": "EDI"})
	conds := []string{
		"day == 40 && month == 2",
		"airline.cash == 500000000 && airline.reputation == 60.0",
		"airline.routes == 1 && airline.planes == 1 && airline.countries == 1 && airline.hubs == 1",
		"airline.airports == 3", // LHR and EDI open, CDG leased
		"airline.revenue30d == 30000 && airline.profit30d == 3000 && airline.paxToday == 80",
		"hasRoute('EDI', 'LHR') && !hasRoute('LHR', 'CDG')",
		"distanceKm('LHR', params.airport) > 500 && distanceKm('LHR', 'XXX') == 0",
		"ownsCountry('GB') && !ownsCountry('FR') && airportLevel('LHR') == 4 && airportLevel('XXX') == 0",
		"routePax('LHR', 'EDI') == 80 && routeLoad('EDI', 'LHR') == 0.8 && routeLoad('LHR', 'CDG') == 0.0",
		"max(1, 2) == 2 && round(2.6) == 3.0 && abs(-1) == 1",
		"airline.regions == 1 && rank() == 1",
		"airline.assigned == 1 && airline.landingRights == 1 && airline.missions == 1 && airline.profitYesterday == -1000",
	}
	formulas := []string{"airline.revenue30d * 0.1", "max(200000, airline.cash / 100)"}
	progs, err := rules.NewPrograms(conds, formulas)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range conds {
		if ok, err := progs.Check(c, env); err != nil || !ok {
			t.Errorf("%s: %v %v", c, ok, err)
		}
	}
	if v, err := progs.Value(formulas[0], env); err != nil || v != 3000 {
		t.Errorf("formula: %v %v", v, err)
	}
	if v, err := progs.Value(formulas[1], env); err != nil || v != 5_000_000 {
		t.Errorf("formula 2: %v %v", v, err)
	}
	if ok, err := progs.All(nil, env); !ok || err != nil {
		t.Error("no conditions should hold")
	}
	if _, err := progs.Check("1 == 1", env); !errors.Is(err, rules.ErrUnknown) {
		t.Errorf("uncompiled: %v", err)
	}
	if len(progs.Sources()) != len(conds)+len(formulas) {
		t.Errorf("sources %v", progs.Sources())
	}
	if lr := econ.AirportLevel(s, mustAirport(t, b, "EDI")); lr != 3 {
		t.Error(lr)
	}
}

func mustAirport(t *testing.T, b *bundle.Bundle, iata string) content.Airport {
	t.Helper()
	a, ok := b.World.Airport(iata)
	if !ok {
		t.Fatal(iata)
	}
	return a
}

func TestCompileRejects(t *testing.T) {
	for _, src := range []string{"2 ** 3 > 1", "2 ^ 3 > 1", "airline.nope > 1", "keys(params) != nil", "now() != nil", "1 +"} {
		if _, err := rules.Compile(src, rules.Bool); err == nil {
			t.Errorf("%s compiled", src)
		}
	}
	if _, err := rules.Compile("2 ** 3", rules.Number); !errors.Is(err, rules.ErrForbidden) {
		t.Errorf("pow: %v", err)
	}
	if _, err := rules.Compile("airline.cash", rules.Bool); err == nil {
		t.Error("number as bool")
	}
}

func TestApply(t *testing.T) {
	s, b := world(t)
	env := rules.NewEnv(s, &b.Content, &b.World, "P", nil)
	progs, err := rules.NewPrograms(nil, []string{"-250000", "-5", "0.3"})
	if err != nil {
		t.Fatal(err)
	}
	subj := rules.Subject{Airline: "P", Scope: effects.ScopePlane, Target: "pl1"}
	err = progs.Apply(s, env, subj, "event:test", []content.EffectSpec{
		{Scope: rules.ScopeTarget, Stat: effects.StatReliability, Op: effects.OpMul, Value: 0.9, Days: 3},
		{Scope: effects.ScopeAirline, Stat: effects.StatDemand, Op: effects.OpMul, Value: 1.2},
		{Scope: effects.ScopeGlobal, Stat: effects.StatFuelPrice, Op: effects.OpMul, Value: 1.5, Days: 1},
	}, []content.ActionSpec{{Action: "cash", Formula: "-250000"}, {Action: "reputation", Formula: "-5"}, {Action: "condition", Formula: "0.3"}})
	if err != nil {
		t.Fatal(err)
	}
	p := s.Airlines["P"]
	if p.CashCents != 5_000_000_00-250000 || p.Today[state.CatEvents] != -250000 || p.Reputation != 55 || s.Planes["pl1"].Condition != 0.8 {
		t.Errorf("actions: cash %d ledger %v rep %v cond %v", p.CashCents, p.Today, p.Reputation, s.Planes["pl1"].Condition)
	}
	if got := effects.Apply(s, effects.StatReliability, 1, effects.Target{Airline: "P", Plane: "pl1"}); got != 0.9 {
		t.Errorf("reliability %v", got)
	}
	if got := effects.Apply(s, effects.StatDemand, 1, effects.Target{Airline: "P"}); got != 1.2 {
		t.Errorf("demand %v", got)
	}
	if got := effects.Apply(s, effects.StatDemand, 1, effects.Target{Airline: "A1"}); got != 1 {
		t.Errorf("other airline demand %v", got)
	}
	if len(s.Modifiers) != 3 {
		t.Errorf("modifiers %d", len(s.Modifiers))
	}
	for _, m := range s.Modifiers {
		if m.Stat == effects.StatReliability && m.ExpiresTick != s.Tick+72 {
			t.Errorf("expiry %d", m.ExpiresTick)
		}
	}
	bad := progs.Apply(s, env, subj, "x", []content.EffectSpec{{Scope: "global", Stat: "nope", Op: "mul"}}, []content.ActionSpec{{Action: "cash", Formula: "1+1"}})
	if bad == nil {
		t.Error("bad specs applied")
	}
}

func TestValidate(t *testing.T) {
	c := &content.Content{Events: []content.Event{{ID: "e", Conditions: []string{"airline.cash >"}, Choices: []content.Choice{{ID: "a", Outcomes: []content.Outcome{{
		Effects: []content.EffectSpec{{Scope: "moon", Stat: "nope", Op: "pow"}},
		Actions: []content.ActionSpec{{Action: "teleport", Formula: "1"}},
	}}}}}}}
	_, err := rules.Validate(c)
	if err == nil {
		t.Fatal("bad content passed")
	}
	for _, want := range []string{"scope", "stat", "op", "action", "airline.cash"} {
		if !contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
	if _, err := bundle.Load(); err != nil {
		t.Fatal(err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestRegionsAndRank(t *testing.T) {
	s, b := world(t)
	s.Routes["rt2"] = &state.Route{ID: "rt2", AirlineID: "P", From: "LHR", To: "JFK"}
	s.Routes["rt3"] = &state.Route{ID: "rt3", AirlineID: "P", From: "XXX", To: "SYD"}
	s.Airlines["A1"] = &state.Airline{ID: "A1", CashCents: 1 << 50, Status: state.StatusOK}
	s.Airlines["A2"] = &state.Airline{ID: "A2", CashCents: 1 << 51, Status: state.StatusBankrupt}
	s.Airlines["A3"] = &state.Airline{ID: "A3", CashCents: 1, Status: state.StatusOK}
	env := rules.NewEnv(s, &b.Content, &b.World, "P", nil)
	if env.Airline.Regions != 3 { // Europe, Americas, Oceania; XXX is unknown
		t.Errorf("regions %d", env.Airline.Regions)
	}
	if r := env.Rank(); r != 2 {
		t.Errorf("rank %d: only A1 is ahead (A2 is bankrupt, A3 behind)", r)
	}
	s.Airlines["A1"].CashCents = s.Airlines["P"].CashCents // a tie keeps first place
	if r := rules.NewEnv(s, &b.Content, &b.World, "P", nil).Rank(); r != 1 {
		t.Errorf("tie rank %d", r)
	}
}
