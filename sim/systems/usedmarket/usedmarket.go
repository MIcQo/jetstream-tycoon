// Package usedmarket runs the second-hand plane market (VISION: plane aging):
// every refreshDays the list is replaced by new offers of older, worn planes
// at their resale value × markup. Planes airlines sell are added in between.
package usedmarket

import (
	"strconv"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System refreshes the used-plane market.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "usedmarket" }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay replaces the offers when the refresh is due.
func (System) OnDay(c *engine.TickCtx) {
	s, cont := c.State, &c.Data.Content
	b := cont.Balance.UsedMarket
	if s.Tick < s.UsedMarket.RefreshTick || len(cont.Planes) == 0 {
		return
	}
	r := c.RNG()
	offers := make([]state.PlaneOffer, 0, b.Offers)
	for i := range b.Offers {
		// Always four draws per offer, in this order.
		um, ua, uc := r.Float64(), r.Float64(), r.Float64()
		_ = r.Float64() // reserved (e.g. level), keeps the stream stable
		m := cont.Planes[min(int(float64(um*float64(len(cont.Planes)))), len(cont.Planes)-1)]
		o := Offer(cont, m, state.ID("u"+strconv.FormatInt(s.Day(), 10)+"-"+strconv.Itoa(i+1)),
			int(float64(float64(float64(b.AgeMin+float64(ua*(b.AgeMax-b.AgeMin))))*float64(m.MaxAgeDays))),
			b.ConditionMin+float64(uc*(b.ConditionMax-b.ConditionMin)))
		offers = append(offers, o)
	}
	s.UsedMarket.Offers = offers
	s.UsedMarket.RefreshTick = s.Tick + int64(b.RefreshDays*state.TicksPerDay)
}

// Offer prices a used plane of a model: resale value at that age and
// condition (level 1) × markup.
func Offer(c *content.Content, m content.PlaneModel, id state.ID, ageDays int, condition float64) state.PlaneOffer {
	dep := detmath.PowInt(c.Balance.Aging.DailyDepreciation, ageDays)
	p := &state.Plane{ModelID: m.ID, Level: 1, AgeDays: ageDays, Condition: condition, DepFactor: dep}
	return state.PlaneOffer{
		ID: id, ModelID: m.ID, Level: 1, AgeDays: ageDays, Condition: condition, DepFactor: dep,
		PriceCents: detmath.RoundCents(float64(float64(econ.PlaneResale(m, p)) * c.Balance.UsedMarket.Markup)),
	}
}
