package fuel_test

import (
	"math"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/rng"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/fuel"
)

var bal = content.FuelBalance{
	MeanCentsPerUnit: 80, Theta: 0.05, Sigma: 0.02, ShockChance: 0.01,
	ShockMin: 0.2, ShockMax: 0.6, ShockDays: 20, MinFactor: 0.4, MaxFactor: 3,
}

// seq returns a uniform source that yields the given values, then 0.5 forever,
// and counts the draws.
func seq(vals ...float64) (func() float64, *int) {
	n := 0
	return func() float64 {
		n++
		if n <= len(vals) {
			return vals[n-1]
		}
		return 0.5
	}, &n
}

// calm is one day's draws with Z = 0 and no shock (chance draw 0.99).
func calm() []float64 {
	return []float64{0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.99, 0.5, 0.5}
}

func TestMeanReversionWithoutNoise(t *testing.T) {
	f := state.Fuel{MeanCents: 80, Factor: 2}
	for range 10 {
		u, _ := seq(calm()...)
		fuel.Step(&f, bal, u)
	}
	want := 1 + math.Pow(0.95, 10)
	if math.Abs(f.Factor-want) > 1e-12 {
		t.Errorf("factor after 10 calm days = %v, want %v", f.Factor, want)
	}
	if len(f.History) != 10 {
		t.Errorf("history %d", len(f.History))
	}
}

func TestEachDayTakesFifteenDraws(t *testing.T) {
	f := state.Fuel{MeanCents: 80, Factor: 1}
	u, n := seq()
	fuel.Step(&f, bal, u)
	if *n != 15 {
		t.Errorf("draws = %d, want 15", *n)
	}
}

func TestShockJumpsThenDecaysToZero(t *testing.T) {
	f := state.Fuel{MeanCents: 80, Factor: 1}
	day := calm()
	day[12], day[13], day[14] = 0.001, 1, 0.9 // shock: chance hit, max size, positive
	u, _ := seq(day...)
	fuel.Step(&f, bal, u)
	if f.ShockLeft != 20 || math.Abs(f.Shock-0.6) > 1e-12 || math.Abs(f.Factor-1.6) > 1e-12 {
		t.Fatalf("after shock: %+v", f)
	}
	for d := 1; d <= 20; d++ {
		c, _ := seq(calm()...)
		fuel.Step(&f, bal, c)
	}
	if f.ShockLeft != 0 || f.Shock != 0 || f.ShockStep != 0 {
		t.Errorf("shock not fully decayed: %+v", f)
	}
	// With Z = 0 the base price stays at the mean: only the shock moved it.
	if math.Abs(f.Factor-1) > 1e-9 {
		t.Errorf("factor after the shock = %v, want 1", f.Factor)
	}

	neg := calm()
	neg[12], neg[13], neg[14] = 0, 0, 0.1 // negative, minimum size
	g := state.Fuel{MeanCents: 80, Factor: 1}
	u2, _ := seq(neg...)
	fuel.Step(&g, bal, u2)
	if math.Abs(g.Factor-0.8) > 1e-12 {
		t.Errorf("negative shock factor = %v, want 0.8", g.Factor)
	}
	// No new shock starts while one is running.
	u3, _ := seq(neg...)
	fuel.Step(&g, bal, u3)
	if g.ShockLeft != 19 {
		t.Errorf("a second shock started: %+v", g)
	}
}

func TestClampAndHistoryCap(t *testing.T) {
	f := state.Fuel{MeanCents: 80, Factor: 1}
	high := calm()
	for i := range 12 {
		high[i] = 1 // Z = +6
	}
	for range 200 {
		u, _ := seq(high...)
		fuel.Step(&f, bal, u)
	}
	if f.Factor > bal.MaxFactor || len(f.History) != state.FuelHistoryDays {
		t.Errorf("factor %v history %d", f.Factor, len(f.History))
	}
	f.Factor = 0.41
	low := calm()
	for i := range 12 {
		low[i] = 0
	}
	u, _ := seq(low...)
	fuel.Step(&f, bal, u)
	if f.Factor != bal.MinFactor {
		t.Errorf("factor %v, want clamp to %v", f.Factor, bal.MinFactor)
	}
}

// Over many years the price stays near its mean and inside the clamp.
func TestLongRunStaysNearMean(t *testing.T) {
	f := state.Fuel{MeanCents: 80, Factor: 1}
	sum, lo, hi := 0.0, 10.0, 0.0
	days := 365 * 50
	for d := range days {
		r := rng.For(7, "fuel", int64(d))
		fuel.Step(&f, bal, r.Float64)
		sum += f.Factor
		lo, hi = math.Min(lo, f.Factor), math.Max(hi, f.Factor)
	}
	mean := sum / float64(days)
	if math.Abs(mean-1) > 0.05 || lo < bal.MinFactor || hi > bal.MaxFactor {
		t.Errorf("mean %v, range [%v, %v]", mean, lo, hi)
	}
	if hi < 1.3 {
		t.Errorf("max factor %v: shocks never showed up", hi)
	}
}

func TestPriceInCents(t *testing.T) {
	if p := (state.Fuel{MeanCents: 80, Factor: 1.25}).FuelPrice(); p != 100 {
		t.Errorf("price = %v", p)
	}
}
