package bridge_test

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim"
	"github.com/MIcQo/jetstream-tycoon/sim/bridge"
	"github.com/MIcQo/jetstream-tycoon/sim/save"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func decode[T any](t *testing.T, s string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("bad JSON %q: %v", s, err)
	}
	return v
}

func TestNewGameAndAdvance(t *testing.T) {
	var s bridge.Session
	v := decode[bridge.View](t, must(t)(s.NewGame(`{"seed":42,"airlineName":"Test Air","homeCountry":"GB","difficulty":"normal"}`)))
	if v.Tick != 0 || v.Day != 0 || v.Speed != 1 || v.CashCents <= 0 || v.AirlineName != "Test Air" || v.HomeCountry != "GB" || !strings.HasPrefix(v.ContentVersion, "c") || v.SchemaVersion != state.SchemaVersion {
		t.Fatalf("initial view = %+v", v)
	}

	r := decode[bridge.AdvanceResult](t, must(t)(s.Advance(24)))
	// Day 1 starts with the starter plane's and the hub's upkeep.
	if r.View.Tick != 24 || r.View.Day != 1 || r.View.CashCents >= v.CashCents {
		t.Fatalf("after 24 ticks: %+v", r.View)
	}
	if len(r.Notifications) != 1 || r.Notifications[0].Key != "notifications.day.started" {
		t.Fatalf("notifications = %+v", r.Notifications)
	}

	// A second session with the same seed is identical (deterministic).
	var s2 bridge.Session
	must(t)(s2.NewGame(`{"seed":42,"airlineName":"Test Air","homeCountry":"GB","difficulty":"normal"}`))
	r2 := decode[bridge.AdvanceResult](t, must(t)(s2.Advance(24)))
	if r2.View != r.View {
		t.Fatalf("same seed, different view: %+v vs %+v", r2.View, r.View)
	}
}

func TestCommands(t *testing.T) {
	var s bridge.Session
	if got := s.Command(`{"type":"setSpeed","speed":2}`); got != `{"ok":false,"errorKey":"errors.sim.not_started"}` {
		t.Fatalf("command before start = %s", got)
	}
	must(t)(s.NewGame(`{"seed":1,"airlineName":"Test Air","homeCountry":"GB","difficulty":"normal"}`))

	cases := map[string]string{
		`{"type":"setSpeed","speed":4}`:        `{"ok":true}`,
		`{"type":"setSpeed","speed":3}`:        `{"ok":false,"errorKey":"errors.cmd.invalid_speed"}`,
		`{"type":"warp"}`:                      `{"ok":false,"errorKey":"errors.cmd.unknown_type"}`,
		`{oops`:                                `{"ok":false,"errorKey":"errors.cmd.malformed"}`,
		`{"type":"buyCountry","country":"GB"}`: `{"ok":false,"errorKey":"errors.cmd.country_owned"}`,
		`{"type":"buyCountry","country":"MS"}`: `{"ok":true}`,
	}
	for in, want := range cases {
		if got := s.Command(in); got != want {
			t.Errorf("Command(%s) = %s, want %s", in, got, want)
		}
	}

	// Accepted commands apply at the next boundary, even with Advance(0) while paused.
	before := decode[bridge.View](t, must(t)(s.NewGame(`{"seed":1,"airlineName":"Test Air","homeCountry":"GB","difficulty":"normal"}`))).CashCents
	for in := range cases {
		s.Command(in)
	}
	if v := decode[bridge.AdvanceResult](t, must(t)(s.Advance(0))).View; v.Speed != 4 || v.Tick != 0 || v.CashCents >= before {
		t.Fatalf("after Advance(0): %+v (cash before %d)", v, before)
	}
}

func TestErrors(t *testing.T) {
	var s bridge.Session
	if _, err := s.Advance(1); !errors.Is(err, bridge.ErrNotStarted) {
		t.Errorf("Advance before start = %v", err)
	}
	if _, err := s.NewGame(`nope`); err == nil || !strings.Contains(err.Error(), "newGame") {
		t.Errorf("bad newGame request = %v", err)
	}
	must(t)(s.NewGame(`{"seed":1,"airlineName":"Test Air","homeCountry":"GB","difficulty":"normal"}`))
	if _, err := s.Advance(-1); err == nil {
		t.Error("negative ticks accepted")
	}
}

func must(t *testing.T) func(string, error) string {
	return func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
}

func TestAdvanceReturnsEmptyArraysNotNull(t *testing.T) {
	var s bridge.Session
	must(t)(s.NewGame(`{"seed":1,"airlineName":"Test Air","homeCountry":"GB","difficulty":"normal"}`))
	out := must(t)(s.Advance(1))
	if !strings.Contains(out, `"notifications":[]`) || !strings.Contains(out, `"rejected":[]`) || !strings.Contains(out, `"reports":[]`) {
		t.Fatalf("Advance(1) = %s, want empty arrays", out)
	}
}

func TestGuard(t *testing.T) {
	if got := bridge.Guard(func() (string, error) { return `{"ok":true}`, nil }); got != `{"ok":true}` {
		t.Errorf("success = %s", got)
	}
	if got := bridge.Guard(func() (string, error) { return "", errors.New(`bad "input"`) }); got != `{"error":"bad \"input\""}` {
		t.Errorf("error = %s", got)
	}
	got := bridge.Guard(func() (string, error) { panic("kaboom") })
	var e struct{ Error string }
	if err := json.Unmarshal([]byte(got), &e); err != nil || !strings.HasPrefix(e.Error, "panic: kaboom\n") ||
		!strings.Contains(e.Error, "goroutine") || len(e.Error) > 4200 {
		t.Errorf("panic = %.200s (len %d)", got, len(got))
	}
}

func TestReportsAreReturnedOnceAndBounded(t *testing.T) {
	var s bridge.Session
	s.ReportNonFinite("before_start", 1) // no game yet: tick 0
	must(t)(s.NewGame(`{"seed":1,"airlineName":"Test Air","homeCountry":"GB","difficulty":"normal"}`))
	first := decode[bridge.AdvanceResult](t, must(t)(s.Advance(3)))
	if want := []bridge.Report{{Kind: "nonFinite", Context: "before_start", Detail: "1", Tick: 0}}; !reflect.DeepEqual(first.Reports, want) {
		t.Fatalf("first reports = %+v, want %+v", first.Reports, want)
	}
	s.ReportNonFinite("fuel_price", math.Inf(1))

	r := decode[bridge.AdvanceResult](t, must(t)(s.Advance(1)))
	if want := []bridge.Report{{Kind: "nonFinite", Context: "fuel_price", Detail: "+Inf", Tick: 3}}; !reflect.DeepEqual(r.Reports, want) {
		t.Fatalf("reports = %+v, want %+v", r.Reports, want)
	}
	if again := decode[bridge.AdvanceResult](t, must(t)(s.Advance(1))); len(again.Reports) != 0 {
		t.Fatalf("reports not cleared: %+v", again.Reports)
	}

	for i := 0; i < 60; i++ {
		s.ReportNonFinite("loop", math.NaN())
	}
	if n := len(decode[bridge.AdvanceResult](t, must(t)(s.Advance(1))).Reports); n != 50 {
		t.Fatalf("got %d reports, want the cap of 50", n)
	}
}

func TestNewGameValidationErrorKeys(t *testing.T) {
	var s bridge.Session
	got := bridge.Guard(func() (string, error) {
		return s.NewGame(`{"seed":1,"airlineName":"X","homeCountry":"ZZ","difficulty":"normal"}`)
	})
	if got != `{"error":"errors.newgame.home_country"}` {
		t.Errorf("unknown home country = %s", got)
	}
	if _, err := s.Advance(1); !errors.Is(err, bridge.ErrNotStarted) {
		t.Error("a failed newGame must not start a session")
	}
}

func TestSaveAndLoad(t *testing.T) {
	var s bridge.Session
	if _, err := s.Save(); !errors.Is(err, bridge.ErrNotStarted) {
		t.Errorf("save before start: %v", err)
	}
	must(t)(s.NewGame(`{"seed":3,"airlineName":"Saver","homeCountry":"JP","difficulty":"easy"}`))
	must(t)(s.Advance(30))
	data, err := s.Save()
	if err != nil {
		t.Fatal(err)
	}
	before := decode[bridge.AdvanceResult](t, must(t)(s.Advance(10))).View

	var other bridge.Session
	v := decode[bridge.View](t, must(t)(other.Load(data)))
	if v.Tick != 30 || v.AirlineName != "Saver" || v.HomeCountry != "JP" || !strings.HasPrefix(v.ContentVersion, "c") {
		t.Fatalf("loaded view = %+v", v)
	}
	// The loaded game continues exactly like the original.
	after := decode[bridge.AdvanceResult](t, must(t)(other.Advance(10))).View
	if after != before {
		t.Errorf("continued differently: %+v vs %+v", after, before)
	}

	// A bad save keeps the current game.
	if _, err := other.Load([]byte("garbage")); err == nil {
		t.Error("garbage loaded")
	}
	if v := decode[bridge.AdvanceResult](t, must(t)(other.Advance(0))).View; v.Tick != 40 {
		t.Errorf("game lost after a failed load: tick %d", v.Tick)
	}
	empty, _ := save.Encode(state.New(1), "c")
	if _, err := other.Load(empty); err == nil || !strings.Contains(err.Error(), "no player") {
		t.Errorf("save without player: %v", err)
	}
}

func TestHomeOptions(t *testing.T) {
	var s bridge.Session
	opts := decode[[]sim.HomeOption](t, must(t)(s.HomeOptions()))
	var gb *sim.HomeOption
	for i := range opts {
		if opts[i].ISO2 == "GB" {
			gb = &opts[i]
		}
	}
	if len(opts) < 200 || gb == nil || gb.Hub == "" || !strings.HasPrefix(gb.HubCityKey, "city.") || gb.NameKey != "country.gb.name" || gb.StartCashCents <= 0 {
		t.Fatalf("%d options, GB = %+v", len(opts), gb)
	}
}
