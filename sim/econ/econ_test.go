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
