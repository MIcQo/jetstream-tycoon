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
