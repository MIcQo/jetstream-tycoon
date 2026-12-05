package status_test

import (
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/status"
)

// setup: one airline of the given controller with two planes and the given cash.
func setup(t *testing.T, ctl string, cash int64) (*engine.Engine, *state.Airline) {
	t.Helper()
	b, err := bundle.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := state.New(7)
	a := &state.Airline{ID: state.PlayerID, Controller: ctl, CashCents: cash, Status: state.StatusOK, Reputation: 50,
		RestructuringsLeft: b.Content.Balance.Finance.Restructurings}
	s.Airlines[a.ID] = a
	for _, id := range []state.ID{"p1", "p2"} {
		s.Planes[id] = &state.Plane{ID: id, AirlineID: a.ID, ModelID: b.Content.Planes[0].ID, Level: 1, Condition: 1, DepFactor: 1}
	}
	return engine.New(s, &b, status.System{}), a
}

// day runs to the next day start.
func day(e *engine.Engine) { e.Advance(24) }

func chain(s *state.State) (out []string) {
	for _, n := range s.News {
		switch n.Key {
		case status.KeyChanged:
			out = append(out, n.Params["status"])
		case status.KeyOffer:
			out = append(out, "offer")
		case status.KeyRestructured:
			out = append(out, "restructured")
		case status.KeyBankrupt:
			out = append(out, "bankrupt")
		}
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWarningAndDistress(t *testing.T) {
	e, a := setup(t, state.ControllerHuman, -1)
	day(e)
	if a.Status != state.StatusWarning || a.NegativeDays != 1 {
		t.Fatalf("status %s, %d days", a.Status, a.NegativeDays)
	}
	a.MissedTicks = []int64{e.State.Tick}
	day(e)
	if a.Status != state.StatusDistress {
		t.Fatalf("missed payment: %s", a.Status)
	}
	a.CashCents = 10 // distress lasts distressDays after the miss, cash or not
	day(e)
	if a.Status != state.StatusDistress || a.NegativeDays != 0 {
		t.Fatalf("still distress: %s %d", a.Status, a.NegativeDays)
	}
	e.Advance(e.Data.Content.Balance.Finance.DistressDays * 24)
	if a.Status != state.StatusOK {
		t.Fatalf("recovered: %s", a.Status)
	}
	if got := chain(e.State); !eq(got, []string{"warning", "distress", "ok"}) {
		t.Errorf("chain %v", got)
	}
	if (status.System{}).Name() != "status" {
		t.Error("name")
	}
}

func TestLiquidationRecovers(t *testing.T) {
	e, a := setup(t, state.ControllerHuman, -1)
	f := e.Data.Content.Balance.Finance
	e.Advance((f.LiquidationDays - 1) * 24)
	if a.Status != state.StatusWarning || len(e.State.Planes) != 2 {
		t.Fatalf("before liquidation: %s, %d planes", a.Status, len(e.State.Planes))
	}
	day(e)
	if a.Status != state.StatusOK || a.CashCents < 0 || len(e.State.Planes) != 1 || a.NegativeDays != 0 {
		t.Fatalf("one plane covers it: %s cash %d planes %d", a.Status, a.CashCents, len(e.State.Planes))
	}
	if got := chain(e.State); !eq(got, []string{"warning", "liquidation", "ok"}) {
		t.Errorf("chain %v", got)
	}
}

func TestLiquidationWithMissedPaymentIsDistress(t *testing.T) {
	e, a := setup(t, state.ControllerHuman, -1)
	a.Status, a.NegativeDays = state.StatusLiquidation, 1
	a.MissedTicks = []int64{0}
	day(e)
	if a.Status != state.StatusDistress {
		t.Errorf("status %s", a.Status)
	}
}

func TestHumanOfferAutoAccepted(t *testing.T) {
	e, a := setup(t, state.ControllerHuman, -(1 << 50))
	f := e.Data.Content.Balance.Finance
	e.Advance(f.LiquidationDays * 24)
	if a.Status != state.StatusRestructure || len(e.State.Planes) != 0 || a.RestructureTick != e.State.Tick+int64(f.RestructureOfferDays*24) {
		t.Fatalf("offer: %s planes %d tick %d", a.Status, len(e.State.Planes), a.RestructureTick)
	}
	e.Advance((f.RestructureOfferDays - 1) * 24)
	if a.Status != state.StatusRestructure {
		t.Fatal("taken early")
	}
	day(e)
	if a.Status != state.StatusOK || a.CashCents != 0 || a.RestructuringsLeft != f.Restructurings-1 || len(e.State.Loans) != 1 {
		t.Fatalf("restructured: %s cash %d left %d loans %d", a.Status, a.CashCents, a.RestructuringsLeft, len(e.State.Loans))
	}
	if got := chain(e.State); !eq(got, []string{"warning", "liquidation", "offer", "restructured"}) {
		t.Errorf("chain %v", got)
	}
}

func TestAIRestructuresAtOnce(t *testing.T) {
	e, a := setup(t, state.ControllerAI, -(1 << 50))
	e.Advance(e.Data.Content.Balance.Finance.LiquidationDays * 24)
	if a.Status != state.StatusOK || a.RestructuringsLeft != 0 {
		t.Fatalf("AI: %s, %d left", a.Status, a.RestructuringsLeft)
	}
	if got := chain(e.State); !eq(got, []string{"warning", "liquidation", "restructured"}) {
		t.Errorf("chain %v", got)
	}
}

func TestBankruptWithoutRestructurings(t *testing.T) {
	e, a := setup(t, state.ControllerHuman, -(1 << 50))
	a.RestructuringsLeft = 0
	e.Advance(e.Data.Content.Balance.Finance.LiquidationDays * 24)
	if a.Status != state.StatusBankrupt {
		t.Fatalf("status %s", a.Status)
	}
	a.CashCents = 1 << 40
	e.Advance(5 * 24)
	if a.Status != state.StatusBankrupt {
		t.Error("bankruptcy is final")
	}
	if got := chain(e.State); !eq(got, []string{"warning", "liquidation", "bankrupt"}) {
		t.Errorf("chain %v", got)
	}
}
