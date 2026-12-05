---
name: add-mission-template
description: Add a mission/contract template (goal, deadline, reward, penalty) for the mission board.
---

# Add a mission template

1. Create `content/missions/<id>.yaml` (schema in `sim/content/missions.go`):
```yaml
id: connect_city
weight: 4
requires: ["airline.routes >= 1"]
params:                         # picked in order when the mission is offered
  - {name: from, pick: network_airport}
  - {name: to, pick: airport_near, of: from, minKm: 300, maxKm: 2500}
  - {name: target, pick: formula, formula: "airline.revenue30d * 1.25"}   # read as nums.target
goal: "hasRoute(params.from, params.to)"    # checked at the end of every day
deadlineDays: 30
reward:  [{action: cash, formula: "max(20000000, distanceKm(params.from, params.to) * 20000)"}]
penalty: [{action: reputation, formula: "-2"}]
```
   Pickers: `network_airport`, `airport_near`, `route` (sets `from`, `to`), `country_near`, `formula`. Actions: `cash` (cents) or `reputation`. Text keys: `missions.<id>.title` and `.body`.
2. Pickers must choose from **real airports near the player's network**, and must be deterministic (sorted candidates + RNG stream).
3. Add ICU i18n text with params (`{from}`, `{to}`, `{days}`).
4. Rival missions (`pick: rival_on_route`) need a new picker kind: ask `sim-engineer`.
5. Run `make content-check`, and add a sim test generating the mission with a fixed seed.
