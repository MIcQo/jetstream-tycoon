package econ_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
)

func TestCountryPrice(t *testing.T) {
	c := content.Country{Stats: content.CountryStats{PriceBase: 1234.4}}
	if got := econ.CountryPrice(c, content.CountryBalance{PriceK: 10}); got != 12344 {
		t.Errorf("price = %d", got)
	}
}

func TestLandingRightsPrices(t *testing.T) {
	c := &content.Content{AirportLevels: make([]content.AirportLevel, 5)}
	for i := range c.AirportLevels {
		c.AirportLevels[i].ActivateCostCents = 100
	}
	c.Balance.Countries.PriceK = 1
	c.Balance.Leases = content.LeaseBalance{UpfrontShareMin: 0.05, UpfrontShareMax: 0.15, YearlyLeaseShare: 0.3}
	country := content.Country{Stats: content.CountryStats{PriceBase: 1_000_000}}
	for level, want := range map[int]int64{1: 50_000, 3: 100_000, 5: 150_000} {
		if got := econ.LandingRightsUpfront(c, country, level); got != want {
			t.Errorf("level %d upfront = %d, want %d", level, got, want)
		}
	}
	if got := econ.LandingRightsYearly(c, 100_000); got != 30_000 {
		t.Errorf("yearly = %d", got)
	}
	// Never below the activation cost.
	if got := econ.LandingRightsUpfront(c, content.Country{}, 2); got != 100 {
		t.Errorf("free country upfront = %d", got)
	}
	one := &content.Content{AirportLevels: c.AirportLevels[:1], Balance: c.Balance}
	if got := econ.LandingRightsUpfront(one, country, 1); got != 50_000 {
		t.Errorf("single level = %d", got)
	}
}
