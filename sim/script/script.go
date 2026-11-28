// Package script runs scripted games for determinism checks (TECH_DESIGN §15):
// a seed, a number of days and timed commands, producing one state hash per day.
// A step can also save the game and load it back, so the scripts check that a
// save round trip doesn't change the game.
// The same embedded scripts run natively (amd64, arm64) and compiled to wasm.
package script

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/MIcQo/jetstream-tycoon/sim"
	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/save"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

//go:embed scripts/*.json scripts/*.golden
var files embed.FS

// Step queues a command just before the given tick runs, or, with SaveReload,
// encodes the game as a save and continues from the decoded save instead.
type Step struct {
	AtTick     int64           `json:"atTick"`
	Command    json.RawMessage `json:"command,omitempty"`
	SaveReload bool            `json:"saveReload,omitempty"`
}

// Script is a scripted game.
type Script struct {
	Name  string            `json:"name"`
	Game  sim.NewGameParams `json:"game"`
	Days  int               `json:"days"`
	Steps []Step            `json:"steps"`
}

// Parse decodes a script and checks that steps are in tick order.
func Parse(data []byte) (Script, error) {
	var s Script
	if err := json.Unmarshal(data, &s); err != nil {
		return Script{}, fmt.Errorf("parse script: %w", err)
	}
	if s.Days <= 0 {
		return Script{}, fmt.Errorf("script %q: days must be positive", s.Name)
	}
	for i, st := range s.Steps {
		if st.SaveReload == (len(st.Command) > 0) {
			return Script{}, fmt.Errorf("script %q: step %d needs exactly one of command and saveReload", s.Name, i)
		}
		if i == 0 {
			continue
		}
		prev := s.Steps[i-1]
		if st.AtTick < prev.AtTick {
			return Script{}, fmt.Errorf("script %q: steps out of tick order at step %d", s.Name, i)
		}
		// A save holds the state, not the command queue: a command queued just
		// before a save at the same tick would be lost.
		if st.SaveReload && !prev.SaveReload && st.AtTick == prev.AtTick {
			return Script{}, fmt.Errorf("script %q: step %d saves after a command at the same tick", s.Name, i)
		}
	}
	return s, nil
}

// Run plays the script with the embedded content and returns the state hash at
// the end of every day.
func Run(s Script) ([]string, error) {
	res, err := Play(s)
	return res.Hashes, err
}

// Result is the outcome of Play.
type Result struct {
	Engine   *engine.Engine     // the game at the end, for checking a scenario's outcome
	Hashes   []string           // state hash at the end of every day
	Rejected []engine.Rejection // commands that failed validation
}

// Play is Run that also returns the final game and the rejected commands, so
// tests can check what a scenario achieved (for example its profit).
func Play(s Script) (Result, error) {
	var res Result
	data, err := bundle.Load()
	if err != nil {
		return res, err
	}
	e, err := sim.NewGame(s.Game, &data)
	if err != nil {
		return res, fmt.Errorf("script %q: new game: %w", s.Name, err)
	}
	res.Hashes = make([]string, 0, s.Days)
	next := 0
	for tick := int64(0); tick < int64(s.Days)*state.TicksPerDay; tick++ {
		for next < len(s.Steps) && s.Steps[next].AtTick == tick {
			if s.Steps[next].SaveReload {
				if e, err = reload(e, &data); err != nil {
					return res, fmt.Errorf("script %q step %d: %w", s.Name, next, err)
				}
				next++
				continue
			}
			c, err := command.Decode(s.Steps[next].Command)
			if err != nil {
				return res, fmt.Errorf("script %q step %d: %w", s.Name, next, err)
			}
			e.Enqueue(c)
			next++
		}
		out := e.Advance(1)
		res.Rejected = append(res.Rejected, out.Rejected...)
		if e.State.Tick%state.TicksPerDay == 0 {
			res.Hashes = append(res.Hashes, e.State.Hash())
		}
	}
	res.Engine = e
	return res, nil
}

// reload saves the running game and returns a new engine on the decoded save,
// as the app does when it is reopened.
func reload(e *engine.Engine, data *bundle.Bundle) (*engine.Engine, error) {
	b, err := save.Encode(e.State, data.ContentVersion)
	if err != nil {
		return nil, err
	}
	st, _, err := save.Decode(b)
	if err != nil {
		return nil, err
	}
	return engine.New(st, data, sim.Systems()...), nil
}

// Embedded is a script shipped with the binary, with its golden day hashes.
type Embedded struct {
	Script Script
	Golden []string
}

// All returns the embedded scripts sorted by file name.
func All() ([]Embedded, error) {
	names, err := files.ReadDir("scripts")
	if err != nil {
		return nil, err
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name() < names[j].Name() })
	var out []Embedded
	for _, n := range names {
		if path.Ext(n.Name()) != ".json" {
			continue
		}
		data, err := files.ReadFile("scripts/" + n.Name())
		if err != nil {
			return nil, err
		}
		s, err := Parse(data)
		if err != nil {
			return nil, err
		}
		golden, err := files.ReadFile("scripts/" + strings.TrimSuffix(n.Name(), ".json") + ".golden")
		if err != nil {
			return nil, fmt.Errorf("script %q has no golden file: %w", s.Name, err)
		}
		out = append(out, Embedded{Script: s, Golden: strings.Fields(string(golden))})
	}
	return out, nil
}
