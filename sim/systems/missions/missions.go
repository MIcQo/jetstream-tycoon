// Package missions runs the player's mission board (VISION: missions and
// contracts): every refreshDays the unaccepted offers are replaced by new
// missions picked from the templates, and at the end of every day each
// accepted mission is checked for its goal and its deadline.
package missions

import (
	"slices"
	"strconv"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/events"
	"github.com/MIcQo/jetstream-tycoon/sim/rng"
	"github.com/MIcQo/jetstream-tycoon/sim/rules"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// News keys for finished missions; params hold the template ID as mission.
const (
	KeyCompleted = "missions.news.completed"
	KeyFailed    = "missions.news.failed"
)

// System runs the board.
type System struct{}

// Name implements engine.System.
func (System) Name() string { return "missions" }

// OnDay refreshes the board when due.
func (System) OnDay(c *engine.TickCtx) {
	s, b := c.State, c.Data
	p := s.Airlines[state.PlayerID]
	if p == nil || s.Tick < s.BoardTick || len(b.Content.Missions) == 0 {
		return
	}
	bal := b.Content.Balance.Missions
	s.BoardTick = s.Tick + int64(bal.RefreshDays*state.TicksPerDay)
	for _, id := range state.SortedKeys(s.Missions) {
		if s.Missions[id].Status == state.MissionOffered {
			delete(s.Missions, id)
		}
	}
	if p.Status == state.StatusBankrupt {
		return
	}
	r := c.RNG()
	for range bal.Slots {
		m := Offer(s, b, state.PlayerID, r)
		if m == nil {
			break
		}
		m.ExpiresTick = s.BoardTick
		s.Missions[m.ID] = m
	}
}

// OnTick checks accepted missions on the last tick of each day.
func (System) OnTick(c *engine.TickCtx) {
	s, b := c.State, c.Data
	if (s.Tick+1)%state.TicksPerDay != 0 {
		return
	}
	for _, id := range state.SortedKeys(s.Missions) {
		m := s.Missions[id]
		if m.Status != state.MissionActive {
			continue
		}
		t := b.Content.Mission(m.TemplateID)
		if t == nil {
			delete(s.Missions, id)
			continue
		}
		env := rules.NewEnv(s, &b.Content, &b.World, state.PlayerID, m.Params)
		done, err := b.Rules.Check(t.Goal, env)
		switch {
		case err == nil && done:
			finish(s, b, m, env, t.Reward, KeyCompleted)
		case s.Tick+1 >= m.DeadlineTick:
			finish(s, b, m, env, t.Penalty, KeyFailed)
		}
	}
}

func finish(s *state.State, b *bundle.Bundle, m *state.Mission, env *rules.Env, acts []content.ActionSpec, key string) {
	delete(s.Missions, m.ID)
	_ = b.Rules.Apply(s, env, rules.Subject{Airline: state.PlayerID}, "mission:"+string(m.ID), nil, acts)
	params := map[string]string{"mission": m.TemplateID}
	for _, k := range state.SortedKeys(m.Params) {
		params[k] = m.Params[k]
	}
	events.AddNews(s, b, state.News{Tick: s.Tick, Airline: state.PlayerID, Key: key, Params: params})
}

// Offer picks a new mission for an airline: a template by weight among those
// not on the board whose requirements hold and whose params can be picked.
// It returns nil when none fits.
func Offer(s *state.State, b *bundle.Bundle, airline state.AirlineID, r *rng.Stream) *state.Mission {
	onBoard := map[string]bool{}
	for _, id := range state.SortedKeys(s.Missions) {
		onBoard[s.Missions[id].TemplateID] = true
	}
	env := rules.NewEnv(s, &b.Content, &b.World, airline, nil)
	var cands []*content.MissionTemplate
	for i := range b.Content.Missions {
		t := &b.Content.Missions[i]
		if ok, err := b.Rules.All(t.Requires, env); !onBoard[t.ID] && err == nil && ok {
			cands = append(cands, t)
		}
	}
	for len(cands) > 0 {
		total := 0.0
		for _, t := range cands {
			total += t.Weight
		}
		i, acc, x := len(cands)-1, 0.0, float64(r.Float64()*total)
		for j, t := range cands {
			acc += t.Weight
			if x < acc {
				i = j
				break
			}
		}
		if params, ok := Pick(s, b, airline, cands[i], r); ok {
			return &state.Mission{ID: s.NewID("m"), TemplateID: cands[i].ID, Params: params, Status: state.MissionOffered}
		}
		cands = slices.Delete(cands, i, i+1)
	}
	return nil
}

// Pick fills a template's params in order, one draw each over a sorted
// candidate list. It fails when a param has no candidate.
func Pick(s *state.State, b *bundle.Bundle, airline state.AirlineID, t *content.MissionTemplate, r *rng.Stream) (map[string]string, bool) {
	w := &b.World
	params := map[string]string{}
	network := map[string]bool{}
	var networkAPs []content.Airport
	for _, p := range events.Targets(s, w, airline, content.TargetAirport) {
		network[p["airport"]] = true
		if ap, ok := w.Airport(p["airport"]); ok {
			networkAPs = append(networkAPs, ap)
		}
	}
	for _, p := range t.Params {
		var cands []string
		switch p.Pick {
		case content.PickNetworkAirport:
			for _, ap := range networkAPs {
				cands = append(cands, ap.IATA)
			}
		case content.PickAirportNear:
			of, ok := w.Airport(params[p.Of])
			if !ok {
				return nil, false
			}
			for _, ap := range w.Airports {
				if km := econ.RouteKm(of, ap); !network[ap.IATA] && km >= p.MinKm && km <= p.MaxKm {
					cands = append(cands, ap.IATA)
				}
			}
		case content.PickCountryNear:
			for _, ap := range w.Airports {
				if econ.CountryOwner(s, ap.ISO2) != "" || slices.Contains(cands, ap.ISO2) {
					continue
				}
				for _, n := range networkAPs {
					if econ.RouteKm(n, ap) <= p.MaxKm {
						cands = append(cands, ap.ISO2)
						break
					}
				}
			}
			slices.Sort(cands)
		case content.PickRoute:
			routes := events.Targets(s, w, airline, content.TargetRoute)
			if len(routes) == 0 {
				return nil, false
			}
			rt := routes[r.Intn(len(routes))]
			params[p.Name], params["from"], params["to"] = rt["route"], rt["from"], rt["to"]
			continue
		case content.PickFormula:
			v, err := b.Rules.Value(p.Formula, rules.NewEnv(s, &b.Content, w, airline, params))
			if err != nil {
				return nil, false
			}
			params[p.Name] = strconv.FormatInt(detmath.RoundCents(v), 10)
			continue
		}
		if len(cands) == 0 {
			return nil, false
		}
		params[p.Name] = cands[r.Intn(len(cands))]
	}
	return params, true
}
