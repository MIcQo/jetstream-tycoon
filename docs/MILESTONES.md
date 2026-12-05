# Jetstream Tycoon — Milestones

Each milestone has a goal, its scope (issues), exit criteria and the owning agents.

**Issue policy**:
- M0–M3 have detailed issues, each about one PR (1–3 days).
- Later milestones start as one **epic** issue with a checklist, split into issues when the milestone starts.

**Labels**:
- Area: `area:sim`, `area:ai`, `area:content`, `area:web`, `area:mobile`, `area:server`, `area:data`, `area:infra`, `area:docs`
- Type: `type:feature`, `type:chore`, `type:test`, `type:epic`
- Size: `size:S` / `size:M` / `size:L` (≤1 / 1–3 / 3–5 days)

---

## M0 — Foundations
**Goal**: an empty but working monorepo where every later piece has a home and CI enforces the golden rules from day one.

| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 0.1 | Monorepo scaffold: Go module, folder layout, Makefile with all targets as stubs, editorconfig | infra | devops | S |
| 0.2 | `deploy/docker-compose.yml`: Postgres, ClickHouse, RabbitMQ, Redis, MinIO, Prometheus, Alertmanager, Grafana (provisioned data sources) | infra | devops | M |
| 0.3 | golang-migrate setup for Postgres + ClickHouse with `0001` empty migrations; `make migrate-up/down` | infra | backend | S |
| 0.4 | `sim/` skeleton: State, tick loop, System registry, RNG streams (`rng.For`), command queue, a stub system | sim | sim | M |
| 0.5 | Custom vet analyzer: forbid `range` over maps, `time.Now`, `math/rand`, `go` statements in `sim/` | sim | sim | M |
| 0.6 | `cmd/simwasm` bridge (newGame/command/advance/save/load) + size-optimised build (`-s -w`, wasm-opt) | sim | sim | M |
| 0.7 | Determinism harness: script runner, state hash per day, native vs WASM (Node) compare; `make determinism` | sim | qa | M |
| 0.8 | `web/` Vite + Preact + TS strict, Web Worker loading sim.wasm, "tick counter" demo screen | web | frontend | M |
| 0.9 | i18n skeleton: i18next + ICU, `en.json`, en-XA pseudo-locale, missing-key check | web | frontend | S |
| 0.10 | Capacitor shell (iOS/Android) running the web build; platform adapter interfaces + web stubs | mobile | mobile | M |
| 0.11 | `cmd/server` skeleton: chi router, `/healthz`, `/metrics` (internal port), config, Sentry, graceful shutdown | server | backend | S |
| 0.12 | Sentry wiring: web/Capacitor SDK + WASM panic recovery hook + server; release naming | infra | devops | S |
| 0.14 | `sim/detmath` (Pow/Exp/Log ports, RoundCents, Finite, Irwin–Hall normal) + bit-exact test vectors across amd64/arm64/wasm (ADR-0021) | sim | sim | M |
| 0.15 | Measure the real WASM size (with `expr`) and the instantiate time on a low-end Android WebView; set CI budgets | sim | sim | S |
| 0.13 | CI pipeline: lint → unit → content-check → determinism (amd64, arm64, wasm) → wasm size budget → build | infra | devops | M |

**Exit criteria**:
- `make dev` starts the infrastructure, the server and the web app.
- The browser shows ticks advancing from sim.wasm.
- CI is green, the determinism job runs, and a map-range in `sim/` fails lint.
- `detmath` vectors are bit-identical on all 3 targets, and the WASM size and instantiate budgets are measured and enforced.

## M1 — World data
**Goal**: real countries and airports as validated, versioned content.

| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 1.1 | `tools/datagen`: import Natural Earth countries → simplified TopoJSON + pre-projected SVG paths (2 detail levels) | content | sim | L |
| 1.2 | datagen: OurAirports large/medium (~1,000) with IATA, city, lat/lon, base level from size | content | sim | M |
| 1.3 | datagen: country stats (population, GDP per capita) + business/tourism profile, hemisphere/climate; attribution file | content | content | M |
| 1.4 | datagen: localized country/city names (Natural Earth / OurAirports fields) → `content/i18n` | content | content | S |
| 1.5 | datagen: precomputed great-circle distances + top-30 candidate destinations per airport | content | sim | M |
| 1.6 | Content schemas + loader + validator (`make content-check`): planes, airport levels, balance, seasons, holidays | content | sim | M |
| 1.7 | Initial content: 3 plane tiers, airport levels 1–5, `balance.yaml`, seasons and holidays tables | content | content | M |
| 1.8 | Content build → `content.json` with `contentVersion`; embedded in WASM/server | content | sim | S |

**Exit criteria**: `make content-check` passes; content.json is under 1.5 MB brotli; the map paths render in a test page.

## M2 — Simulation core and local saves
**Goal**: start, run, save and load a game in the browser, deterministically.

| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 2.1 | Full state model (multi-airline from day one, per ADR-0020) + sorted-ID helpers | sim | sim | M |
| 2.2 | Command framework: Validate/Apply, typed errors with i18n keys, registry, `setSpeed`, `newGame` | sim | sim | M |
| 2.3 | Effects engine: Modifier/Action, `effects.Apply`, expiry, stacking order + tests | sim | sim | M |
| 2.4 | Save format: MessagePack + gzip (ADR-0024), schemaVersion, migrator framework + JSON debug export | sim | sim | M |
| 2.5 | Bridge deltas: changed-entity tracking, MessagePack transferable buffers, 4/s UI throttle | sim | sim | M |
| 2.6 | `SaveStore` (IndexedDB web, Filesystem Capacitor), autosave per day/pause/background, 3 rolling copies | web | frontend | M |
| 2.7 | New-game flow UI: airline name, home country picker, difficulty (stored for M8.5) | web | frontend | S |
| 2.8 | Golden test scripts + save migration fixture tests | sim | qa | S |

**Exit criteria**: new game → run 30 days at 4x → save → reload → identical hash; determinism green.

## M3 — Core economy loop
**Goal**: buy, fly, earn. The first profitable route.

| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 3.1 | Countries: purchase price formula, exclusive ownership, buy command | sim | sim | S |
| 3.2 | Landing rights: lease, yearly fee, departures cap, expiry | sim | sim | M |
| 3.3 | Airports: build (activate), upgrade, levels → capacity/slots/max tier | sim | sim | S |
| 3.4 | Planes: buy, assign to route, upkeep; range and airport-level validation | sim | sim | M |
| 3.5 | Routes: open/close, single price (classes come in M5), demand formula on existing routes only | sim | sim | M |
| 3.6 | Flights system: schedule legs, flight time, pax, revenue, fuel and fees, success/delay/cancel | sim | sim | L |
| 3.7 | Fuel market: mean-reverting random walk + 90-day history | sim | sim | S |
| 3.8 | Economy system: daily upkeep, cash, net worth; ledger summary for finance charts | sim | sim | M |
| 3.9 | Golden scripts: "first route profit" and "overextended airline" | sim | qa | S |

**Exit criteria**: a headless script reaches positive daily profit by day 3 with the starter kit; formulas unit-tested.

---

## Later milestones (epics, split when started)

### M4 — Map UI and panels
| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 4.1 | Bridge: command channel, quotes (dry-run cost), catalog and route forecast queries (#93) | sim, web | frontend | S |
| 4.2 | Map: SVG countries/airports + canvas routes/planes, shared projection, pan/zoom/pinch (#94) | web | frontend | M |
| 4.3 | Layout and panels: top bar, side panel / bottom sheet, tab bar; buy and assign flows (#95) | web | frontend | L |
| 4.4 | Theme, accessibility, en-XA; Playwright M3 loop by mouse and touch + fps (#96) | web | qa | S |

- **Exit**: the full M3 loop is playable by touch and mouse at ≥ 30 fps on a mid-range phone. Checked by `make e2e` (CI job "E2E"): on a Pixel 7 profile with the CPU throttled 4×, the map holds about 50 fps while planes fly and it is panned.

### M5 — Pricing depth
| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 5.1 | Game calendar; Season system: seasons and holidays as demand modifiers (#97) | sim, content | sim | S |
| 5.2 | Seat classes: per-class demand, fares, elasticity, pools; `configureSeats` (#98) | sim | sim | M |
| 5.3 | Background carriers, market shares, Competition system (#99) | sim, content | sim | M |
| 5.4 | Route forecast per class, competitors, 12-month outlook; fare sliders and seat layout UI (#100) | sim, web | frontend | M |

- **Exit**: price changes visibly shift load factor and profit; forecast matches the simulation within 5%. Checked by `bridge.TestForecastMatchesNextDay` (passengers, revenue, fuel, fees within 5%, seat- and demand-limited) and the `make e2e` step "a fare change shifts the route forecast".

### M6 — Network strategy
| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 6.1 | Hubs: `designateHub`/`removeHub`, level ≥ 3, hub slots (#101) | sim, web | sim | S |
| 6.2 | Connecting passengers through hubs: seat allocation, fares, boarding, hub flows (#102) | sim, web | sim | M |
| 6.3 | Overhaul and over-age reliability (#103) | sim, web | sim | S |
| 6.4 | Used-plane market: weekly offers, selling into it, `buyUsedPlane` (#104) | sim, web | sim | S |
| 6.5 | Exit scenario: hub network vs point-to-point (#105) | sim | qa | S |

- **Exit**: a hub network beats point-to-point in a golden scenario. Checked by `sim.TestHubNetworkBeatsPointToPoint` (GB, seed 61: London–Aberdeen and London–Belfast, one plane each, the second bought used; tickets − fuel − fees over days 11–39 are about 7% higher with London as a hub than without) and the golden script `07_hub_network`.

### M7 — Events, investments, missions
| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 7.1 | Rules: `expr` conditions and formulas, effect and action specs (#106) | sim, content | sim | M |
| 7.2 | Event scheduler, prompts with expiry, `resolveEvent`, delayed reveals, news feed (#107) | sim | sim | M |
| 7.3 | 8 events + 3 investments (#108) | content | content | S |
| 7.4 | Mission board, `acceptMission`, 5 templates with deterministic pickers (#109) | sim, content | sim | M |
| 7.5 | UI: event prompts, Missions tab (board, active, awaiting results, news); exit golden (#110) | web, sim | frontend, qa | M |

- **Exit**: events and missions appear, resolve and are replayable. Checked by the golden script `08_events_missions` (GB, seed 101: a fleet mission accepted and completed, an advertising campaign accepted and revealed 5 days later, saves and reloads with the decision open and with the outcome pending), `script.TestEventsAndMissions`, `TestSaveReloadChangesNothing`, and the e2e step that accepts a mission from the board.

### M8 — Finance and onboarding
| # | Issue | Area | Agent | Size |
|---|---|---|---|---|
| 8.1 | Loans: `takeLoan`/`repayLoan`, weekly instalments, missed payments, credit score (#111) | sim | sim | M |
| 8.2 | Status machine, liquidation, restructuring (`answerRestructuring`), bankruptcy (#112) | sim | sim | M |
| 8.3 | Milestones (`content/milestones.yaml`), finance charts, loans UI, `loanOffer` query (#113) | sim, content, web | sim, frontend | M |
| 8.4 | Data-driven tutorial: `content/tutorial.yaml`, `tutorial` command and system, UI card with highlights (#114) | sim, content, web | sim, frontend | M |
| 8.5 | Status banner, restructuring dialog, bankrupt screen; status-chain goldens; tutorial e2e (#115) | web, sim | frontend, qa | M |

- **Exit**: a new player finishes the tutorial in ≤ 10 min; the full status chain is covered by golden tests. Checked by:
  - the golden scripts `10_status_chain` (GB, seed 303, hard: a $15M loan spent on a country; missed instalments → DISTRESS, liquidation of the fleet, a restructuring offer left unanswered and accepted by default across a save/reload, then trouble again with none left → BANKRUPT) and `11_restructure_decline` (the offer declined → BANKRUPT), with `script.TestStatusChain`, `TestRestructureDeclined`, `TestOverextendedAirline` and `sim/systems/status` unit tests;
  - the golden script `09_tutorial` (`TestTutorialScript`) and `web/e2e/m8-onboarding.mjs`, which plays every tutorial step through the UI (≈ 25 s automated; limit 10 min), then opens saves made by `tools/scriptsave` to check the banner, the restructuring dialog and the bankrupt screen.

### M8.5 — AI airlines
- Controller interface; utility AI generators + scoring.
- 5 personalities, difficulty table.
- Multi-airline markets, country buyouts, takeovers, AI bankruptcy.
- Rivals panel, map colours.
- AI-only balance bot in CI.
- **Exit**: Normal-difficulty guardrails hold (see `run-balance`); AI ≤ 5 ms per airline-day in WASM. **Offline MVP complete.**

### M9 — Backend: accounts, sync, config
- Auth: guest, Apple, Google, email magic link, refresh rotation, account deletion.
- Saves: object storage + presigned URLs, commit, 409 conflict UI.
- Remote config + flags (client bucketing, setConfig).
- Redis rate limits; CDN headers.
- **Exit**: start on web, continue on phone; a conflict prompt appears when expected.

### M10 — Analytics and observability
- Client telemetry queue.
- `/telemetry` → RabbitMQ (confirms) → ingestor → ClickHouse (typed columns, codecs, TTL) + rollups.
- Event catalog v1.
- Prometheus metrics/exporters/alerts + runbooks.
- Grafana dashboards.
- **Exit**: dashboards show real sessions; killing ClickHouse for 10 min loses no events.

### M11 — Mobile launch
- AdMob rewarded/interstitial with remote pacing.
- UMP + ATT consent.
- Local notifications; store assets.
- Sentry native + release health.
- TestFlight / Play internal beta, staged rollout plan.
- **Exit**: the beta is installed by testers with a crash-free rate ≥ 99.5%.
