---
name: add-game-event
description: Add a random event, incident, news item or investment offer (accept/decline with random outcomes) as content YAML.
---

# Add a game event or investment

1. Create `content/events/<id>.yaml` (one event per file; schema in `sim/content/events.go`, ADR-0004):
```yaml
id: <snake_case_id>          # never rename once shipped
kind: offer                  # offer | incident | news
weight: 5                    # relative chance among eligible events
cooldownDays: 30             # per airline
expiresDays: 3               # required with several choices; then the default applies
target: route                # "" (airline) | airport | route | plane | country
conditions: ["airline.routes >= 1", "routeLoad(params.from, params.to) >= 0.5"]
choices:
  - id: accept
    cost: "airline.revenue30d * 0.1"   # cents, expression
    minCostCents: 200000
    revealAfterDays: 5
    outcomes:
      - {id: success, chance: 0.6, messageKey: events.<id>.outcome.success,
         effects: [{scope: target, stat: revenue, op: mul, value: 1.2, days: 30}]}
      - {id: fail, chance: 0.4, messageKey: events.<id>.outcome.fail,
         actions: [{action: reputation, formula: "-1"}]}
  - id: decline
    default: true            # taken on expiry and by AI airlines (else the last choice)
```
   Effect scopes: `target`, `airline`, `global`. Actions: `cash` (cents), `reputation`, `condition` (plane target only). Expression variables and functions: TECH_DESIGN §5.
2. Chances **sum to 1**. Use **formulas** for costs so the event scales with the airline's size. Use existing `stat` names (see `sim/effects/stats.go`).
3. Add i18n keys to `content/i18n/en.json`: `events.<id>.title`, `.body`, `.choice.<choiceId>` (with several choices) and each outcome's `messageKey` (ICU). Messages get the target's params (`{from}`, `{to}`, `{airport}`, `{country}`, `{model}`).
4. AI handling: AI airlines choose by expected value × risk tolerance automatically. Make sure the effects are computable (no free-text outcomes).
5. Run `make content-check`. For high-impact events, run `make balance` (skill `run-balance`).
6. If the event needs a new condition or effect *kind*, stop and ask `sim-engineer`.
