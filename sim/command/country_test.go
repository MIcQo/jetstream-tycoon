package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestBuyCountry(t *testing.T) {
	s, b := world(t)
	s.Tick = 30
	fr, _ := b.World.Country("FR")
	price := econ.CountryPrice(fr, b.Content.Balance.Countries)
	if price <= 0 {
		t.Fatal("FR has no price")
	}
	before := s.Player().CashCents

	if err := run(s, b, state.PlayerID, command.BuyCountry{Country: "FR"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Countries["FR"]; got == nil || got.OwnerID != state.PlayerID || got.PurchasedTick != 30 {
		t.Fatalf("country = %+v", got)
	}
	if p := s.Player(); p.CashCents != before-price || p.Today[state.CatCountries] != -price {
		t.Errorf("cash %d (want %d), ledger %v", p.CashCents, before-price, p.Today)
	}
	// Exclusive: nobody can buy an owned country, not even its owner again.
	for _, who := range []state.AirlineID{state.PlayerID, "A1"} {
		if err := run(s, b, who, command.BuyCountry{Country: "FR"}); !errors.Is(err, command.ErrCountryOwned) {
			t.Errorf("%s re-buy: %v", who, err)
		}
	}
	// A country entry without an owner (e.g. after a bankruptcy) can be bought.
	s.Countries["LU"] = &state.Country{ISO2: "LU"}
	if err := run(s, b, "A1", command.BuyCountry{Country: "LU"}); err != nil || s.Countries["LU"].OwnerID != "A1" {
		t.Errorf("unowned entry: %v %+v", err, s.Countries["LU"])
	}
}

func TestBuyCountryRejects(t *testing.T) {
	s, b := world(t)
	if err := run(s, b, state.PlayerID, command.BuyCountry{Country: "XX"}); !errors.Is(err, command.ErrUnknownCountry) {
		t.Errorf("unknown country: %v", err)
	}
	us, _ := b.World.Country("US")
	price := econ.CountryPrice(us, b.Content.Balance.Countries)
	s.Player().CashCents = price - 1
	if err := run(s, b, state.PlayerID, command.BuyCountry{Country: "US"}); !errors.Is(err, command.ErrInsufficientCash) {
		t.Errorf("short of cash: %v", err)
	}
	s.Player().CashCents = price
	if err := run(s, b, state.PlayerID, command.BuyCountry{Country: "US"}); err != nil || s.Player().CashCents != 0 {
		t.Errorf("exact cash: %v, left %d", err, s.Player().CashCents)
	}
	if (command.BuyCountry{}).Type() != "buyCountry" {
		t.Error("type name")
	}
}
