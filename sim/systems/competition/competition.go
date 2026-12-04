// Package competition runs the background carriers (TECH_DESIGN §7.1, §7.3):
// virtual competitors standing in for the airlines the game doesn't model.
// Each market gets 0–3 of them when it is first flown; every day their fares
// drift toward the reference fare, they undercut an airline that dominates the
// market, and they shrink as real airlines fill its demand.
package competition

import (
	"strconv"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/rng"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System seeds and updates background carriers.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "competition" }

// OnTick seeds the carriers of markets opened since the last tick.
func (System) OnTick(c *engine.TickCtx) { each(c, false) }

// OnDay seeds new markets and moves every carrier's fares and size.
func (System) OnDay(c *engine.TickCtx) { each(c, true) }

func each(c *engine.TickCtx, daily bool) {
	s := c.State
	for _, key := range state.SortedKeys(s.Markets) {
		m := s.Markets[key]
		if m.Seeded && !daily {
			continue
		}
		r := firstRoute(s, key)
		if r == nil {
			continue
		}
		a, okA := econ.EndOf(&c.Data.World, r.From)
		b, okB := econ.EndOf(&c.Data.World, r.To)
		if !okA || !okB {
			continue
		}
		mk := market{c: c, m: m, r: r, a: a, b: b, rnd: c.RNG(key)}
		if !m.Seeded {
			mk.seed()
		} else {
			mk.daily()
		}
	}
}

// firstRoute is the lowest-ID route on a market (any airline), or nil.
func firstRoute(s *state.State, key string) *state.Route {
	for _, id := range state.SortedKeys(s.Routes) {
		if r := s.Routes[id]; state.MarketKey(r.From, r.To) == key {
			return r
		}
	}
	return nil
}

type market struct {
	c    *engine.TickCtx
	m    *state.Market
	r    *state.Route
	a, b econ.End
	rnd  *rng.Stream
}

func (k market) bal() content.CompetitionBalance { return k.c.Data.Content.Balance.Competition }

func (k market) refs() (eco, biz int64) {
	w := econ.WealthAvg(k.a, k.b)
	return econ.RefPriceClass(&k.c.Data.Content, k.r.Km, w, econ.Eco), econ.RefPriceClass(&k.c.Data.Content, k.r.Km, w, econ.Biz)
}

func (k market) demand() float64 { return econ.Demand(k.c.State, &k.c.Data.Content, k.a, k.b, k.r.Km) }

// spread returns 1 ± f, from one uniform draw.
func (k market) spread(f float64) float64 {
	u := k.rnd.Float64()
	return 1 + float64(f*(float64(2*u)-1))
}

// seed creates the market's carriers: more demand, more carriers.
func (k market) seed() {
	bal := k.bal()
	d := k.demand()
	var n int
	switch {
	case d < bal.SmallMarketPax:
		n = k.rnd.Intn(2)
	case d < bal.BigMarketPax:
		n = 1 + k.rnd.Intn(2)
	default:
		n = 2 + k.rnd.Intn(2)
	}
	refEco, refBiz := k.refs()
	k.m.Background = make([]state.BackgroundCarrier, 0, n)
	for i := range n {
		quality := bal.QualityMin + float64((bal.QualityMax-bal.QualityMin)*k.rnd.Float64())
		k.m.Background = append(k.m.Background, state.BackgroundCarrier{
			ID:            "bg" + strconv.Itoa(i+1),
			PriceEcoCents: detmath.RoundCents(float64(float64(refEco) * k.spread(bal.PriceSpread))),
			PriceBizCents: detmath.RoundCents(float64(float64(refBiz) * k.spread(bal.PriceSpread))),
			Quality:       quality,
			Weight:        1,
			SeatsPerDay:   int(d/float64(n+1) + 0.5),
		})
	}
	k.m.Seeded = true
}

// daily moves fares toward the (noisy) reference, shrinks the carriers as real
// airlines fill the market, and undercuts a dominant airline.
func (k market) daily() {
	bal := k.bal()
	d := k.demand()
	refEco, refBiz := k.refs()
	weight := bal.MinWeight
	if d > 0 {
		weight = detmath.Clamp(1-float64(k.m.RealSeats)/d, bal.MinWeight, 1)
	}
	n := len(k.m.Background)
	for i := range k.m.Background {
		bg := &k.m.Background[i]
		bg.PriceEcoCents = drift(bg.PriceEcoCents, refEco, bal.PriceAdjust, k.spread(bal.PriceNoise))
		bg.PriceBizCents = drift(bg.PriceBizCents, refBiz, bal.PriceAdjust, k.spread(bal.PriceNoise))
		bg.Weight = weight
		bg.SeatsPerDay = int(float64(float64(d/float64(n+1))*weight) + 0.5)
	}

	leader, share := state.AirlineID(""), 0.0
	for _, id := range state.SortedKeys(k.m.LastShares) {
		if v := k.m.LastShares[id]; v > share {
			leader, share = id, v
		}
	}
	if share <= bal.UndercutShare {
		k.m.LeaderDays = 0
		return
	}
	k.m.LeaderDays++
	if n == 0 || k.m.LeaderDays < bal.UndercutDays || k.rnd.Float64() >= bal.UndercutChance {
		return
	}
	lr := leaderRoute(k.c.State, k.m.Key, leader)
	if lr == nil {
		return
	}
	for i := range k.m.Background {
		bg := &k.m.Background[i]
		cut := 1 - (bal.UndercutMin + float64((bal.UndercutMax-bal.UndercutMin)*k.rnd.Float64()))
		bg.PriceEcoCents = min(bg.PriceEcoCents, clampPrice(detmath.RoundCents(float64(float64(lr.PriceEcoCents)*cut)), refEco))
		bg.PriceBizCents = min(bg.PriceBizCents, clampPrice(detmath.RoundCents(float64(float64(lr.PriceBizCents)*cut)), refBiz))
	}
	k.m.LeaderDays = 0
	if leader == state.PlayerID {
		k.c.Notify("notifications.competitor.undercut", map[string]string{"from": lr.From, "to": lr.To})
	}
}

// drift moves a fare a share of the way to ref · noise (TECH_DESIGN §7.1).
func drift(p, ref int64, adjust, noise float64) int64 {
	target := float64(float64(ref) * noise)
	return clampPrice(p+detmath.RoundCents(float64(adjust*(target-float64(p)))), ref)
}

// clampPrice keeps a fare within [ref/10, ref·10], like the players' fares.
func clampPrice(p, ref int64) int64 { return min(max(p, max(1, ref/10)), ref*10) }

func leaderRoute(s *state.State, key string, airline state.AirlineID) *state.Route {
	for _, id := range state.SortedKeys(s.Routes) {
		if r := s.Routes[id]; r.AirlineID == airline && state.MarketKey(r.From, r.To) == key {
			return r
		}
	}
	return nil
}
