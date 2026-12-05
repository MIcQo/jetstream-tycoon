package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestResolveEvent(t *testing.T) {
	s, b := world(t)
	p := s.Player()
	p.Controller = state.ControllerHuman
	s.Routes["r1"] = &state.Route{ID: "r1", AirlineID: state.PlayerID, From: "LHR", To: "EDI"}
	s.Pending["e1"] = &state.PendingEvent{ID: "e1", EventID: "cabin_crew_strike", Airline: state.PlayerID,
		Params: map[string]string{"route": "r1", "from": "LHR", "to": "EDI"}, ExpiresTick: 100}
	s.Pending["e2"] = &state.PendingEvent{ID: "e2", EventID: "cabin_crew_strike", Airline: "A1", ExpiresTick: 100}
	s.Pending["e3"] = &state.PendingEvent{ID: "e3", EventID: "cabin_crew_strike", Airline: state.PlayerID, Chosen: "wait", RevealTick: 100}
	s.Pending["e4"] = &state.PendingEvent{ID: "e4", EventID: "gone", Airline: state.PlayerID, ExpiresTick: 100}

	cases := []struct {
		cmd  command.ResolveEvent
		want error
	}{
		{command.ResolveEvent{Pending: "nope", Choice: "settle"}, command.ErrNoEvent},
		{command.ResolveEvent{Pending: "e2", Choice: "settle"}, command.ErrNoEvent}, // another airline's
		{command.ResolveEvent{Pending: "e3", Choice: "settle"}, command.ErrNoEvent}, // already chosen
		{command.ResolveEvent{Pending: "e4", Choice: "settle"}, command.ErrNoEvent}, // unknown event
		{command.ResolveEvent{Pending: "e1", Choice: "nope"}, command.ErrNoChoice},
	}
	for _, c := range cases {
		if err := run(s, b, state.PlayerID, c.cmd); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v, want %v", c.cmd, err, c.want)
		}
	}
	min := b.Content.Event("cabin_crew_strike").Choices[0].MinCostCents
	p.CashCents = min - 1
	if err := run(s, b, state.PlayerID, command.ResolveEvent{Pending: "e1", Choice: "settle"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("unaffordable: %v", err)
	}
	p.CashCents = min
	if err := run(s, b, state.PlayerID, command.ResolveEvent{Pending: "e1", Choice: "settle"}); err != nil {
		t.Fatal(err)
	}
	if p.CashCents != 0 || s.Pending["e1"] != nil || len(s.News) != 1 || s.News[0].Key != "events.cabin_crew_strike.outcome.settled" {
		t.Errorf("settled: cash %d pending %v news %+v", p.CashCents, s.Pending["e1"], s.News)
	}
	p.Status = state.StatusBankrupt
	if err := run(s, b, state.PlayerID, command.ResolveEvent{Pending: "e1", Choice: "settle"}); err == nil {
		t.Error("bankrupt airline resolved an event")
	}
}

func TestAcceptMission(t *testing.T) {
	s, b := world(t)
	s.Tick = 100
	s.Missions["m1"] = &state.Mission{ID: "m1", TemplateID: "fleet_growth", Status: state.MissionOffered, ExpiresTick: 200}
	s.Missions["m2"] = &state.Mission{ID: "m2", TemplateID: "gone", Status: state.MissionOffered}
	s.Missions["m3"] = &state.Mission{ID: "m3", TemplateID: "fill_route", Status: state.MissionOffered}

	for id, want := range map[state.ID]error{"nope": command.ErrNoMission, "m2": command.ErrNoMission} {
		if err := run(s, b, state.PlayerID, command.AcceptMission{Mission: id}); !errors.Is(err, want) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if err := run(s, b, "A1", command.AcceptMission{Mission: "m1"}); !errors.Is(err, command.ErrNotPlayerAction) {
		t.Errorf("AI: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.AcceptMission{Mission: "m1"}); err != nil {
		t.Fatal(err)
	}
	m := s.Missions["m1"]
	if m.Status != state.MissionActive || m.ExpiresTick != 0 || m.DeadlineTick != 100+int64(b.Content.Mission("fleet_growth").DeadlineDays*24) {
		t.Errorf("accepted %+v", m)
	}
	if err := run(s, b, state.PlayerID, command.AcceptMission{Mission: "m1"}); !errors.Is(err, command.ErrNoMission) {
		t.Errorf("twice: %v", err)
	}
	limit := b.Content.Balance.Missions.MaxActive
	for i := 1; i < limit-1; i++ {
		id := state.ID("x" + string(rune('0'+i)))
		s.Missions[id] = &state.Mission{ID: id, TemplateID: "fleet_growth", Status: state.MissionActive}
	}
	if err := run(s, b, state.PlayerID, command.AcceptMission{Mission: "m3"}); err != nil {
		t.Errorf("one below the limit: %v", err)
	}
	s.Missions["m4"] = &state.Mission{ID: "m4", TemplateID: "fill_route", Status: state.MissionOffered}
	if err := run(s, b, state.PlayerID, command.AcceptMission{Mission: "m4"}); !errors.Is(err, command.ErrMissionLimit) {
		t.Errorf("at the limit: %v", err)
	}
	s.Player().Status = state.StatusBankrupt
	if err := run(s, b, state.PlayerID, command.AcceptMission{Mission: "m4"}); errors.Is(err, command.ErrMissionLimit) || err == nil {
		t.Errorf("bankrupt: %v", err)
	}
}
