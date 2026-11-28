package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestActivateAndUpgradeAirport(t *testing.T) {
	s, b := world(t)
	s.Countries["FR"] = &state.Country{ISO2: "FR", OwnerID: state.PlayerID}
	levels := b.Content.AirportLevels
	cash := s.Player().CashCents

	// BOD is a base-level-3 airport.
	if err := run(s, b, state.PlayerID, command.UpgradeAirport{Airport: "BOD"}); !errors.Is(err, command.ErrAirportInactive) {
		t.Errorf("upgrade before activation: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.ActivateAirport{Airport: "BOD"}); err != nil {
		t.Fatal(err)
	}
	cash -= levels[2].ActivateCostCents
	if ap := s.Airports["BOD"]; ap == nil || !ap.Active || ap.Level != 3 || s.Player().CashCents != cash {
		t.Fatalf("after activation: %+v cash %d", ap, s.Player().CashCents)
	}
	if err := run(s, b, state.PlayerID, command.ActivateAirport{Airport: "BOD"}); !errors.Is(err, command.ErrAirportActive) {
		t.Errorf("second activation: %v", err)
	}
	for lvl := 4; lvl <= 5; lvl++ {
		if err := run(s, b, state.PlayerID, command.UpgradeAirport{Airport: "BOD"}); err != nil {
			t.Fatalf("upgrade to %d: %v", lvl, err)
		}
		cash -= levels[lvl-1].UpgradeCostCents
	}
	ap := s.Airports["BOD"]
	if ap.Level != 5 || ap.InvestedCents != levels[3].UpgradeCostCents+levels[4].UpgradeCostCents || s.Player().CashCents != cash {
		t.Errorf("after upgrades: %+v cash %d want %d", ap, s.Player().CashCents, cash)
	}
	if s.Player().Today[state.CatAirports] != cash-1_000_000_000_00 {
		t.Errorf("ledger = %v", s.Player().Today)
	}
	if err := run(s, b, state.PlayerID, command.UpgradeAirport{Airport: "BOD"}); !errors.Is(err, command.ErrMaxAirportLevel) {
		t.Errorf("upgrade past 5: %v", err)
	}
	bod, _ := b.World.Airport("BOD")
	if econ.AirportLevel(s, bod) != 5 {
		t.Error("econ.AirportLevel ignores the state level")
	}
}

func TestAirportCommandRejects(t *testing.T) {
	s, b := world(t)
	s.Countries["FR"] = &state.Country{ISO2: "FR", OwnerID: "A1"}
	cases := []struct {
		name string
		cmd  command.Command
		want error
	}{
		{"unknown airport", command.ActivateAirport{Airport: "ZZZ"}, command.ErrUnknownAirport},
		{"unowned country", command.ActivateAirport{Airport: "JFK"}, command.ErrNotCountryOwner},
		{"someone else's country", command.ActivateAirport{Airport: "CDG"}, command.ErrNotCountryOwner},
		{"upgrade elsewhere", command.UpgradeAirport{Airport: "CDG"}, command.ErrNotCountryOwner},
		{"upgrade unknown", command.UpgradeAirport{Airport: "ZZZ"}, command.ErrUnknownAirport},
	}
	for _, tc := range cases {
		if err := run(s, b, state.PlayerID, tc.cmd); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	// Not enough cash for activation or upgrade.
	s.Airlines["A1"].CashCents = 0
	if err := run(s, b, "A1", command.ActivateAirport{Airport: "CDG"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("activation without cash: %v", err)
	}
	s.Airports["CDG"] = &state.Airport{IATA: "CDG", Level: 3, Active: true}
	if err := run(s, b, "A1", command.UpgradeAirport{Airport: "CDG"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("upgrade without cash: %v", err)
	}
	s.Airlines["A1"].Status = state.StatusBankrupt
	if err := run(s, b, "A1", command.UpgradeAirport{Airport: "CDG"}); !errors.Is(err, command.ErrAirlineInactive) {
		t.Errorf("bankrupt upgrade: %v", err)
	}
	for _, c := range []command.Command{command.ActivateAirport{}, command.UpgradeAirport{}} {
		if c.Type() == "" {
			t.Error("empty type")
		}
	}
}

// An airport entry left at level 0 (e.g. created by another feature) takes its base level.
func TestAirportStateDefaultsToBaseLevel(t *testing.T) {
	s, b := world(t)
	s.Countries["AI"] = &state.Country{ISO2: "AI", OwnerID: state.PlayerID}
	s.Airports["AXA"] = &state.Airport{IATA: "AXA"}
	if err := run(s, b, state.PlayerID, command.ActivateAirport{Airport: "AXA"}); err != nil || s.Airports["AXA"].Level != 2 {
		t.Errorf("activation: %v %+v", err, s.Airports["AXA"])
	}
}
