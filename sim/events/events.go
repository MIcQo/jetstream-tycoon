// Package events fires, resolves and reveals random events and investments
// (TECH_DESIGN §5, VISION: random events). The Events system and the
// resolveEvent command share it, so a choice works the same whoever makes it:
// the player, the expiry default or an AI airline (ADR-0020).
package events

import (
	"slices"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/rng"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Stream is the RNG stream name of event rolls.
const Stream = "events"

// Targets lists an airline's candidate targets of a kind as expression
// parameters, in a fixed order. TargetAirline gives one empty target.
func Targets(s *state.State, w *content.World, airline state.AirlineID, kind string) []map[string]string {
	if kind == content.TargetAirline {
		return []map[string]string{{}}
	}
	var out []map[string]string
	switch kind {
	case content.TargetRoute:
		for _, id := range state.SortedKeys(s.Routes) {
			if r := s.Routes[id]; r.AirlineID == airline {
				out = append(out, map[string]string{"route": string(id), "from": r.From, "to": r.To})
			}
		}
	case content.TargetPlane:
		for _, id := range state.SortedKeys(s.Planes) {
			if p := s.Planes[id]; p.AirlineID == airline {
				out = append(out, map[string]string{"plane": string(id), "model": p.ModelID})
			}
		}
	case content.TargetAirport, content.TargetCountry:
		var ends []string
		for _, id := range state.SortedKeys(s.Routes) {
			if r := s.Routes[id]; r.AirlineID == airline {
				ends = append(ends, r.From, r.To)
			}
		}
		if kind == content.TargetCountry {
			for i, iata := range ends {
				ap, _ := w.Airport(iata)
				ends[i] = ap.ISO2
			}
		}
		slices.Sort(ends)
		for _, v := range slices.Compact(ends) {
			if v != "" {
				out = append(out, map[string]string{kind: v})
			}
		}
	}
	return out
}

// Default is the choice taken on expiry and by AI airlines: the one marked
// default, else the last.
func Default(e *content.Event) *content.Choice {
	for i := range e.Choices {
		if e.Choices[i].Default {
			return &e.Choices[i]
		}
	}
	return &e.Choices[len(e.Choices)-1]
}

// Choice finds a choice of an event.
func Choice(e *content.Event, id string) *content.Choice {
	for i := range e.Choices {
		if e.Choices[i].ID == id {
			return &e.Choices[i]
		}
	}
	return nil
}

// Cost is what a choice costs the airline now: the cost formula, at least
// MinCostCents.
func Cost(s *state.State, b *bundle.Bundle, pe *state.PendingEvent, ch *content.Choice) (int64, error) {
	if ch.Cost == "" {
		return ch.MinCostCents, nil
	}
	v, err := b.Rules.Value(ch.Cost, rules.NewEnv(s, &b.Content, &b.World, pe.Airline, pe.Params))
	if err != nil {
		return 0, err
	}
	return max(int64(v), ch.MinCostCents), nil
}

// Fire starts an event for an airline. A decision for a human airline waits in
// State.Pending; everything else is decided at once with the default choice.
func Fire(s *state.State, b *bundle.Bundle, e *content.Event, airline state.AirlineID, params map[string]string) {
	a := s.Airlines[airline]
	if a.EventTicks == nil {
		a.EventTicks = map[string]int64{}
	}
	a.EventTicks[e.ID] = s.Tick
	pe := &state.PendingEvent{ID: s.NewID("e"), EventID: e.ID, Airline: airline, Params: params}
	if len(e.Choices) > 1 && a.Controller == state.ControllerHuman {
		pe.ExpiresTick = s.Tick + int64(e.ExpiresDays*state.TicksPerDay)
		s.Pending[pe.ID] = pe
		return
	}
	Choose(s, b, pe, Default(e).ID)
}

// Choose pays for a choice and reveals its outcome now, or keeps the event in
// State.Pending until RevealAfterDays have passed.
func Choose(s *state.State, b *bundle.Bundle, pe *state.PendingEvent, choiceID string) {
	e := b.Content.Event(pe.EventID)
	ch := Choice(e, choiceID)
	if cost, err := Cost(s, b, pe, ch); err == nil && cost != 0 {
		s.Airlines[pe.Airline].Book(state.CatEvents, -cost)
	}
	pe.Chosen = choiceID
	if ch.RevealAfterDays > 0 {
		pe.RevealTick = s.Tick + int64(ch.RevealAfterDays*state.TicksPerDay)
		s.Pending[pe.ID] = pe
		return
	}
	Reveal(s, b, pe)
}

// Reveal rolls the chosen outcome (its own stream: the event instance at this
// tick), applies it, adds it to the news and closes the event.
func Reveal(s *state.State, b *bundle.Bundle, pe *state.PendingEvent) {
	delete(s.Pending, pe.ID)
	e := b.Content.Event(pe.EventID)
	ch := Choice(e, pe.Chosen)
	if len(ch.Outcomes) == 0 {
		return
	}
	u := rng.For(s.Seed, Stream, s.Tick, string(pe.ID), "outcome").Float64()
	o := &ch.Outcomes[len(ch.Outcomes)-1]
	acc := 0.0
	for i := range ch.Outcomes {
		acc += ch.Outcomes[i].Chance
		if u < acc {
			o = &ch.Outcomes[i]
			break
		}
	}
	subj := rules.Subject{Airline: pe.Airline}
	if e.Target != content.TargetAirline {
		subj.Scope, subj.Target = e.Target, pe.Params[e.Target]
	}
	env := rules.NewEnv(s, &b.Content, &b.World, pe.Airline, pe.Params)
	// A failing formula skips that action; content checks make it rare.
	_ = b.Rules.Apply(s, env, subj, "event:"+string(pe.ID), o.Effects, o.Actions)

	params := map[string]string{"event": e.ID, "choice": ch.ID, "outcome": o.ID}
	for _, k := range state.SortedKeys(pe.Params) {
		params[k] = pe.Params[k]
	}
	AddNews(s, b, state.News{Tick: s.Tick, Airline: pe.Airline, Key: o.MessageKey, Params: params})
}

// AddNews appends to the news feed, keeping the newest events.newsKept.
func AddNews(s *state.State, b *bundle.Bundle, n state.News) {
	s.News = append(s.News, n)
	if keep := b.Content.Balance.Events.NewsKept; len(s.News) > keep {
		s.News = slices.Clone(s.News[len(s.News)-keep:])
	}
}
