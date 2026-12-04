package bridge

import (
	"encoding/json"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// TestForecastMatchesNextDay checks the route forecast against the day the
// simulation then plays: passengers, revenue and fuel within 5%.
func TestForecastMatchesNextDay(t *testing.T) {
	for _, tc := range []struct {
		name  string
		price float64 // × the route's current economy fare
	}{{"seat-limited", 1}, {"demand-limited", 2.2}} {
		t.Run(tc.name, func(t *testing.T) {
			var s Session
			if _, err := s.NewGame(`{"seed":7,"airlineName":"F","homeCountry":"GB","difficulty":"normal"}`); err != nil {
				t.Fatal(err)
			}
			for _, cmd := range []string{
				`{"type":"activateAirport","airport":"EDI"}`,
				`{"type":"openRoute","from":"LHR","to":"EDI"}`,
			} {
				if res := s.Command(cmd); res != `{"ok":true}` {
					t.Fatalf("%s: %s", cmd, res)
				}
				if _, err := s.Advance(1); err != nil {
					t.Fatal(err)
				}
			}
			for _, id := range state.SortedKeys(s.engine.State.Routes) {
				if res := s.Command(`{"type":"assignPlane","plane":"pl1","route":"` + string(id) + `"}`); res != `{"ok":true}` {
					t.Fatalf("assign: %s", res)
				}
			}
			if _, err := s.Advance(3*state.TicksPerDay + 5); err != nil {
				t.Fatal(err)
			}
			var r *state.Route
			for _, id := range state.SortedKeys(s.engine.State.Routes) {
				if rr := s.engine.State.Routes[id]; rr.AirlineID == state.PlayerID {
					r = rr
					break
				}
			}
			if r == nil {
				t.Fatal("no starter route")
			}
			price := int64(float64(float64(r.PriceEcoCents) * tc.price))
			if res := s.Command(`{"type":"setPrice","route":"` + string(r.ID) + `","priceCents":` + itoa(price) + `}`); res != `{"ok":true}` {
				t.Fatalf("setPrice: %s", res)
			}
			if _, err := s.Advance(0); err != nil {
				t.Fatal(err)
			}
			out, err := s.Query(`{"type":"routeForecast","route":"` + string(r.ID) + `"}`)
			if err != nil {
				t.Fatal(err)
			}
			var f RouteForecast
			if err := json.Unmarshal([]byte(out), &f); err != nil || !f.OK {
				t.Fatalf("forecast %s: %v", out, err)
			}
			// Play to the last tick of the next day.
			st := s.engine.State
			if _, err := s.Advance(int((st.Day()+2)*state.TicksPerDay - 1 - st.Tick)); err != nil {
				t.Fatal(err)
			}
			got := s.engine.State.Routes[r.ID].Today
			fc := f.Forecast
			t.Logf("forecast pax %d+%d rev %d flights %d; got pax %d (biz %d) rev %d flights %d",
				fc.Eco.Pax, fc.Biz.Pax, fc.RevenueCents, fc.Flights, got.Pax, got.PaxBiz, got.Revenue, got.Flights)
			within(t, "pax", float64(fc.Eco.Pax+fc.Biz.Pax), float64(got.Pax))
			within(t, "revenue", float64(fc.RevenueCents), float64(got.Revenue))
			// The player flies one route: the day's ledger is the route's.
			led := s.engine.State.Player().Today
			within(t, "fuel", float64(fc.FuelCents), float64(-led[state.CatFuel]))
			within(t, "fees", float64(fc.FeesCents), float64(-led[state.CatFees]))
			if fc.Flights != got.Flights {
				t.Errorf("flights %d, played %d", fc.Flights, got.Flights)
			}
		})
	}
}

func within(t *testing.T, what string, want, got float64) {
	t.Helper()
	if d := want - got; d > 0.05*got || -d > 0.05*got {
		t.Errorf("%s: forecast %.0f, played %.0f", what, want, got)
	}
}

func itoa(n int64) string {
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
