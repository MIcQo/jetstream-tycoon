package command

import "github.com/MIcQo/jetstream-tycoon/sim/state"

// Tutorial actions.
const (
	TutorialNext    = "next"    // finish a step that waits for the player
	TutorialSkip    = "skip"    // end the tutorial
	TutorialRestart = "restart" // start again from the first step
)

// Errors of the tutorial command.
var (
	ErrTutorialAction = newError("errors.cmd.tutorial_action")
	ErrNoTutorial     = newError("errors.cmd.no_tutorial")
	ErrTutorialStep   = newError("errors.cmd.tutorial_step")
)

// Tutorial moves the player's tutorial (M8.4): next (only on a step without
// a completeWhen condition), skip, or restart (allowed at any time).
type Tutorial struct {
	Action string `json:"action"`
}

// Type implements Command.
func (Tutorial) Type() string { return "tutorial" }

// Validate implements Command.
func (x Tutorial) Validate(c *Ctx) error {
	if c.Actor() == nil {
		return ErrNoAirline
	}
	t, steps := c.State.Tutorial, c.Data.Content.Tutorial
	switch x.Action {
	case TutorialRestart:
		if c.Airline != state.PlayerID || len(steps) == 0 {
			return ErrNoTutorial
		}
		return nil
	case TutorialNext, TutorialSkip:
	default:
		return ErrTutorialAction
	}
	if c.Airline != state.PlayerID || !t.Active {
		return ErrNoTutorial
	}
	if x.Action == TutorialNext && t.Step < len(steps) && steps[t.Step].CompleteWhen != "" {
		return ErrTutorialStep
	}
	return nil
}

// Apply implements Command.
func (x Tutorial) Apply(c *Ctx) {
	t := &c.State.Tutorial
	switch x.Action {
	case TutorialRestart:
		*t = state.Tutorial{Active: true}
	case TutorialSkip:
		t.Finish(true, c.State.Tick)
	case TutorialNext:
		t.Next(len(c.Data.Content.Tutorial), c.State.Tick)
	}
}
