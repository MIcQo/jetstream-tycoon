package usedmarket_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/usedmarket"
)

func TestWeeklyOffers(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	um := b.Content.Balance.UsedMarket
	e := engine.New(state.New(3), &b, usedmarket.System{})
	s := e.State
	e.Advance(24) // the first day boundary opens the market
	first := s.UsedMarket.Offers
	if len(first) != um.Offers || s.UsedMarket.RefreshTick != int64(24+um.RefreshDays*24) {
		t.Fatalf("market = %+v", s.UsedMarket)
	}
	for _, o := range first {
		m, ok := b.Content.Plane(o.ModelID)
		if !ok || o.Level != 1 || o.Condition < um.ConditionMin || o.Condition > um.ConditionMax ||
			float64(o.AgeDays) < um.AgeMin*float64(m.MaxAgeDays)-1 || float64(o.AgeDays) > um.AgeMax*float64(m.MaxAgeDays) ||
			o.PriceCents <= 0 || o.PriceCents >= m.PriceCents || o.DepFactor >= 1 {
			t.Errorf("offer %+v", o)
		}
	}
	e.Advance(24 * (um.RefreshDays - 1))
	if s.UsedMarket.Offers[0].ID != first[0].ID {
		t.Error("refreshed early")
	}
	e.Advance(24)
	if s.UsedMarket.Offers[0].ID == first[0].ID {
		t.Error("not refreshed after a week")
	}
	if (usedmarket.System{}).Name() != "usedmarket" {
		t.Error("name")
	}
}
