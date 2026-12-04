package econ

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// FlightTicks is a leg's duration in whole ticks: ceil(km / speed · 60) minutes,
// rounded up to hours, at least 1 (TECH_DESIGN §7.0).
func FlightTicks(m content.PlaneModel, km int) int {
	if m.SpeedKmh <= 0 {
		return 1
	}
	minutes := (km*60 + m.SpeedKmh - 1) / m.SpeedKmh
	return max(1, (minutes+59)/60)
}

// PlaneReliability is the model's base reliability plus the bonuses of the
// plane's upgrade levels (Levels[0] is level 2).
func PlaneReliability(m content.PlaneModel, level int) float64 {
	r := m.Reliability
	for i := 0; i < level-1 && i < len(m.Levels); i++ {
		r += m.Levels[i].Reliability
	}
	return r
}

// PlaneEfficiency is the fuel saving from the plane's upgrade levels.
func PlaneEfficiency(m content.PlaneModel, level int) float64 {
	e := 0.0
	for i := 0; i < level-1 && i < len(m.Levels); i++ {
		e += m.Levels[i].Efficiency
	}
	return e
}

// PlaneSeatUnits is a model's seat units plus those added by the plane's
// upgrade levels; a business seat takes 2 units.
func PlaneSeatUnits(m content.PlaneModel, level int) int {
	n := m.SeatUnits
	for i := 0; i < level-1 && i < len(m.Levels); i++ {
		n += m.Levels[i].SeatUnits
	}
	return n
}

// Seats is a plane's seat count (all classes).
func Seats(p *state.Plane) int { return p.SeatsEco + p.SeatsBiz }

// Leg is one scheduled departure of a plane.
type Leg struct {
	Tick int64
	Out  bool // From → To
}

// Schedule lists the departures a plane on a route would make in ticks
// [from, to], if every flight went to plan: it leaves as soon as it is ready,
// alternating direction, each leg taking FlightTicks plus the turnaround.
func Schedule(p *state.Plane, r *state.Route, m content.PlaneModel, turnaround int, from, to int64) []Leg {
	ready, at := from, p.At
	if p.State == state.PlaneFlying {
		ready, at = max(from, p.BusyUntil), p.FlightTo
	} else if p.BusyUntil > from {
		ready = p.BusyUntil
	}
	if at != r.To {
		at = r.From // a plane elsewhere repositions to the route's start
	}
	step := int64(FlightTicks(m, r.Km) + turnaround)
	var legs []Leg
	for t := ready; t <= to; t += step {
		out := at == r.From
		legs = append(legs, Leg{Tick: t, Out: out})
		if out {
			at = r.To
		} else {
			at = r.From
		}
	}
	return legs
}

// Offered is the capacity a route's planes offer in a window: seats per class
// and direction, and departures per direction.
type Offered struct {
	EcoOut, EcoBack, BizOut, BizBack int
	DepsOut, DepsBack                int
	// Legs lists the departures with their plane, for cost estimates.
	Legs []PlaneLeg
}

// PlaneLeg is one scheduled departure of a plane.
type PlaneLeg struct {
	Plane *state.Plane
	Model content.PlaneModel
	Out   bool
}

// Offer simulates a route's planes from tick `start` to tick `to` (as if
// every flight went to plan) and counts the departures at or after `from`.
// The Demand system uses start = from (the rest of today); the forecast starts
// now and counts only the next full day.
func Offer(s *state.State, plane func(string) (content.PlaneModel, bool), r *state.Route, turnaround int, start, to, from int64) Offered {
	var o Offered
	for _, pid := range r.PlaneIDs {
		p, ok := s.Planes[pid]
		if !ok {
			continue
		}
		model, ok := plane(p.ModelID)
		if !ok {
			continue
		}
		for _, leg := range Schedule(p, r, model, turnaround, start, to) {
			if leg.Tick < from {
				continue
			}
			o.Legs = append(o.Legs, PlaneLeg{Plane: p, Model: model, Out: leg.Out})
			if leg.Out {
				o.EcoOut += p.SeatsEco
				o.BizOut += p.SeatsBiz
				o.DepsOut++
			} else {
				o.EcoBack += p.SeatsEco
				o.BizBack += p.SeatsBiz
				o.DepsBack++
			}
		}
	}
	return o
}
