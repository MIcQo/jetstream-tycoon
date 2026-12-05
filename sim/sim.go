// Package sim wires the deterministic game simulation together (ADR-0002, ADR-0006).
package sim

import (
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/aging"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/competition"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/demand"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/economy"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/events"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/flights"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/fuel"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/leases"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/loans"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/milestones"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/missions"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/modifiers"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/season"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/status"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/tutorial"
	"github.com/MIcQo/jetstream-tycoon/sim/systems/usedmarket"
)

// Systems returns the registered systems in their fixed execution order
// (TECH_DESIGN §3). The order is part of the game rules: changing it changes results.
func Systems() []engine.System {
	return []engine.System{
		modifiers.System{},   // first: prune expired modifiers
		season.System{},      // today's season and holiday demand modifiers, before demand
		fuel.System{},        // daily fuel price, before anything that pays for fuel
		competition.System{}, // background carriers: seeded with new markets, daily fares and size
		demand.System{},      // day start: market shares and today's passenger pools
		flights.System{},     // every tick: land, then depart with all accounting
		aging.System{},       // day start: planes a day older and depreciated
		usedmarket.System{},  // weekly: a new list of second-hand planes
		economy.System{},     // day start: close yesterday, reputation drift, today's upkeep
		leases.System{},      // after the day's income: renew or end landing rights
		loans.System{},       // weekly instalments, then credit scores
		status.System{},      // OK → warning → distress → liquidation → restructuring → bankrupt
		events.System{},      // day start: settle due events, maybe fire new ones
		missions.System{},    // board refresh at day start; goals checked at day end
		tutorial.System{},    // the current step's completeWhen, every tick
		milestones.System{},  // achievements checked at day end
	}
}
