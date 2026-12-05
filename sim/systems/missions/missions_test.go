package missions_test

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/rng"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/missions"
)

// setup: the player flies LHR–CDG with one plane and owns no country.
func setup(t *testing.T) (*engine.Engine, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(11)
	s.Airlines[state.PlayerID] = &state.Airline{ID: state.PlayerID, Controller: state.ControllerHuman,
		CashCents: 5_000_000_00, Status: state.StatusOK, Reputation: 50}
	s.Routes["r1"] = &state.Route{ID: "r1", AirlineID: state.PlayerID, From: "LHR", To: "CDG"}
	s.Planes["p1"] = &state.Plane{ID: "p1", AirlineID: state.PlayerID, ModelID: b.Content.Planes[0].ID, Level: 1}
	return engine.New(s, &b, missions.System{}), &b
}

func byTemplate(s *state.State, tpl string) *state.Mission {
	for _, id := range state.SortedKeys(s.Missions) {
		if s.Missions[id].TemplateID == tpl {
			return s.Missions[id]
		}
	}
	return nil
}

func TestBoardRefresh(t *testing.T) {
	e, b := setup(t)
	s := e.State
	bal := b.Content.Balance.Missions
	e.Advance(24)
	if len(s.Missions) != bal.Slots || s.BoardTick != int64(24+bal.RefreshDays*24) {
		t.Fatalf("board = %d missions, refresh %d", len(s.Missions), s.BoardTick)
	}
	seen := map[string]bool{}
	for _, id := range state.SortedKeys(s.Missions) {
		m := s.Missions[id]
		if m.Status != state.MissionOffered || m.ExpiresTick != s.BoardTick || seen[m.TemplateID] {
			t.Errorf("mission %+v", m)
		}
		seen[m.TemplateID] = true
	}
	first := state.SortedKeys(s.Missions)
	e.Advance(bal.RefreshDays * 24)
	if reflect.DeepEqual(first, state.SortedKeys(s.Missions)) || len(s.Missions) != bal.Slots {
		t.Errorf("not refreshed: %v → %v", first, state.SortedKeys(s.Missions))
	}
}

func TestPickers(t *testing.T) {
	e, b := setup(t)
	s := e.State
	r := rng.For(1, "test", 0)
	for _, id := range []string{"connect_city", "fill_route", "expand_country", "fleet_growth"} {
		p, ok := missions.Pick(s, b, state.PlayerID, b.Content.Mission(id), r)
		if !ok {
			t.Fatalf("%s: no params", id)
		}
		switch id {
		case "connect_city":
			if p["from"] != "LHR" && p["from"] != "CDG" || p["to"] == "LHR" || p["to"] == "CDG" || p["to"] == "" {
				t.Errorf("%s: %v", id, p)
			}
		case "fill_route":
			if p["route"] != "r1" || p["loadPct"] != "70" {
				t.Errorf("%s: %v", id, p)
			}
		case "expand_country":
			if p["country"] == "" {
				t.Errorf("%s: %v", id, p)
			}
		case "fleet_growth":
			if p["planes"] != "3" {
				t.Errorf("%s: %v", id, p)
			}
		}
	}
	// revenue_growth requires revenue: never offered without it.
	if p, ok := missions.Pick(s, b, state.PlayerID, b.Content.Mission("revenue_growth"), r); !ok || p["target"] != "0" {
		t.Errorf("revenue_growth params %v", p)
	}
}

func TestAcceptCompleteFail(t *testing.T) {
	e, b := setup(t)
	s := e.State
	p := s.Airlines[state.PlayerID]
	s.Missions["m1"] = &state.Mission{ID: "m1", TemplateID: "fleet_growth", Params: map[string]string{"planes": "2"}, Status: state.MissionOffered}
	s.Missions["m2"] = &state.Mission{ID: "m2", TemplateID: "connect_city", Params: map[string]string{"from": "LHR", "to": "AMS"}, Status: state.MissionOffered}
	s.BoardTick = 1 << 40 // no refresh during the test

	x := e.CommandCtx(state.PlayerID)
	if err := (command.AcceptMission{Mission: "nope"}).Validate(x); !errors.Is(err, command.ErrNoMission) {
		t.Errorf("unknown: %v", err)
	}
	if err := (command.AcceptMission{Mission: "m1"}).Validate(e.CommandCtx("A1")); err == nil {
		t.Error("AI accepted a player mission")
	}
	e.Enqueue(command.AcceptMission{Mission: "m1"})
	e.Enqueue(command.AcceptMission{Mission: "m2"})
	if out := e.Advance(1); len(out.Rejected) > 0 {
		t.Fatal(out.Rejected)
	}
	m2 := s.Missions["m2"]
	if m2.Status != state.MissionActive || m2.DeadlineTick != 30*24 {
		t.Fatalf("accepted = %+v", m2)
	}
	if err := (command.AcceptMission{Mission: "m2"}).Validate(e.CommandCtx(state.PlayerID)); !errors.Is(err, command.ErrNoMission) {
		t.Errorf("accept twice: %v", err)
	}

	cash, rep := p.CashCents, p.Reputation
	s.Planes["p2"] = &state.Plane{ID: "p2", AirlineID: state.PlayerID, ModelID: b.Content.Planes[0].ID, Level: 1}
	e.Advance(23) // end of day 0: fleet_growth met
	if _, ok := s.Missions["m1"]; ok || p.CashCents != cash+30_000_000 || p.Reputation != rep+1 {
		t.Errorf("complete: mission %v cash +%d rep %v", s.Missions["m1"], p.CashCents-cash, p.Reputation)
	}
	n := s.News[len(s.News)-1]
	if n.Key != missions.KeyCompleted || n.Params["mission"] != "fleet_growth" || n.Params["planes"] != "2" {
		t.Errorf("news %+v", n)
	}

	e.Advance(30 * 24) // connect_city never met: failed at its deadline
	if _, ok := s.Missions["m2"]; ok || p.Reputation != rep+1-2 || s.News[len(s.News)-1].Key != missions.KeyFailed {
		t.Errorf("fail: %v rep %v news %+v", s.Missions["m2"], p.Reputation, s.News)
	}
	if (missions.System{}).Name() != "missions" || (command.AcceptMission{}).Type() != "acceptMission" {
		t.Error("names")
	}
}

func TestMissionLimit(t *testing.T) {
	e, b := setup(t)
	s := e.State
	for i := range b.Content.Balance.Missions.MaxActive {
		id := state.ID("a" + strconv.Itoa(i))
		s.Missions[id] = &state.Mission{ID: id, TemplateID: "fleet_growth", Status: state.MissionActive, DeadlineTick: 1 << 40, Params: map[string]string{"planes": "99"}}
	}
	s.Missions["o"] = &state.Mission{ID: "o", TemplateID: "fill_route", Status: state.MissionOffered}
	if err := (command.AcceptMission{Mission: "o"}).Validate(e.CommandCtx(state.PlayerID)); !errors.Is(err, command.ErrMissionLimit) {
		t.Errorf("limit: %v", err)
	}
}

func TestDeterministicBoard(t *testing.T) {
	run := func() map[state.ID]*state.Mission {
		e, _ := setup(t)
		e.Advance(30 * 24)
		return e.State.Missions
	}
	if a, b := run(), run(); !reflect.DeepEqual(a, b) {
		t.Error("boards differ")
	}
}
