package econ

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// BackgroundAttractiveness of a background carrier in a class: its price
// factor against the class reference fare × quality × weight (it shrinks as
// real airlines fill the market).
func BackgroundAttractiveness(c *content.Content, ref int64, bg state.BackgroundCarrier, class Class) float64 {
	price := bg.PriceEcoCents
	if class == Biz {
		price = bg.PriceBizCents
	}
	pf := PriceFactor(c.Balance.Pricing, ref, price, Elasticity(c.Balance.Pricing, class))
	return float64(float64(pf*bg.Quality) * bg.Weight)
}

// MarketShares returns the share of each route in a class on a market, against
// the other routes and the market's background carriers (TECH_DESIGN §7.3):
// A_i / (Σ A_routes + Σ A_background), or min(1, A) when a route is alone.
func MarketShares(s *state.State, c *content.Content, w *content.World, rs []*state.Route, bg []state.BackgroundCarrier, a, b End, class Class) []float64 {
	return MarketSharesAll(s, c, w, rs, bg, a, b, class)[:len(rs)]
}

// MarketSharesAll is MarketShares followed by the background carriers' shares.
func MarketSharesAll(s *state.State, c *content.Content, w *content.World, rs []*state.Route, bg []state.BackgroundCarrier, a, b End, class Class) []float64 {
	attr := make([]float64, 0, len(rs)+len(bg))
	for _, r := range rs {
		attr = append(attr, AttractivenessClass(s, c, w, r, class))
	}
	if len(rs) > 0 {
		ref := RefPriceClass(c, rs[0].Km, WealthAvg(a, b), class)
		for _, carrier := range bg {
			attr = append(attr, BackgroundAttractiveness(c, ref, carrier, class))
		}
	}
	return Shares(attr)
}
