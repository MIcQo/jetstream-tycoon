package rules

import (
	"errors"
	"fmt"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/detmath"
	"github.com/MIcQo/jetstream-tycoon/sim/effects"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Subject is who and what an outcome applies to.
type Subject struct {
	Airline state.AirlineID
	Scope   string // the target's modifier scope (country, airport, route, plane), "" without a target
	Target  string // the target's ID in that scope
}

// ScopeTarget is the EffectSpec scope for the event's target.
const ScopeTarget = "target"

// Apply adds an outcome's modifiers (source names them; the same-source rule
// keeps one per stat and target) and performs its actions.
func (p *Programs) Apply(s *state.State, env *Env, subj Subject, source string, effs []content.EffectSpec, acts []content.ActionSpec) error {
	var errs []error
	for _, e := range effs {
		m := state.Modifier{Source: source, Stat: e.Stat, Op: e.Op, Value: e.Value}
		switch e.Scope {
		case ScopeTarget:
			m.Scope, m.Target = subj.Scope, subj.Target
		case effects.ScopeAirline:
			m.Scope, m.Target = effects.ScopeAirline, string(subj.Airline)
		default:
			m.Scope = e.Scope
		}
		if e.Days > 0 {
			m.ExpiresTick = s.Tick + int64(e.Days*state.TicksPerDay)
		}
		errs = append(errs, effects.Add(s, m))
	}
	for _, a := range acts {
		v, err := p.Value(a.Formula, env)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		act := effects.Action{Kind: a.Action, Airline: subj.Airline, Value: v}
		if a.Action == effects.ActionCash {
			act.Cents = detmath.RoundCents(v)
		}
		if a.Action == effects.ActionCondition {
			act.Plane = state.ID(subj.Target)
		}
		errs = append(errs, effects.ApplyAction(s, act))
	}
	return errors.Join(errs...)
}

// Validate checks what sim/content can't: every expression compiles, and
// effects and actions name known scopes, stats, ops and action kinds.
func Validate(c *content.Content) (*Programs, error) {
	bools, nums := c.Expressions()
	progs, err := NewPrograms(bools, nums)
	errs := []error{err}
	for _, e := range c.Events {
		for _, ch := range e.Choices {
			for _, o := range ch.Outcomes {
				for _, ef := range o.Effects {
					switch ef.Scope {
					case ScopeTarget, effects.ScopeAirline, effects.ScopeGlobal:
					default:
						errs = append(errs, fmt.Errorf("events %s.%s.%s: scope %q", e.ID, ch.ID, o.ID, ef.Scope))
					}
					if _, ok := effects.Stats[ef.Stat]; !ok {
						errs = append(errs, fmt.Errorf("events %s.%s.%s: stat %q", e.ID, ch.ID, o.ID, ef.Stat))
					}
					switch ef.Op {
					case effects.OpAdd, effects.OpMul, effects.OpSet:
					default:
						errs = append(errs, fmt.Errorf("events %s.%s.%s: op %q", e.ID, ch.ID, o.ID, ef.Op))
					}
				}
				for _, a := range o.Actions {
					switch a.Action {
					case effects.ActionCash, effects.ActionReputation, effects.ActionCondition:
					default:
						errs = append(errs, fmt.Errorf("events %s.%s.%s: action %q", e.ID, ch.ID, o.ID, a.Action))
					}
				}
			}
		}
	}
	return progs, errors.Join(errs...)
}
