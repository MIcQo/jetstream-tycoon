package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestLeaseLandingRights(t *testing.T) {
	s, b := world(t)
	s.Tick = 100
	cdg, _ := b.World.Airport("CDG")
	fr, _ := b.World.Country("FR")
	upfront := econ.LandingRightsUpfront(&b.Content, fr, 3)
	yearly := econ.LandingRightsYearly(&b.Content, upfront)
	cash := s.Player().CashCents

	if econ.HasAccess(s, state.PlayerID, cdg) {
		t.Fatal("access before leasing")
	}
	if err := run(s, b, state.PlayerID, command.LeaseLandingRights{Airport: "CDG"}); err != nil {
		t.Fatal(err)
	}
	lr := s.LandingRights[state.LandingRightKey(state.PlayerID, "CDG")]
	if lr == nil || lr.YearlyLeaseCents != yearly || lr.ExpiresTick != 100+state.TicksPerYear || lr.DeparturesCap != b.Content.AirportLevels[2].LeasedDeparturesCap {
		t.Fatalf("lease = %+v", lr)
	}
	if got := s.Player().CashCents; got != cash-upfront-yearly || s.Player().Today[state.CatInvest] != -upfront || s.Player().Today[state.CatLeases] != -yearly {
		t.Errorf("cash %d, want %d", got, cash-upfront-yearly)
	}
	if !econ.HasAccess(s, state.PlayerID, cdg) || econ.HasAccess(s, "A1", cdg) {
		t.Error("access after leasing")
	}
	s.Tick = lr.ExpiresTick
	if econ.HasAccess(s, state.PlayerID, cdg) {
		t.Error("access after expiry")
	}

	if err := run(s, b, state.PlayerID, command.LeaseLandingRights{Airport: "CDG"}); !errors.Is(err, command.ErrAlreadyLeased) {
		t.Errorf("second lease: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.EndLandingRights{Airport: "CDG"}); err != nil || len(s.LandingRights) != 0 {
		t.Errorf("end: %v %v", err, s.LandingRights)
	}
	if err := run(s, b, state.PlayerID, command.EndLandingRights{Airport: "CDG"}); !errors.Is(err, command.ErrNoLandingRights) {
		t.Errorf("end twice: %v", err)
	}
}

func TestLeaseRejects(t *testing.T) {
	s, b := world(t)
	s.Countries["FR"] = &state.Country{ISO2: "FR", OwnerID: state.PlayerID}
	if err := run(s, b, state.PlayerID, command.LeaseLandingRights{Airport: "CDG"}); !errors.Is(err, command.ErrOwnCountry) {
		t.Errorf("own country: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.LeaseLandingRights{Airport: "ZZZ"}); !errors.Is(err, command.ErrUnknownAirport) {
		t.Errorf("unknown: %v", err)
	}
	// Leasing in another airline's country is allowed; leasing in an owned one too.
	if err := run(s, b, "A1", command.LeaseLandingRights{Airport: "CDG"}); err != nil {
		t.Errorf("lease in the player's country: %v", err)
	}
	s.Airlines["A1"].CashCents = 0
	if err := run(s, b, "A1", command.LeaseLandingRights{Airport: "JFK"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("no cash: %v", err)
	}
	s.Airlines["A1"].Status = state.StatusBankrupt
	for _, c := range []command.Command{command.LeaseLandingRights{Airport: "JFK"}, command.EndLandingRights{Airport: "CDG"}} {
		if err := run(s, b, "A1", c); !errors.Is(err, command.ErrAirlineInactive) {
			t.Errorf("%s while bankrupt: %v", c.Type(), err)
		}
	}
}
