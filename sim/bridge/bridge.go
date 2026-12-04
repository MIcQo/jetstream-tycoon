// Package bridge implements the simulation API that sim.wasm exposes to the Web
// Worker as `globalThis.jetstreamSim` (TECH_DESIGN §3). Requests and responses
// are JSON strings; cmd/simwasm only wires these methods to syscall/js.
//
// Advance returns a small JSON summary (view, notifications, reports). Entity
// state travels as MessagePack: Snapshot for a full view, Delta for the changes
// since the previous one, with tombstones (delta.go).
package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/MIcQo/jetstream-tycoon/sim"
	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/save"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// View is the UI state view.
type View struct {
	Tick           int64  `json:"tick"`
	Day            int64  `json:"day"`
	Speed          int    `json:"speed"`
	CashCents      int64  `json:"cashCents"`
	AirlineName    string `json:"airlineName"`
	HomeCountry    string `json:"homeCountry"`
	ContentVersion string `json:"contentVersion"`
	SchemaVersion  int    `json:"schemaVersion"` // save schema of the running game (state.SchemaVersion)
}

// AdvanceResult is the response of Advance.
type AdvanceResult struct {
	View          View                  `json:"view"`
	Notifications []engine.Notification `json:"notifications"`
	Rejected      []engine.Rejection    `json:"rejected"`
	// Reports are problems the simulation recovered from since the last Advance
	// (for example a non-finite formula result clamped in a release build). The UI
	// forwards them to Sentry; they never affect the game state.
	Reports []Report `json:"reports"`
}

// Report describes a recovered problem for error reporting.
type Report struct {
	Kind    string `json:"kind"`    // "nonFinite"
	Context string `json:"context"` // where it happened, e.g. the formula name
	Detail  string `json:"detail"`  // value or message
	Tick    int64  `json:"tick"`
}

// maxReports bounds the pending reports so a broken formula can't grow memory
// without limit between two Advance calls.
const maxReports = 50

// CommandResult is the response of Command.
type CommandResult struct {
	OK       bool   `json:"ok"`
	ErrorKey string `json:"errorKey,omitempty"`
}

// ErrNotStarted is reported when Advance or Command runs before NewGame.
var ErrNotStarted = &command.Error{Key: "errors.sim.not_started"}

// Session holds one running game.
type Session struct {
	engine         *engine.Engine
	reports        []Report
	contentVersion string
	tracker        Tracker
}

// ReportNonFinite records a NaN/±Inf that detmath.Finite clamped (release builds).
// It is wired to detmath.NonFiniteHook by cmd/simwasm.
func (s *Session) ReportNonFinite(context string, x float64) {
	if len(s.reports) >= maxReports {
		return
	}
	var tick int64
	if s.engine != nil {
		tick = s.engine.State.Tick
	}
	s.reports = append(s.reports, Report{Kind: "nonFinite", Context: context, Detail: fmt.Sprint(x), Tick: tick})
}

// HomeOptions lists the countries a new game can start in, with their hub and
// starting cash (sim.HomeOption), as JSON. It needs no running game.
func (s *Session) HomeOptions() (string, error) {
	b, err := bundle.Load()
	if err != nil {
		return "", err
	}
	return marshal(sim.HomeOptions(&b))
}

// NewGame starts a new game from sim.NewGameParams JSON
// (`{"seed", "airlineName", "homeCountry", "difficulty"}`) and returns the initial
// view. Invalid choices fail with an i18n error key (e.g. errors.newgame.home_country).
func (s *Session) NewGame(requestJSON string) (string, error) {
	var req sim.NewGameParams
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return "", fmt.Errorf("newGame request: %w", err)
	}
	b, err := bundle.Load()
	if err != nil {
		return "", err
	}
	e, err := sim.NewGame(req, &b)
	if err != nil {
		return "", err
	}
	s.contentVersion = b.ContentVersion
	s.engine = e
	s.tracker = Tracker{}
	return marshal(s.view())
}

// Snapshot returns the full UI state view as MessagePack and resets the delta
// baseline. The Worker sends it as `init`, also when the UI detects a gap.
func (s *Session) Snapshot() ([]byte, error) {
	if s.engine == nil {
		return nil, ErrNotStarted
	}
	return s.tracker.Snapshot(s.engine.State)
}

// Delta returns the entities changed since the previous Snapshot or Delta, as
// MessagePack. The Worker calls it once per UI pulse (about 4 per second).
func (s *Session) Delta() ([]byte, error) {
	if s.engine == nil {
		return nil, ErrNotStarted
	}
	return s.tracker.Next(s.engine.State)
}

// Save encodes the running game (sim/save: gzip MessagePack).
func (s *Session) Save() ([]byte, error) {
	if s.engine == nil {
		return nil, ErrNotStarted
	}
	return save.Encode(s.engine.State, s.contentVersion)
}

// Load replaces the running game with a decoded save (migrated to the current
// schema) and returns its view. On error the current game is kept.
func (s *Session) Load(data []byte) (string, error) {
	st, _, err := save.Decode(data)
	if err != nil {
		return "", err
	}
	b, err := bundle.Load()
	if err != nil {
		return "", err
	}
	if st.Player() == nil {
		return "", fmt.Errorf("load: save has no player airline")
	}
	s.contentVersion = b.ContentVersion
	s.engine = engine.New(st, &b, sim.Systems()...)
	s.reports = nil
	s.tracker = Tracker{}
	return marshal(s.view())
}

// Advance applies queued commands and runs ticks.
func (s *Session) Advance(ticks int) (string, error) {
	if s.engine == nil {
		return "", ErrNotStarted
	}
	if ticks < 0 {
		return "", fmt.Errorf("advance: negative tick count %d", ticks)
	}
	out := s.engine.Advance(ticks)
	res := AdvanceResult{View: s.view(), Notifications: out.Notifications, Rejected: out.Rejected}
	if res.Notifications == nil {
		res.Notifications = []engine.Notification{}
	}
	if res.Rejected == nil {
		res.Rejected = []engine.Rejection{}
	}
	res.Reports = s.reports
	if res.Reports == nil {
		res.Reports = []Report{}
	}
	s.reports = nil
	return marshal(res)
}

// Command validates a command against the current state and queues it for the
// next tick boundary. It is validated again when applied (ADR-0020).
func (s *Session) Command(commandJSON string) string {
	if s.engine == nil {
		return mustMarshal(CommandResult{ErrorKey: ErrNotStarted.Key})
	}
	c, err := command.Decode([]byte(commandJSON))
	if err == nil {
		err = c.Validate(s.engine.CommandCtx(state.PlayerID))
	}
	if err != nil {
		return mustMarshal(CommandResult{ErrorKey: errorKey(err)})
	}
	s.engine.Enqueue(c)
	return mustMarshal(CommandResult{OK: true})
}

func (s *Session) view() View {
	st := s.engine.State
	p := st.Player()
	return View{
		Tick: st.Tick, Day: st.Day(), Speed: st.Speed, CashCents: p.CashCents,
		AirlineName: p.Name, HomeCountry: p.Home, ContentVersion: s.contentVersion, SchemaVersion: st.Version,
	}
}

// Guard runs a bridge call and always returns a JSON string: the call's result, or
// `{"error": "..."}` if it returned an error or panicked. A panic must never cross
// into JavaScript, because it would stop the Go runtime for the rest of the session.
func Guard(call func() (string, error)) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = errorJSON(fmt.Sprintf("panic: %v\n%s", r, truncate(debug.Stack(), maxStackBytes)))
		}
	}()
	res, err := call()
	if err != nil {
		return errorJSON(err.Error())
	}
	return res
}

// GuardBytes is Guard for calls that return bytes: it returns the bytes, or
// errJSON (`{"error": "..."}`) if the call failed or panicked.
func GuardBytes(call func() ([]byte, error)) (data []byte, errJSON string) {
	errJSON = Guard(func() (string, error) {
		var err error
		data, err = call()
		return "", err
	})
	if errJSON != "" {
		data = nil
	}
	return data, errJSON
}

// maxStackBytes keeps panic reports small enough for Sentry and postMessage.
const maxStackBytes = 4096

func truncate(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}

func errorJSON(msg string) string {
	b, _ := json.Marshal(struct {
		Error string `json:"error"`
	}{msg}) // a struct of one string always marshals
	return string(b)
}

func errorKey(err error) string {
	var ce *command.Error
	if errors.As(err, &ce) {
		return ce.Key
	}
	return "errors.cmd.unknown"
}

func marshal(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func mustMarshal(v CommandResult) string {
	s, _ := marshal(v) // CommandResult always marshals
	return s
}
