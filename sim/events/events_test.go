package events_test

import (
	"reflect"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func world(t *testing.T, evs ...content.Event) (*state.State, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	b.Content.Events = evs
	b.Content.Balance.Events.NewsKept = 3
	if b.Rules, err = rules.Validate(&b.Content); err != nil {
		t.Fatal(err)
	}
	s := state.New(5)
	s.Tick = 48
	s.Airlines[state.PlayerID] = &state.Airline{ID: state.PlayerID, Controller: state.ControllerHuman, CashCents: 1_000_000, Reputation: 50}
	s.Airlines["A1"] = &state.Airline{ID: "A1", Controller: state.ControllerAI, CashCents: 1_000_000, Reputation: 50}
	s.Routes["r1"] = &state.Route{ID: "r1", AirlineID: state.PlayerID, From: "LHR", To: "CDG"}
	s.Routes["r2"] = &state.Route{ID: "r2", AirlineID: state.PlayerID, From: "CDG", To: "AMS"}
	s.Routes["r3"] = &state.Route{ID: "r3", AirlineID: "A1", From: "JFK", To: "BOS"}
	s.Planes["p1"] = &state.Plane{ID: "p1", AirlineID: state.PlayerID, ModelID: "skylark_50"}
	s.Planes["p2"] = &state.Plane{ID: "p2", AirlineID: "A1", ModelID: "swift_90"}
	return s, &b
}

func TestTargets(t *testing.T) {
	s, b := world(t)
	w := &b.World
	cases := map[string][]map[string]string{
		content.TargetAirline: {{}},
		content.TargetRoute:   {{"route": "r1", "from": "LHR", "to": "CDG"}, {"route": "r2", "from": "CDG", "to": "AMS"}},
		content.TargetPlane:   {{"plane": "p1", "model": "skylark_50"}},
		content.TargetAirport: {{"airport": "AMS"}, {"airport": "CDG"}, {"airport": "LHR"}},
		content.TargetCountry: {{"country": "FR"}, {"country": "GB"}, {"country": "NL"}},
	}
	for kind, want := range cases {
		if got := events.Targets(s, w, state.PlayerID, kind); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", kind, got, want)
		}
	}
	if got := events.Targets(s, w, "A9", content.TargetRoute); got != nil {
		t.Errorf("no routes: %v", got)
	}
}

func TestDefaultAndChoice(t *testing.T) {
	e := &content.Event{Choices: []content.Choice{{ID: "a"}, {ID: "b", Default: true}, {ID: "c"}}}
	if events.Default(e).ID != "b" {
		t.Error("marked default")
	}
	e.Choices[1].Default = false
	if events.Default(e).ID != "c" {
		t.Error("last is the default")
	}
	if events.Choice(e, "a") != &e.Choices[0] || events.Choice(e, "x") != nil {
		t.Error("choice lookup")
	}
}

func TestCost(t *testing.T) {
	s, b := world(t, content.Event{ID: "e", Choices: []content.Choice{{ID: "f", Cost: "airline.cash / 10", MinCostCents: 50}}})
	pe := &state.PendingEvent{Airline: state.PlayerID}
	ch := &b.Content.Events[0].Choices[0]
	if c, err := events.Cost(s, b, pe, ch); err != nil || c != 100_000 {
		t.Errorf("formula: %d %v", c, err)
	}
	ch.MinCostCents = 200_000
	if c, _ := events.Cost(s, b, pe, ch); c != 200_000 {
		t.Errorf("min: %d", c)
	}
	free := &content.Choice{MinCostCents: 7}
	if c, err := events.Cost(s, b, pe, free); err != nil || c != 7 {
		t.Errorf("no formula: %d %v", c, err)
	}
}

// decision: pay 100 now for +3 reputation or wait (default) 2 days for a
// 30/70 roll; one: single choice, applies at once.
func decision() content.Event {
	return content.Event{ID: "decision", Kind: content.EventIncident, Weight: 1, ExpiresDays: 3, Target: content.TargetRoute,
		Choices: []content.Choice{
			{ID: "pay", MinCostCents: 100, Outcomes: []content.Outcome{
				{ID: "done", Chance: 1, MessageKey: "k.done", Actions: []content.ActionSpec{{Action: "reputation", Formula: "3"}}},
			}},
			{ID: "wait", RevealAfterDays: 2, Outcomes: []content.Outcome{
				{ID: "good", Chance: 0.3, MessageKey: "k.good"},
				{ID: "bad", Chance: 0.7, MessageKey: "k.bad", Effects: []content.EffectSpec{{Scope: rules.ScopeTarget, Stat: "routeSuspended", Op: "set", Value: 1, Days: 1}}},
			}},
		}}
}

func one() content.Event {
	return content.Event{ID: "one", Kind: content.EventNews, Weight: 1, Choices: []content.Choice{{ID: "ok", Outcomes: []content.Outcome{
		{ID: "o", Chance: 1, MessageKey: "k.one", Actions: []content.ActionSpec{{Action: "cash", Formula: "-500"}}},
	}}}}
}

func TestFire(t *testing.T) {
	s, b := world(t, decision(), one())
	d, o := &b.Content.Events[0], &b.Content.Events[1]
	params := map[string]string{"route": "r1", "from": "LHR", "to": "CDG"}

	events.Fire(s, b, d, state.PlayerID, params) // the player decides: waits
	if len(s.Pending) != 1 || s.Airlines[state.PlayerID].EventTicks["decision"] != 48 {
		t.Fatalf("pending %+v", s.Pending)
	}
	for _, pe := range s.Pending {
		if pe.Chosen != "" || pe.ExpiresTick != 48+3*24 || pe.Airline != state.PlayerID || !reflect.DeepEqual(pe.Params, params) {
			t.Errorf("prompt %+v", pe)
		}
	}

	events.Fire(s, b, d, "A1", params) // the AI takes the default (wait): a delayed reveal
	var ai *state.PendingEvent
	for _, id := range state.SortedKeys(s.Pending) {
		if s.Pending[id].Airline == "A1" {
			ai = s.Pending[id]
		}
	}
	if ai == nil || ai.Chosen != "wait" || ai.RevealTick != 48+2*24 || ai.ExpiresTick != 0 {
		t.Fatalf("AI %+v", ai)
	}

	cash := s.Airlines[state.PlayerID].CashCents
	events.Fire(s, b, o, state.PlayerID, nil) // one choice: applied now, news added
	if len(s.Pending) != 2 || s.Airlines[state.PlayerID].CashCents != cash-500 {
		t.Errorf("single choice: pending %d cash %d", len(s.Pending), cash-s.Airlines[state.PlayerID].CashCents)
	}
	if n := s.News[len(s.News)-1]; n.Key != "k.one" || n.Tick != 48 || n.Airline != state.PlayerID || n.Params["event"] != "one" || n.Params["choice"] != "ok" || n.Params["outcome"] != "o" {
		t.Errorf("news %+v", n)
	}
}

func TestChooseAndReveal(t *testing.T) {
	s, b := world(t, decision())
	p := s.Airlines[state.PlayerID]
	pe := &state.PendingEvent{ID: "e1", EventID: "decision", Airline: state.PlayerID, Params: map[string]string{"route": "r1"}}
	s.Pending["e1"] = pe

	events.Choose(s, b, pe, "pay")
	if _, ok := s.Pending["e1"]; ok || p.CashCents != 1_000_000-100 || p.Reputation != 53 || p.Today[state.CatEvents] != -100 {
		t.Errorf("pay: pending %v cash %d rep %v today %v", ok, p.CashCents, p.Reputation, p.Today)
	}
	if n := s.News[0]; n.Key != "k.done" || n.Params["route"] != "r1" {
		t.Errorf("news %+v", n)
	}

	// wait: kept until the reveal; the roll then picks by chance.
	got := map[string]int{}
	for i := range 40 {
		s.Tick = int64(1000 + i)
		pe := &state.PendingEvent{ID: state.ID("w" + string(rune('a'+i))), EventID: "decision", Airline: state.PlayerID, Params: map[string]string{"route": "r1"}}
		events.Choose(s, b, pe, "wait")
		if s.Pending[pe.ID] != pe || pe.Chosen != "wait" || pe.RevealTick != s.Tick+48 {
			t.Fatalf("wait: %+v", pe)
		}
		events.Reveal(s, b, pe)
		if _, ok := s.Pending[pe.ID]; ok {
			t.Fatal("still pending after reveal")
		}
		got[s.News[len(s.News)-1].Key]++
	}
	if got["k.good"] == 0 || got["k.bad"] <= got["k.good"] {
		t.Errorf("outcomes %v (30/70)", got)
	}
	if len(s.News) != 3 {
		t.Errorf("news kept %d, want 3", len(s.News))
	}
	found := false
	for _, k := range state.SortedKeys(s.Modifiers) {
		m := s.Modifiers[k]
		found = found || (m.Scope == "route" && m.Target == "r1" && m.Stat == "routeSuspended")
	}
	if !found {
		t.Error("bad outcome added no route modifier")
	}
}

func TestRevealWithoutOutcomes(t *testing.T) {
	ev := decision()
	ev.Choices = append(ev.Choices, content.Choice{ID: "decline"})
	s, b := world(t, ev)
	pe := &state.PendingEvent{ID: "e1", EventID: "decision", Airline: state.PlayerID, Chosen: "decline"}
	s.Pending["e1"] = pe
	events.Reveal(s, b, pe)
	if len(s.Pending) != 0 || len(s.News) != 0 {
		t.Errorf("pending %d news %d", len(s.Pending), len(s.News))
	}
}

func TestAddNewsKeepsNewest(t *testing.T) {
	s, b := world(t)
	for i := range 5 {
		events.AddNews(s, b, state.News{Tick: int64(i), Key: "k"})
	}
	if len(s.News) != 3 || s.News[0].Tick != 2 || s.News[2].Tick != 4 {
		t.Errorf("news %+v", s.News)
	}
}
