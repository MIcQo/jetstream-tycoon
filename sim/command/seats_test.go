package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestConfigureSeats(t *testing.T) {
	s, b := world(t)
	s.Tick = 10
	m, _ := b.Content.Plane("swift_90")
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: state.PlayerID, ModelID: "swift_90", Level: 1, SeatsEco: m.SeatUnits, State: state.PlaneIdle, RouteID: "rt1"}
	s.Routes["rt1"] = &state.Route{ID: "rt1", AirlineID: state.PlayerID, Today: state.RouteDay{Day: 1}}
	cash := s.Player().CashCents
	if err := run(s, b, state.PlayerID, command.ConfigureSeats{Plane: "pl1", Biz: 12}); err != nil {
		t.Fatal(err)
	}
	p := s.Planes["pl1"]
	cost := m.PriceCents / 100 // reconfigureCostShare 1%
	if p.SeatsBiz != 12 || p.SeatsEco != m.SeatUnits-24 || p.State != state.PlaneReconfig || p.BusyUntil != 10+48 ||
		s.Player().CashCents != cash-cost || s.Player().Today[state.CatPlanes] != -cost || s.Routes["rt1"].Today.Day != 0 {
		t.Fatalf("after reconfiguring: %+v cash %d", p, s.Player().CashCents)
	}
	if err := run(s, b, state.PlayerID, command.ConfigureSeats{Plane: "pl1", Biz: 0}); !errors.Is(err, command.ErrPlaneBusy) {
		t.Errorf("while reconfiguring: %v", err)
	}
	p.State = state.PlaneIdle
	for _, tc := range []struct {
		biz  int
		want error
	}{
		{-1, command.ErrSeatConfig},
		{m.SeatUnits/2 + 1, command.ErrSeatConfig},
		{12, command.ErrSameSeatConfig},
	} {
		if err := run(s, b, state.PlayerID, command.ConfigureSeats{Plane: "pl1", Biz: tc.biz}); !errors.Is(err, tc.want) {
			t.Errorf("biz %d: %v, want %v", tc.biz, err, tc.want)
		}
	}
	// All business is allowed: every unit used by 2-unit seats.
	if err := run(s, b, state.PlayerID, command.ConfigureSeats{Plane: "pl1", Biz: m.SeatUnits / 2}); err != nil || p.SeatsEco != m.SeatUnits%2 {
		t.Errorf("all business: %v %+v", err, p)
	}
	p.State = state.PlaneIdle
	s.Player().CashCents = cost - 1
	if err := run(s, b, state.PlayerID, command.ConfigureSeats{Plane: "pl1", Biz: 1}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("short of cash: %v", err)
	}
	p.ModelID = "gone"
	if err := run(s, b, state.PlayerID, command.ConfigureSeats{Plane: "pl1", Biz: 1}); !errors.Is(err, command.ErrUnknownModel) {
		t.Errorf("unknown model: %v", err)
	}
	if (command.ConfigureSeats{}).Type() != "configureSeats" {
		t.Error("type")
	}
}

func TestOverhaulPlane(t *testing.T) {
	s, b := world(t)
	m, _ := b.Content.Plane("skylark_50")
	s.Planes["pl1"] = &state.Plane{ID: "pl1", AirlineID: state.PlayerID, ModelID: m.ID, Level: 1, Condition: 1, SeatsEco: m.SeatUnits, State: state.PlaneIdle}
	if err := run(s, b, state.PlayerID, command.OverhaulPlane{Plane: "pl1"}); !errors.Is(err, command.ErrOverhaulNotNeeded) {
		t.Errorf("new plane: %v", err)
	}
	s.Planes["pl1"].Condition = 0.7
	if err := run(s, b, "A1", command.OverhaulPlane{Plane: "pl1"}); !errors.Is(err, command.ErrUnknownPlane) {
		t.Errorf("someone else's plane: %v", err)
	}
	s.Tick = 100
	before := s.Player().CashCents
	if err := run(s, b, state.PlayerID, command.OverhaulPlane{Plane: "pl1"}); err != nil {
		t.Fatal(err)
	}
	a := b.Content.Balance.Aging
	p := s.Planes["pl1"]
	cost := int64(float64(m.PriceCents)*a.OverhaulCostShare + 0.5)
	if before-s.Player().CashCents != cost || p.State != state.PlaneOverhaul || p.BusyUntil != 100+int64(a.OverhaulDays*24) || p.Condition != 0.7 {
		t.Errorf("after overhaul: cost %d (want %d), %+v", before-s.Player().CashCents, cost, p)
	}
	if err := run(s, b, state.PlayerID, command.OverhaulPlane{Plane: "pl1"}); !errors.Is(err, command.ErrPlaneBusy) {
		t.Errorf("busy: %v", err)
	}
	if (command.OverhaulPlane{}).Type() != "overhaulPlane" {
		t.Error("type name")
	}
}
