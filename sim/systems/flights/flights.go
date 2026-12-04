// Package flights flies the planes (TECH_DESIGN §7.4 steps 3–4): every tick it
// lands planes that are due and departs idle planes on their routes. A
// departure books all of its accounting at the departure tick: the reliability
// roll, boarding, ticket revenue, fuel, airport fees, wear and reputation.
package flights

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Delays last 1 to maxDelayTicks ticks.
const maxDelayTicks = 3

// Outcomes of a departure.
const (
	OK = iota
	Delayed
	Cancelled
)

// System lands and departs planes.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "flights" }

// OnDay implements engine.System.
func (System) OnDay(*engine.TickCtx) {}

// OnTick handles every plane in ID order.
func (System) OnTick(c *engine.TickCtx) {
	s := c.State
	for _, id := range state.SortedKeys(s.Planes) {
		p := s.Planes[id]
		if p.State == state.PlaneFlying && s.Tick >= p.BusyUntil {
			land(p)
		}
		if (p.State == state.PlaneReconfig || p.State == state.PlaneOverhaul) && s.Tick >= p.BusyUntil {
			if p.State == state.PlaneOverhaul {
				p.Condition = 1 // overhauled: like new, but no younger
			}
			p.State = state.PlaneIdle // back from the hangar where it stood
		}
		if p.State != state.PlaneIdle || s.Tick < p.BusyUntil || p.RouteID == "" {
			continue
		}
		r, ok := s.Routes[p.RouteID]
		if !ok {
			continue
		}
		depart(c, p, r)
	}
}

func land(p *state.Plane) {
	p.State = state.PlaneIdle
	p.At = p.FlightTo
	p.FlightFrom, p.FlightTo, p.DepartTick = "", "", 0
}

// leg describes one departure being processed.
type leg struct {
	model    content.PlaneModel
	from, to econ.End
	out      bool
}

func depart(c *engine.TickCtx, p *state.Plane, r *state.Route) {
	s, data := c.State, c.Data
	model, ok := data.Content.Plane(p.ModelID)
	if !ok {
		return
	}
	l := leg{model: model, out: p.At != r.To}
	from, to := r.From, r.To
	if !l.out {
		from, to = r.To, r.From
	}
	l.from, _ = econ.EndOf(&data.World, from)
	l.to, _ = econ.EndOf(&data.World, to)
	if !canDepart(c, p, r, l) {
		return
	}
	a := s.Airlines[p.AirlineID]
	b := data.Content.Balance

	// Roll the outcome: always three draws, in this order.
	rnd := c.RNG(string(p.ID))
	u1, u2, u3 := rnd.Float64(), rnd.Float64(), rnd.Float64()
	target := effects.Target{Airline: string(p.AirlineID), Country: l.from.Airport.ISO2, Airport: from, Route: string(r.ID), Plane: string(p.ID)}
	cw := b.Flights.ConditionReliability
	pSuccess := float64(float64(econ.PlaneReliability(model, p.Level)*float64(1-cw+float64(cw*p.Condition))) *
		effects.Apply(s, effects.StatReliability, 1, target))
	if p.AgeDays > model.MaxAgeDays {
		pSuccess = float64(pSuccess * b.Aging.OverAgeReliability) // unsafe past its maximum age
	}
	outcome := Roll(pSuccess, b.Flights.DelayShareOfFailures, u1, u2)

	// Board each class from today's pool for this direction.
	pool, poolBiz, deps := &r.Today.PoolOut, &r.Today.PoolOutBiz, &r.Today.DepsOut
	if !l.out {
		pool, poolBiz, deps = &r.Today.PoolBack, &r.Today.PoolBackBiz, &r.Today.DepsBack
	}
	seats := econ.Seats(p)
	boardedEco := min(p.SeatsEco, ceilDiv(*pool, max(1, *deps)))
	boardedBiz := min(p.SeatsBiz, ceilDiv(*poolBiz, max(1, *deps)))
	*pool -= boardedEco
	*poolBiz -= boardedBiz
	// Then connecting passengers, into the seats left (TECH_DESIGN §7.4).
	conn := &r.Today.ConnOut
	if !l.out {
		conn = &r.Today.ConnBack
	}
	connEco, revEco := takeConn(&conn.Eco, &conn.EcoRevenue, p.SeatsEco-boardedEco, *deps)
	connBiz, revBiz := takeConn(&conn.Biz, &conn.BizRevenue, p.SeatsBiz-boardedBiz, *deps)
	boarded := boardedEco + boardedBiz + connEco + connBiz
	if *deps > 0 {
		*deps--
	}

	a.Ops.Flights++
	flightTicks := econ.FlightTicks(model, r.Km)
	switch outcome {
	case Cancelled:
		// Half of the passengers rebook onto a later departure today; the plane
		// stays on the ground for the slot.
		*pool += int(float64(float64(boardedEco) * b.Flights.CancelRebookShare))
		*poolBiz += int(float64(float64(boardedBiz) * b.Flights.CancelRebookShare))
		putBackConn(&conn.Eco, &conn.EcoRevenue, connEco, revEco, b.Flights.CancelRebookShare)
		putBackConn(&conn.Biz, &conn.BizRevenue, connBiz, revBiz, b.Flights.CancelRebookShare)
		a.Ops.Cancelled++
		a.Reputation = detmath.Clamp(a.Reputation-b.Reputation.CancelPenalty, 0, 100)
		p.BusyUntil = s.Tick + int64(flightTicks+b.Flights.TurnaroundTicks)
		r.Today.Flights++
		r.Today.Seats += seats
		r.Today.SeatsBiz += p.SeatsBiz
		return
	case Delayed:
		a.Ops.Delayed++
		a.Reputation = detmath.Clamp(a.Reputation-b.Reputation.DelayPenalty, 0, 100)
	default:
		a.Ops.OnTime++
	}

	// Money, all booked now (the departure day).
	revenueFactor := effects.Apply(s, effects.StatRevenue, 1, target)
	if outcome == Delayed {
		revenueFactor = float64(revenueFactor * b.Flights.DelayRevenueFactor)
	}
	fares := float64(float64(boardedEco)*float64(r.PriceEcoCents)) + float64(float64(boardedBiz)*float64(r.PriceBizCents)) + float64(revEco+revBiz)
	revenue := detmath.RoundCents(float64(fares * revenueFactor))
	a.Book(state.CatTickets, revenue)

	fuelPrice := float64(s.Fuel.FuelPrice() * effects.Apply(s, effects.StatFuelPrice, 1, target))
	burn := float64(float64(float64(r.Km)*model.BurnPerKm) * float64(1-econ.PlaneEfficiency(model, p.Level)))
	a.Book(state.CatFuel, -detmath.RoundCents(float64(burn*fuelPrice)))

	payFees(c, p.AirlineID, l, boarded)

	// Wear: condition falls per flight hour, faster for older planes.
	age := float64(p.AgeDays) / float64(max(1, model.MaxAgeDays))
	wear := float64(float64(b.Aging.ConditionDecayPerHour*float64(1+age)) * float64(flightTicks))
	p.Condition = detmath.Clamp(p.Condition-wear, 0, 1)

	delay := 0
	if outcome == Delayed {
		delay = 1 + int(float64(u3*maxDelayTicks))
	}
	p.State = state.PlaneFlying
	p.FlightFrom, p.FlightTo, p.DepartTick = from, to, s.Tick
	p.At = ""
	p.BusyUntil = s.Tick + int64(flightTicks+delay+b.Flights.TurnaroundTicks)

	r.Today.Flights++
	r.Today.Seats += seats
	r.Today.SeatsBiz += p.SeatsBiz
	r.Today.Pax += boarded
	r.Today.PaxBiz += boardedBiz + connBiz
	r.Today.PaxConn += connEco + connBiz
	r.Today.Revenue += revenue
}

// takeConn boards connecting passengers from a pool into free seats, spread
// over the departures left like direct passengers, with their share of the
// pool's revenue.
func takeConn(pool *int, rev *int64, free, deps int) (int, int64) {
	n := min(max(0, free), ceilDiv(*pool, max(1, deps)))
	if n <= 0 {
		return 0, 0
	}
	got := *rev * int64(n) / int64(*pool)
	*pool -= n
	*rev -= got
	return n, got
}

// putBackConn returns part of a cancelled flight's connecting passengers, with
// their revenue, to the pool for later departures; the rest are lost.
func putBackConn(pool *int, rev *int64, n int, got int64, share float64) {
	back := int(float64(float64(n) * share))
	if back <= 0 {
		return
	}
	*pool += back
	*rev += got * int64(back) / int64(n)
}

// canDepart checks access at both ends, closures, suspensions and a lessee's
// daily departures cap at the origin.
func canDepart(c *engine.TickCtx, p *state.Plane, r *state.Route, l leg) bool {
	s := c.State
	if !econ.HasAccess(s, p.AirlineID, l.from.Airport) || !econ.HasAccess(s, p.AirlineID, l.to.Airport) {
		return false
	}
	for _, e := range []econ.End{l.from, l.to} {
		if effects.Apply(s, effects.StatAirportClosed, 0, effects.Target{Country: e.Airport.ISO2, Airport: e.Airport.IATA}) >= 0.5 {
			return false
		}
	}
	if effects.Apply(s, effects.StatRouteSuspended, 0, effects.Target{Airline: string(p.AirlineID), Route: string(r.ID)}) >= 0.5 {
		return false
	}
	if lr, ok := s.LandingRights[state.LandingRightKey(p.AirlineID, l.from.Airport.IATA)]; ok && econ.CountryOwner(s, l.from.Airport.ISO2) != p.AirlineID {
		if lr.UsedDay != s.Day() {
			lr.UsedDay, lr.Used = s.Day(), 0
		}
		if lr.Used >= lr.DeparturesCap {
			return false
		}
		lr.Used++ // a cancelled departure still uses its slot
	}
	return true
}

// payFees charges the origin airport's fees: per passenger plus per landing, at
// its current level, ×leasedFeeMultiplier for an airline that doesn't own the
// country. The owner receives ownerFeeShare of other airlines' fees if it has
// departed from that airport itself in the last activeServiceDays.
func payFees(c *engine.TickCtx, airline state.AirlineID, l leg, pax int) {
	s, b := c.State, c.Data.Content.Balance
	level := econ.Level(&c.Data.Content, econ.AirportLevel(s, l.from.Airport))
	fee := float64(level.FeePerPaxCents*int64(pax) + level.FeePerLandingCents)
	owner := econ.CountryOwner(s, l.from.Airport.ISO2)
	if owner == airline {
		if ap, ok := s.Airports[l.from.Airport.IATA]; ok {
			ap.OwnerDepartedTick = s.Tick
		}
		s.Airlines[airline].Book(state.CatFees, -detmath.RoundCents(fee))
		return
	}
	paid := detmath.RoundCents(float64(fee * b.Leases.LeasedFeeMultiplier))
	s.Airlines[airline].Book(state.CatFees, -paid)
	o, ok := s.Airlines[owner]
	ap, served := s.Airports[l.from.Airport.IATA]
	if !ok || !served || ap.OwnerDepartedTick == 0 || s.Tick-ap.OwnerDepartedTick > int64(b.Countries.ActiveServiceDays*state.TicksPerDay) {
		return
	}
	o.Book(state.CatFeeShare, detmath.RoundCents(float64(float64(paid)*b.Countries.OwnerFeeShare)))
}

// Roll turns two uniform draws into an outcome: OK with probability pSuccess;
// otherwise Delayed with probability delayShare, else Cancelled.
func Roll(pSuccess, delayShare, u1, u2 float64) int {
	if u1 < pSuccess {
		return OK
	}
	if u2 < delayShare {
		return Delayed
	}
	return Cancelled
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }
