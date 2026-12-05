package command_test

import (
	"errors"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestAnswerRestructuring(t *testing.T) {
	s, b := world(t)
	p := s.Player()
	if err := run(s, b, "A9", command.AnswerRestructuring{Accept: true}); !errors.Is(err, command.ErrNoAirline) {
		t.Errorf("unknown airline: %v", err)
	}
	if err := run(s, b, state.PlayerID, command.AnswerRestructuring{Accept: true}); !errors.Is(err, command.ErrNoRestructureOffer) {
		t.Errorf("no offer: %v", err)
	}

	p.Status, p.RestructureTick, p.RestructuringsLeft, p.CashCents = state.StatusRestructure, 500, 1, -100
	if err := run(s, b, state.PlayerID, command.AnswerRestructuring{Accept: true}); err != nil {
		t.Fatal(err)
	}
	if p.Status != state.StatusOK || p.RestructuringsLeft != 0 || p.CashCents < 0 || p.RestructureTick != 0 || s.News[len(s.News)-1].Key != "finance.news.restructured" {
		t.Errorf("accepted: %+v", p)
	}

	p.Status, p.RestructureTick = state.StatusRestructure, 500
	if err := run(s, b, state.PlayerID, command.AnswerRestructuring{}); err != nil {
		t.Fatal(err)
	}
	if p.Status != state.StatusBankrupt || p.RestructureTick != 0 || s.News[len(s.News)-1].Key != "finance.news.bankrupt" {
		t.Errorf("declined: %s %d", p.Status, p.RestructureTick)
	}
	if (command.AnswerRestructuring{}).Type() != "answerRestructuring" {
		t.Error("type")
	}
	c, err := command.Decode([]byte(`{"type":"answerRestructuring","accept":true}`))
	if err != nil || c != (command.AnswerRestructuring{Accept: true}) {
		t.Errorf("decode: %v %v", c, err)
	}
}
