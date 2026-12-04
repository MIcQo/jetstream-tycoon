// Package fuel runs the global fuel market (TECH_DESIGN §7.0): a daily
// mean-reverting random walk with rare shocks that decay linearly.
package fuel

import (
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// System updates the fuel price once per day.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "fuel" }

// OnTick implements engine.System.
func (System) OnTick(*engine.TickCtx) {}

// OnDay implements engine.System.
func (System) OnDay(c *engine.TickCtx) {
	r := c.RNG()
	Step(&c.State.Fuel, c.Data.Content.Balance.Fuel, r.Float64)
}

// Step advances the market by one day. In factor terms (price / mean):
//
//	f' = f + θ·((1 + shock) − f) + σ·Z + Δshock, clamped to [minFactor, maxFactor]
//
// Z is an Irwin–Hall normal. While no shock is running, a new one starts with
// probability shockChance: shock = ±U(shockMin, shockMax), which then decays to 0
// in equal steps over shockDays. The random draws are always taken in the same
// order (12 for Z, then chance, size and sign), so the stream stays aligned.
func Step(f *state.Fuel, b content.FuelBalance, uniform func() float64) {
	z := detmath.Normal(uniform)
	chance, size, sign := uniform(), uniform(), uniform()

	delta := 0.0
	if f.ShockLeft > 0 {
		f.ShockLeft--
		delta = -f.ShockStep
		if f.ShockLeft == 0 {
			delta = -f.Shock // remove any float remainder exactly
		}
	} else if chance < b.ShockChance {
		shock := b.ShockMin + float64((b.ShockMax-b.ShockMin)*size)
		if sign < 0.5 {
			shock = -shock
		}
		f.ShockLeft = b.ShockDays
		f.ShockStep = shock / float64(b.ShockDays)
		delta = shock
	}
	f.Shock += delta
	if f.ShockLeft == 0 {
		f.Shock, f.ShockStep = 0, 0
	}

	next := f.Factor + float64(b.Theta*((1+f.Shock-delta)-f.Factor)) + float64(b.Sigma*z) + delta
	f.Factor = detmath.Clamp(detmath.Finite(next, "fuel_price"), b.MinFactor, b.MaxFactor)
	f.History = append(f.History, f.Factor)
	if n := len(f.History); n > state.FuelHistoryDays {
		f.History = append([]float64(nil), f.History[n-state.FuelHistoryDays:]...)
	}
}
