package detmath_test

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
)

func TestSinCosAccuracy(t *testing.T) {
	for i := -4000; i <= 4000; i++ {
		x := float64(i) * 0.00314159 // [−4π, 4π]
		if d := math.Abs(detmath.Sin(x) - math.Sin(x)); d > 4e-16 {
			t.Fatalf("Sin(%v) off by %g", x, d)
		}
		if d := math.Abs(detmath.Cos(x) - math.Cos(x)); d > 4e-16 {
			t.Fatalf("Cos(%v) off by %g", x, d)
		}
	}
	if detmath.Sin(0) != 0 || detmath.Cos(0) != 1 {
		t.Error("exact values at 0")
	}
}

func TestAsinAccuracy(t *testing.T) {
	for i := -1000; i <= 1000; i++ {
		x := float64(i) / 1000
		if d := math.Abs(detmath.Asin(x) - math.Asin(x)); d > 1e-15 {
			t.Fatalf("Asin(%v) off by %g", x, d)
		}
	}
	if detmath.Asin(1.5) != detmath.Asin(1) || math.Abs(detmath.Asin(1)-math.Pi/2) > 1e-16 {
		t.Error("Asin clamp")
	}
}

func TestGreatCircleKm(t *testing.T) {
	if d := detmath.GreatCircleKm(51.4706, -0.461941, 40.639801, -73.7789); math.Abs(d-5540) > 15 {
		t.Errorf("LHR–JFK = %v", d)
	}
	if d := detmath.GreatCircleKm(10, 20, 10, 20); d != 0 {
		t.Errorf("same point = %v", d)
	}
	if d := detmath.GreatCircleKm(0, 0, 0, 180); math.Abs(d-math.Pi*detmath.EarthKm) > 1e-9 {
		t.Errorf("antipodes = %v", d)
	}
}

// The game's distances agree with tools/datagen (math.Sin/Asin) for every
// precomputed candidate pair: the rounded km is the same.
func TestGreatCircleMatchesDatagen(t *testing.T) {
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	w := &b.World
	n := 0
	for _, from := range w.Airports {
		for _, c := range w.Candidates[from.IATA] {
			to, _ := w.Airport(c.To)
			km := detmath.GreatCircleKm(from.Lat, from.Lon, to.Lat, to.Lon)
			if int(km+0.5) != c.Km {
				t.Fatalf("%s–%s: %v km, datagen %d", from.IATA, c.To, km, c.Km)
			}
			n++
		}
	}
	if n < 10_000 {
		t.Fatalf("only %d pairs checked", n)
	}
}

// TestDeterministicTrigVectors pins the bits of Sin, Cos, Asin and GreatCircleKm.
// CI runs it on amd64, arm64 and wasm (ADR-0021). Regenerate with -update.
func TestDeterministicTrigVectors(t *testing.T) {
	const path = "testdata/trig.txt"
	var got []string
	for i := -64; i <= 64; i++ {
		x := float64(i) * 0.19634954084936207 // multiples of π/16
		y := float64(i) / 64
		got = append(got, fmt.Sprintf("%016x sin=%016x cos=%016x asin=%016x", math.Float64bits(x),
			math.Float64bits(detmath.Sin(x)), math.Float64bits(detmath.Cos(x)), math.Float64bits(detmath.Asin(y))))
	}
	for i := 0; i < 32; i++ {
		lat1, lon1 := float64(i*5-80), float64(i*11-170)
		lat2, lon2 := float64(80-i*3), float64(170-i*7)
		got = append(got, fmt.Sprintf("gc %v,%v %v,%v %016x", lat1, lon1, lat2, lon2, math.Float64bits(detmath.GreatCircleKm(lat1, lon1, lat2, lon2))))
	}
	if *update {
		if err := os.WriteFile(path, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(want) != len(got) {
		t.Fatalf("%d lines, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("line %d:\n got  %s\n want %s", i, got[i], want[i])
		}
	}
}
