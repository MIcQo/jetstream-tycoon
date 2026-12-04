package demand

import (
	"slices"
	"strings"

	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// legInfo is what connections need from a route's direct allocation today.
type legInfo struct {
	share [2]float64 // the airline's market share on the leg: eco, biz
	left  [4]int     // seats left after direct passengers: eco out, eco back, biz out, biz back
}

// hop is one leg of an itinerary in a direction.
type hop struct {
	r   *state.Route
	out bool // r.From → r.To
}

// slot indexes legInfo.left for a class and direction.
func (h hop) slot(class econ.Class) int {
	i := 0
	if !h.out {
		i = 1
	}
	if class == econ.Biz {
		i += 2
	}
	return i
}

// itinerary is one class of connecting demand O → H → D in one direction.
type itinerary struct {
	hub, from, to string
	class         econ.Class
	legs          [2]hop
	fare          int64 // the passenger's fare: (fare1 + fare2) · connectingDiscount
	split         float64
	want          int
}

// connect books connecting passengers through each airline's hubs after the
// direct pools are set (TECH_DESIGN §7.4 step 2). For each hub H and each pair
// of the airline's routes O–H and H–D with no direct O–D route of its own:
//
//	conn_class = D_OD,class · connectFactor · min(share_leg1, share_leg2), half per direction
//
// Itineraries are served by fare, highest first, then (from, to): in a first
// pass none may take more than half of a leg's leftover seats, a second pass
// fills what remains. The seats are reserved on both legs as ConnPools; each
// leg earns the fare's share by its distance.
func connect(c *engine.TickCtx, legs map[state.ID]*legInfo) {
	s := c.State
	for _, aid := range state.SortedKeys(s.Airlines) {
		a := s.Airlines[aid]
		a.Flows = nil
		var its []itinerary
		for _, hub := range a.Hubs {
			its = append(its, hubItineraries(c, a.ID, hub, legs)...)
		}
		if len(its) == 0 {
			continue
		}
		slices.SortStableFunc(its, func(x, y itinerary) int {
			if x.fare != y.fare {
				if x.fare > y.fare {
					return -1
				}
				return 1
			}
			if d := strings.Compare(x.from, y.from); d != 0 {
				return d
			}
			if d := strings.Compare(x.to, y.to); d != 0 {
				return d
			}
			return int(x.class) - int(y.class)
		})
		got := make([]int, len(its))
		for pass := range 2 {
			for i := range its {
				it := &its[i]
				l1, l2 := legs[it.legs[0].r.ID], legs[it.legs[1].r.ID]
				f1, f2 := &l1.left[it.legs[0].slot(it.class)], &l2.left[it.legs[1].slot(it.class)]
				n := min(it.want-got[i], *f1, *f2)
				if pass == 0 {
					n = min(n, *f1/2, *f2/2)
				}
				if n <= 0 {
					continue
				}
				got[i] += n
				*f1 -= n
				*f2 -= n
			}
		}
		flows := map[string]int{} // "hub from to"
		for i, it := range its {
			if got[i] == 0 {
				continue
			}
			total := int64(got[i]) * it.fare
			rev1 := detmath.RoundCents(float64(float64(total) * it.split))
			reserve(it.legs[0], it.class, got[i], rev1)
			reserve(it.legs[1], it.class, got[i], total-rev1)
			from, to := it.from, it.to
			if to < from {
				from, to = to, from
			}
			flows[it.hub+" "+from+" "+to] += got[i]
		}
		for _, k := range state.SortedKeys(flows) {
			f := strings.Fields(k)
			a.Flows = append(a.Flows, state.HubFlow{Hub: f[0], From: f[1], To: f[2], Pax: flows[k]})
		}
		slices.SortStableFunc(a.Flows, func(x, y state.HubFlow) int { return y.Pax - x.Pax })
		if len(a.Flows) > state.MaxFlows {
			a.Flows = a.Flows[:state.MaxFlows]
		}
	}
}

// reserve adds connecting passengers and their revenue to a leg's pool.
func reserve(h hop, class econ.Class, pax int, rev int64) {
	p := &h.r.Today.ConnOut
	if !h.out {
		p = &h.r.Today.ConnBack
	}
	if class == econ.Biz {
		p.Biz += pax
		p.BizRevenue += rev
		return
	}
	p.Eco += pax
	p.EcoRevenue += rev
}

// hubItineraries lists the connecting demand through one hub of an airline.
func hubItineraries(c *engine.TickCtx, airline state.AirlineID, hub string, legs map[state.ID]*legInfo) []itinerary {
	s, data := c.State, c.Data
	cont, w := &data.Content, &data.World
	var spokes []*state.Route
	direct := map[string]bool{}
	for _, id := range state.SortedKeys(s.Routes) {
		r := s.Routes[id]
		if r.AirlineID != airline {
			continue
		}
		direct[state.MarketKey(r.From, r.To)] = true
		if (r.From == hub || r.To == hub) && legs[id] != nil {
			spokes = append(spokes, r)
		}
	}
	other := func(r *state.Route) string {
		if r.From == hub {
			return r.To
		}
		return r.From
	}
	var out []itinerary
	for i, r1 := range spokes {
		for _, r2 := range spokes[i+1:] {
			o, d := other(r1), other(r2)
			if o == d || direct[state.MarketKey(o, d)] {
				continue
			}
			eo, ok1 := econ.EndOf(w, o)
			ed, ok2 := econ.EndOf(w, d)
			if !ok1 || !ok2 {
				continue
			}
			km := econ.RouteKm(eo.Airport, ed.Airport)
			eco, biz := econ.ClassDemand(s, cont, eo, ed, km)
			split := float64(r1.Km) / float64(max(1, r1.Km+r2.Km))
			for _, cl := range []struct {
				class econ.Class
				d     float64
				fare  int64
			}{
				{econ.Eco, eco, r1.PriceEcoCents + r2.PriceEcoCents},
				{econ.Biz, biz, r1.PriceBizCents + r2.PriceBizCents},
			} {
				sh := min(legs[r1.ID].share[cl.class], legs[r2.ID].share[cl.class])
				perDir := int(float64(float64(float64(cl.d*cont.Balance.Demand.ConnectFactor)*sh)/2) + 0.5)
				if perDir <= 0 {
					continue
				}
				fare := detmath.RoundCents(float64(float64(cl.fare) * cont.Balance.Demand.ConnectingDiscount))
				// O → H → D, then D → H → O.
				out = append(out,
					itinerary{hub: hub, from: o, to: d, class: cl.class, fare: fare, split: split, want: perDir,
						legs: [2]hop{{r1, r1.To == hub}, {r2, r2.From == hub}}},
					itinerary{hub: hub, from: d, to: o, class: cl.class, fare: fare, split: 1 - split, want: perDir,
						legs: [2]hop{{r2, r2.To == hub}, {r1, r1.From == hub}}},
				)
			}
		}
	}
	return out
}
