package script_test

import (
	"flag"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/script"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

var update = flag.Bool("update", false, "rewrite scripts/*.golden from the current build")

// TestDeterministicScripts replays every embedded script and compares the state
// hash at the end of each day with its golden file. CI runs it on amd64, arm64
// and wasm (ADR-0006). Regenerate goldens only for intentional changes:
//
//	go test ./sim/script -run TestDeterministicScripts -update
func TestDeterministicScripts(t *testing.T) {
	all, err := script.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 6 {
		t.Fatalf("found %d scripts, want at least 6", len(all))
	}
	for _, e := range all {
		got, err := script.Run(e.Script)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != e.Script.Days {
			t.Fatalf("%s: %d day hashes, want %d", e.Script.Name, len(got), e.Script.Days)
		}
		if *update {
			name := goldenPath(t, e.Script.Name)
			if err := os.WriteFile(name, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		for day := range got {
			if day >= len(e.Golden) || got[day] != e.Golden[day] {
				t.Fatalf("%s: first divergence on day %d: got %s", e.Script.Name, day+1, got[day])
			}
		}
		if len(e.Golden) != len(got) {
			t.Fatalf("%s: golden has %d days, run has %d", e.Script.Name, len(e.Golden), len(got))
		}
	}
}

func goldenPath(t *testing.T, name string) string {
	t.Helper()
	entries, err := os.ReadDir("scripts")
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range entries {
		data, err := os.ReadFile("scripts/" + en.Name())
		if err == nil && strings.HasSuffix(en.Name(), ".json") && strings.Contains(string(data), `"name": "`+name+`"`) {
			return "scripts/" + strings.TrimSuffix(en.Name(), ".json") + ".golden"
		}
	}
	t.Fatalf("no script file for %q", name)
	return ""
}

func TestRunIsDeterministicAndSensitive(t *testing.T) {
	s, err := script.Parse([]byte(`{"name":"x","game":{"seed":1,"airlineName":"T","homeCountry":"GB","difficulty":"normal"},"days":2,"steps":[{"atTick":3,"command":{"type":"setSpeed","speed":4}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	a, err := script.Run(s)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := script.Run(s)
	if !reflect.DeepEqual(a, b) || len(a) != 2 {
		t.Fatalf("runs differ or wrong length: %v vs %v", a, b)
	}
	s.Steps[0].AtTick = 30 // same command a day later changes day 1's state
	c, _ := script.Run(s)
	if c[0] == a[0] {
		t.Error("moving a command to another day did not change day 1's hash")
	}
	if c[1] != a[1] {
		t.Error("speed is the same by the end of day 2, so the hash must match")
	}
}

func TestParseErrors(t *testing.T) {
	for _, bad := range []string{
		`not json`,
		`{"name":"x","seed":1,"days":0}`,
		`{"name":"x","seed":1,"days":-1}`,
		`{"name":"x","seed":1,"days":1,"steps":[{"atTick":5,"command":{}},{"atTick":4,"command":{}}]}`,
	} {
		if _, err := script.Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%s) succeeded", bad)
		}
	}
	if _, err := script.Parse([]byte(`{"name":"x","seed":1,"days":1,"steps":[{"atTick":4,"command":{}},{"atTick":4,"command":{}}]}`)); err != nil {
		t.Errorf("equal ticks must be allowed: %v", err)
	}
}

func TestParseSaveReloadSteps(t *testing.T) {
	for name, steps := range map[string]string{
		"neither":            `[{"atTick":1}]`,
		"both":               `[{"atTick":1,"command":{},"saveReload":true}]`,
		"save after command": `[{"atTick":1,"command":{}},{"atTick":1,"saveReload":true}]`,
	} {
		if _, err := script.Parse([]byte(`{"name":"x","days":1,"steps":` + steps + `}`)); err == nil {
			t.Errorf("%s: Parse succeeded", name)
		}
	}
	for name, steps := range map[string]string{
		"save then command": `[{"atTick":1,"saveReload":true},{"atTick":1,"command":{}}]`,
		"two saves":         `[{"atTick":1,"saveReload":true},{"atTick":1,"saveReload":true}]`,
		"later tick":        `[{"atTick":1,"command":{}},{"atTick":2,"saveReload":true}]`,
	} {
		if _, err := script.Parse([]byte(`{"name":"x","days":1,"steps":` + steps + `}`)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestSaveReloadChangesNothing is the M2 exit criterion in general form: saving
// and loading at the start of every day, or not at all, gives the same day
// hashes for every embedded script.
func TestSaveReloadChangesNothing(t *testing.T) {
	all, err := script.All()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		var plain, daily []script.Step
		next := 0
		for day := range e.Script.Days {
			daily = append(daily, script.Step{AtTick: int64(day) * 24, SaveReload: true})
			for next < len(e.Script.Steps) && e.Script.Steps[next].AtTick < int64(day+1)*24 {
				if st := e.Script.Steps[next]; !st.SaveReload {
					plain = append(plain, st)
					daily = append(daily, st)
				}
				next++
			}
		}
		want, err := script.Run(script.Script{Name: e.Script.Name, Game: e.Script.Game, Days: e.Script.Days, Steps: plain})
		if err != nil {
			t.Fatal(err)
		}
		got, err := script.Run(script.Script{Name: e.Script.Name, Game: e.Script.Game, Days: e.Script.Days, Steps: daily})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: daily save/reload changed the game", e.Script.Name)
		}
		if !reflect.DeepEqual(want, e.Golden) {
			t.Errorf("%s: the script without its saves differs from its golden file", e.Script.Name)
		}
	}
}

func TestRunRejectsUndecodableCommand(t *testing.T) {
	s, _ := script.Parse([]byte(`{"name":"x","game":{"seed":1,"airlineName":"T","homeCountry":"GB","difficulty":"normal"},"days":1,"steps":[{"atTick":0,"command":{"type":"nope"}}]}`))
	if _, err := script.Run(s); err == nil {
		t.Fatal("unknown command type did not fail the run")
	}
}

func TestRunRejectsInvalidGame(t *testing.T) {
	s, _ := script.Parse([]byte(`{"name":"x","game":{"seed":1,"airlineName":"","homeCountry":"GB","difficulty":"normal"},"days":1}`))
	if _, err := script.Run(s); err == nil || !strings.Contains(err.Error(), "new game") {
		t.Errorf("invalid game params: %v", err)
	}
}

func scenario(t *testing.T, name string) script.Result {
	t.Helper()
	all, err := script.All()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		if e.Script.Name == name {
			res, err := script.Play(e.Script)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Rejected) != 0 {
				t.Fatalf("%s: rejected commands %+v", name, res.Rejected)
			}
			return res
		}
	}
	t.Fatalf("no script %q", name)
	return script.Result{}
}

// M3 exit criterion: with the starter kit (home hub, one plane, starting cash),
// opening one domestic route makes a positive daily operating profit by day 3.
func TestFirstRouteProfit(t *testing.T) {
	st := scenario(t, "first_route_profit").Engine.State
	if tick, ok := st.Milestones["first_route"]; !ok || tick >= 2*24 {
		t.Errorf("first_route milestone %d %v, want day 0 or 1", tick, ok)
	}
	h := st.Player().History
	if len(h) < 4 {
		t.Fatalf("only %d days of history", len(h))
	}
	for _, d := range h[1:4] {
		if d.OperatingCents <= 0 || d.Flows["tickets"] <= 0 || d.Ops.Flights == 0 {
			t.Errorf("day %d: operating %d, flows %v, ops %+v", d.Day, d.OperatingCents, d.Flows, d.Ops)
		}
	}
	if last := h[len(h)-1]; last.CashCents <= h[1].CashCents {
		t.Errorf("cash fell from %d (day 1) to %d (day %d)", h[1].CashCents, last.CashCents, last.Day)
	}
}

// An airline that spends its cash on assets it doesn't use loses money every
// day, slides into overdraft once its home country turns idle, pays interest,
// and after liquidationDays in the red has its planes sold (M8.2).
func TestOverextendedAirline(t *testing.T) {
	st := scenario(t, "overextended").Engine.State
	p := st.Player()
	h := p.History
	negative := false
	for _, d := range h {
		negative = negative || d.CashCents < 0
	}
	if !negative {
		t.Fatal("cash never went negative")
	}
	var chain []string
	for _, n := range st.News {
		if n.Key == "finance.news.status_changed" {
			chain = append(chain, n.Params["status"])
		}
	}
	owned := 0 // the starter plane and the skylark bought on day 0
	for _, id := range state.SortedKeys(st.Planes) {
		if st.Planes[id].AirlineID == state.PlayerID {
			owned++
		}
	}
	if strings.Join(chain, ",") != "warning,liquidation,ok" || owned >= 2 {
		t.Errorf("status chain %v, %d planes left", chain, owned)
	}
	interest := false
	for i, d := range h[1:] {
		if d.OperatingCents >= 0 {
			t.Errorf("day %d: operating %d", d.Day, d.OperatingCents)
		}
		if d.NetWorthCents >= h[i].NetWorthCents {
			t.Errorf("day %d: net worth did not fall (%d → %d)", d.Day, h[i].NetWorthCents, d.NetWorthCents)
		}
		interest = interest || d.Flows["interest"] < 0
	}
	if !interest {
		t.Error("no overdraft interest was charged")
	}
}

// M7 exit criterion: a game with a mission completed, an investment decided
// and a delayed outcome revealed replays identically across save/reload.
func TestEventsAndMissions(t *testing.T) {
	s := scenario(t, "events_missions").Engine.State
	got := map[string]bool{}
	for _, n := range s.News {
		if n.Airline == state.PlayerID {
			got[n.Key+"/"+n.Params["mission"]+n.Params["event"]] = true
		}
	}
	if !got["missions.news.completed/fleet_growth"] {
		t.Errorf("fleet_growth not completed: %+v", s.News)
	}
	if !got["events.ad_campaign.outcome.hit/ad_campaign"] && !got["events.ad_campaign.outcome.flop/ad_campaign"] {
		t.Errorf("ad campaign not revealed: %+v", s.News)
	}
	if _, ok := s.Pending["e8"]; ok {
		t.Error("e8 still pending")
	}
	if _, ok := s.Missions["m4"]; ok {
		t.Error("m4 still on the board")
	}
}

// The tutorial golden plays every step in order: manual steps by "next",
// the others by doing what they ask (M8.4).
func TestTutorialScript(t *testing.T) {
	st := scenario(t, "tutorial").Engine.State
	tu := st.Tutorial
	if tu.Active || tu.Skipped || tu.DoneAt != 100 {
		t.Errorf("tutorial %+v, want finished at tick 100", tu)
	}
}

// statusChain lists the player's status news in order: the "to" of each
// change, and offer / restructured / bankrupt.
func statusChain(s *state.State) []string {
	var out []string
	for _, n := range s.News {
		if n.Airline != state.PlayerID {
			continue
		}
		switch n.Key {
		case "finance.news.status_changed":
			out = append(out, n.Params["status"])
		case "finance.news.restructure_offer":
			out = append(out, "offer")
		case "finance.news.restructured":
			out = append(out, "restructured")
		case "finance.news.bankrupt":
			out = append(out, "bankrupt")
		}
	}
	return out
}

// The full status chain (M8 exit): a loan spent on a country, missed
// instalments (distress), liquidation of the fleet, a restructuring offer
// left unanswered (accepted by default, across a save and reload), then
// trouble again with no restructuring left: bankruptcy.
func TestStatusChain(t *testing.T) {
	st := scenario(t, "status_chain").Engine.State
	want := "distress,liquidation,distress,liquidation,offer,restructured,warning,distress,liquidation,bankrupt"
	if got := strings.Join(statusChain(st), ","); got != want {
		t.Errorf("chain %s\nwant  %s", got, want)
	}
	p := st.Player()
	if p.Status != state.StatusBankrupt || p.RestructuringsLeft != 0 {
		t.Errorf("end: %s, %d restructurings left", p.Status, p.RestructuringsLeft)
	}
}

// Declining the restructuring offer ends the airline at once.
func TestRestructureDeclined(t *testing.T) {
	st := scenario(t, "restructure_decline").Engine.State
	if got := strings.Join(statusChain(st), ","); got != "distress,liquidation,distress,liquidation,offer,bankrupt" {
		t.Errorf("chain %s", got)
	}
	if p := st.Player(); p.Status != state.StatusBankrupt || p.RestructuringsLeft != 1 {
		t.Errorf("end: %s, %d restructurings left", p.Status, p.RestructuringsLeft)
	}
}
