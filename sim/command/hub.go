package command

import (
	"slices"

	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Hub command errors.
var (
	ErrHubLevel   = newError("errors.cmd.hub_level")
	ErrAlreadyHub = newError("errors.cmd.already_hub")
	ErrHubLimit   = newError("errors.cmd.hub_limit")
	ErrNotHub     = newError("errors.cmd.not_hub")
	ErrLastHub    = newError("errors.cmd.last_hub")
)

// DesignateHub makes an active airport in an owned country at level ≥
// hubs.minLevel one of the airline's hubs, where connecting passengers change
// planes (M6). An airline has at most hubs.maxHubs hubs.
type DesignateHub struct {
	Airport string `json:"airport"` // IATA
}

// Type implements Command.
func (DesignateHub) Type() string { return "designateHub" }

// Validate implements Command.
func (x DesignateHub) Validate(c *Ctx) error {
	a, ap, err := ownedAirport(c, x.Airport)
	if err != nil {
		return err
	}
	if !econ.AirportActive(c.State, x.Airport) {
		return ErrAirportInactive
	}
	if slices.Contains(a.Hubs, x.Airport) {
		return ErrAlreadyHub
	}
	h := c.Data.Content.Balance.Hubs
	if econ.AirportLevel(c.State, ap) < h.MinLevel {
		return ErrHubLevel
	}
	if len(a.Hubs) >= h.MaxHubs {
		return ErrHubLimit
	}
	return afford(a, h.DesignateCents)
}

// Apply implements Command.
func (x DesignateHub) Apply(c *Ctx) {
	a := c.Actor()
	a.Book(state.CatInvest, -c.Data.Content.Balance.Hubs.DesignateCents)
	a.Hubs = append(a.Hubs, x.Airport)
	slices.Sort(a.Hubs)
}

// RemoveHub ends an airport's hub role. The last hub can't be removed.
type RemoveHub struct {
	Airport string `json:"airport"` // IATA
}

// Type implements Command.
func (RemoveHub) Type() string { return "removeHub" }

// Validate implements Command.
func (x RemoveHub) Validate(c *Ctx) error {
	a, err := active(c)
	if err != nil {
		return err
	}
	if !slices.Contains(a.Hubs, x.Airport) {
		return ErrNotHub
	}
	if len(a.Hubs) == 1 {
		return ErrLastHub
	}
	return nil
}

// Apply implements Command.
func (x RemoveHub) Apply(c *Ctx) {
	a := c.Actor()
	a.Hubs = slices.DeleteFunc(a.Hubs, func(h string) bool { return h == x.Airport })
}
