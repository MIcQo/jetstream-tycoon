package command

import (
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Mission command errors.
var (
	ErrNoMission    = newError("errors.cmd.no_mission")
	ErrMissionLimit = newError("errors.cmd.mission_limit")
)

// AcceptMission takes a mission from the board (M7). Its deadline starts now.
type AcceptMission struct {
	Mission state.ID `json:"mission"`
}

// Type implements Command.
func (AcceptMission) Type() string { return "acceptMission" }

// Validate implements Command.
func (x AcceptMission) Validate(c *Ctx) error {
	if _, err := active(c); err != nil {
		return err
	}
	if c.Airline != state.PlayerID {
		return ErrNotPlayerAction
	}
	m, ok := c.State.Missions[x.Mission]
	if !ok || m.Status != state.MissionOffered || c.Data.Content.Mission(m.TemplateID) == nil {
		return ErrNoMission
	}
	n := 0
	for _, id := range state.SortedKeys(c.State.Missions) {
		if c.State.Missions[id].Status == state.MissionActive {
			n++
		}
	}
	if n >= c.Data.Content.Balance.Missions.MaxActive {
		return ErrMissionLimit
	}
	return nil
}

// Apply implements Command.
func (x AcceptMission) Apply(c *Ctx) {
	m := c.State.Missions[x.Mission]
	m.Status = state.MissionActive
	m.ExpiresTick = 0
	m.DeadlineTick = c.State.Tick + int64(c.Data.Content.Mission(m.TemplateID).DeadlineDays*state.TicksPerDay)
}
