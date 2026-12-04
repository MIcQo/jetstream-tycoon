package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestHubs(t *testing.T) {
	s, b := world(t)
	p := s.Player()
	p.Hubs = []string{"LHR"}
	s.Countries["GB"] = &state.Country{ISO2: "GB", OwnerID: state.PlayerID}
	h := b.Content.Balance.Hubs

	if err := run(s, b, state.PlayerID, command.DesignateHub{Airport: "CDG"}); !errors.Is(err, command.ErrNotCountryOwner) {
		t.Errorf("foreign airport: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.DesignateHub{Airport: "MAN"}); !errors.Is(err, command.ErrAirportInactive) {
		t.Errorf("inactive: %v", err)
	}
	s.Airports["MAN"] = &state.Airport{IATA: "MAN", Level: h.MinLevel - 1, Active: true}
	if err := run(s, b, state.PlayerID, command.DesignateHub{Airport: "MAN"}); !errors.Is(err, command.ErrHubLevel) {
		t.Errorf("low level: %v", err)
	}
	s.Airports["MAN"].Level = h.MinLevel
	s.Airports["LHR"] = &state.Airport{IATA: "LHR", Level: 5, Active: true}
	if err := run(s, b, state.PlayerID, command.DesignateHub{Airport: "LHR"}); !errors.Is(err, command.ErrAlreadyHub) {
		t.Errorf("already: %v", err)
	}
	before := p.CashCents
	if err := run(s, b, state.PlayerID, command.DesignateHub{Airport: "MAN"}); err != nil {
		t.Fatal(err)
	}
	if p.CashCents != before-h.DesignateCents || len(p.Hubs) != 2 || p.Hubs[0] != "LHR" || p.Hubs[1] != "MAN" {
		t.Errorf("after designate: cash %d hubs %v", before-p.CashCents, p.Hubs)
	}
	s.Airports["EDI"] = &state.Airport{IATA: "EDI", Level: 5, Active: true}
	if err := run(s, b, state.PlayerID, command.DesignateHub{Airport: "EDI"}); !errors.Is(err, command.ErrHubLimit) {
		t.Errorf("limit: %v", err)
	}

	if err := run(s, b, state.PlayerID, command.RemoveHub{Airport: "EDI"}); !errors.Is(err, command.ErrNotHub) {
		t.Errorf("remove non-hub: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.RemoveHub{Airport: "LHR"}); err != nil || len(p.Hubs) != 1 || p.Hubs[0] != "MAN" {
		t.Errorf("remove: %v %v", err, p.Hubs)
	}
	if err := run(s, b, state.PlayerID, command.RemoveHub{Airport: "MAN"}); !errors.Is(err, command.ErrLastHub) {
		t.Errorf("last hub: %v", err)
	}
	if (command.DesignateHub{}).Type() != "designateHub" || (command.RemoveHub{}).Type() != "removeHub" {
		t.Error("type names")
	}
}
