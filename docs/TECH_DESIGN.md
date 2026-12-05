# Jetstream Tycoon — Technical Design (Phase 2, rev 2)

Architecture decisions and their reasons are recorded in [`adr/`](adr/README.md).

## 0. Key decisions
| Topic | Decision |
|---|---|
| Platforms | Web, iOS, Android from **one TypeScript/Preact codebase**; mobile via **Capacitor** |
| Offline | **Required.** The game simulation runs **on the device** |
| Simulation | Pure Go, compiled to **WebAssembly**, running in a Web Worker (web + mobile) |
| Server | Go service for accounts, cloud save sync and analytics ingest. It never runs the game loop |
| Accounts | Play instantly as guest; link Apple / Google / email to sync across devices |
| Storage | Postgres (accounts, save metadata, config) · **S3-compatible object storage** (save files; MinIO locally) · ClickHouse (gameplay + product analytics) |
| Queue | **RabbitMQ** quorum queue between the API and a separate **ingestor** service → ClickHouse |
| Cache / limits | **Redis**: rate limiting (`/telemetry`, `/auth`) + config cache |
| CDN | In front of `/content` bundles, `/config`, the web app and `sim.wasm` |
| Migrations | golang-migrate for both (`migrations/postgres`, `migrations/clickhouse`) |
| Dashboards | Grafana with the ClickHouse data source |
| Ads | AdMob via Capacitor plugin (rewarded + interstitial); none on web for MVP |
| Remote config | Own Go service plus Postgres; bundled defaults; feature flags and A/B splits |
| i18n | Key-based strings, ICU MessageFormat (`i18next` + ICU plugin), `Intl` formatting |
| Crashes | Sentry: `@sentry/capacitor` (JS + native), `sentry-go` (server) |
| Tech metrics | **Prometheus + Grafana** (+ Alertmanager), see §21 |

## 1. High-level architecture
```
┌──────────── Device (Web / iOS / Android via Capacitor) ────────────┐
│  UI thread: Preact + SVG map                                       │
│      ▲ deltas / notifications          │ commands                  │
│      │                                 ▼                           │
│  Web Worker:  sim.wasm (Go)  ── tick loop, rules, RNG, effects     │
│      │ snapshots                         │ analytics events        │
│      ▼                                   ▼                         │
│  SaveStore (local)                 TelemetryQueue (local, durable) │
└──────┬───────────────────────────────────┬─────────────────────────┘
       │ sync when online                  │ flush when online
       ▼                                   ▼
┌──────────────────────── Go API server (stateless) ─────────────────┐
│  /auth  /saves (sync, conflict detection)  /telemetry  /content    │
└──────┬─────────────────────────────────────┬───────────────────────┘
       ▼              ▼            ▼             ▼
   Postgres     Object storage   Redis       RabbitMQ ──► ingestor ──► ClickHouse ──► Grafana
 (metadata)     (save files)   (limits)     (durable)    (batches)
```
A CDN serves the web app, `sim.wasm`, content bundles and `/config`. Saves are uploaded and downloaded straight to/from object storage through presigned URLs.

## 2. Repository layout (monorepo)
```
sim/                  pure Go game logic (no I/O, no time.Now, no global rand)
  state/ systems/ effects/ command/ content/ analytics/
cmd/simwasm/          WASM entry: JS bridge (syscall/js) around sim
cmd/server/           API server main
cmd/ingestor/         RabbitMQ consumer → ClickHouse batch writer
server/               auth, sync, telemetry, content endpoints, stores
tools/datagen/        builds world data (Natural Earth, OurAirports, World Bank)
tools/balancebot/     headless runs of the simulation for balancing
content/              YAML sources → compiled to content.json at build time
migrations/postgres/  migrations/clickhouse/
web/                  Vite + Preact app (shared by all platforms)
  src/worker/ src/ui/ src/map/ src/platform/ (web vs Capacitor adapters)
mobile/               Capacitor config, ios/, android/ projects
deploy/               docker-compose (postgres, clickhouse, grafana, server)
```

## 3. Simulation core (runs on device)
- **Pure and deterministic.** Same seed and same command log give the same state. Enables golden tests, the balance bot, and optional server-side replay validation later.
- Tick = 1 game hour. 1 day = 60 s at 1x (2.5 s per tick). Speeds: pause, 1x, 2x, 4x. The tick timer lives in the Worker.
- Commands are queued and applied at the tick boundary.
- **The app pauses while closed or backgrounded** (Capacitor `appStateChange` → pause + autosave). No idle progress.

```go
type System interface {
    Name() string
    OnTick(c *TickCtx)
    OnDay(c *TickCtx)
}
// Registered in order: Season → Fuel → AI (emits commands for next tick) → Competition → Demand → Flights
//   → Aging → UsedMarket → Economy → Leases → Loans → Offers → Events → Missions → Tutorial → Milestones → Analytics
```
On the first tick of a day, **every system's `OnDay` runs first** (in registration order), then every `OnTick`. Day-start work (closing yesterday's ledger, today's fuel price, today's passenger pools, lease renewals) is therefore done before the day's first departure, and a departure at a day's first tick is booked to that day (M3).

### Determinism rules (enforced in CI)
1. **No Go map iteration in game logic.** Use sorted slices of IDs (`slices.Sorted(maps.Keys(m))`) or ordered containers. A lint rule (custom `go vet` analyzer) flags `range` over maps in `sim/`.
2. **No `time.Now`, goroutines, `select`, or global `math/rand`** in `sim/`. All time comes from `Tick`.
3. **Separate RNG streams per system**: `rng = PCG(hash(seed, systemID, tick))`. Adding a new system doesn't change the random numbers of existing ones, which keeps old saves and replays stable.
4. **Money in int64 cents.** Floats only for factors; results rounded to cents at a single point, with explicit `float64()` conversions to avoid fused multiply-add differences between CPU architectures. `tools/simlint` enforces it: every non-constant float multiplication in `sim/` must be the direct argument of a `float64()` conversion. That is the only thing the Go spec guarantees prevents fusing `x*y + z` into one FMA instruction, which arm64 does and amd64 and wasm don't.
5. **Simulation-affecting remote config is snapshotted into the save** (see §18), so a replay uses the same values.
6. **CI cross-check**: the same seed + command script runs natively (amd64), as WASM in Node, and on arm64. The final state hashes must match.
7. **Deterministic math only (`sim/detmath`)**:
   - `+ − × ÷` and `math.Sqrt` are IEEE-754 correctly rounded, so they are allowed directly.
   - **Every other function** (`Pow`, `Exp`, `Log`, `Tanh`, trig) comes from `sim/detmath`: pure-Go ports with every product wrapped in `float64()`, so no fused multiply-add on arm64, and no assembly versions.
   - `math.*` beyond `Sqrt`, `Floor`, `Abs`, `Min` and `Max` is banned in `sim/` by the vet analyzer. No calls into host JS math.
   - Integer powers (loan annuities) use repeated multiplication; `x^1.5` = `x·Sqrt(x)`.
   - Fixed exponents on static data (e.g. `distKm^0.8`, `pop^0.5`) are **precomputed in datagen** and stored in content.
8. **Normal random numbers** use Irwin–Hall (`Σ12 uniforms − 6`), with no `Log` or `Cos`.
9. **Rounding**: `detmath.RoundCents(x float64) int64` rounds half away from zero (`Floor(|x|+0.5)` with the sign restored). It is the only float → cents conversion.
10. **NaN/Inf guard**: `detmath.Finite(x, ctx)` is applied to every formula result. In tests and debug builds it panics. In release it clamps to 0 and reports to Sentry with the seed and tick.
11. **`expr-lang/expr`** is restricted to an allow-listed function set backed by `detmath`, and results that are money go through `RoundCents`.
12. **M0 gate**: CI compares `detmath` test vectors **bit for bit** on amd64, arm64 and wasm before any game formula is written.
**TickCtx** holds state, content, RNG, effects, `Notify()` and `Track(analyticsEvent)`.

### WASM bridge: serialization boundary
- **Commands and queries are JSON strings.** They are small, rare and easy to debug.
- **State traffic is MessagePack bytes.** Go copies the bytes into a JS `Uint8Array` with `js.CopyBytesToJS`, and the Worker **transfers** its `ArrayBuffer` to the UI thread without copying.
```
sim.homeOptions() → json[{iso2, nameKey, hub, hubCityKey, startCashCents}]   // new-game screen; no game needed
sim.newGame(json{airlineName, homeCountry, difficulty, seed}) → json{view}
sim.load(Uint8Array save) → json{view} | json{error}                          // the Worker then sends "init", or "loadFailed"
sim.save() → Uint8Array                                                       // gzip(MessagePack) snapshot → SaveStore
sim.command(json{type, ...}) → json{ok, errorKey?}
sim.snapshot() → Uint8Array                                                   // MessagePack full state view; resets the delta baseline
sim.advance(ticks) → json{view, notifications, rejected, reports}             // small summary (prompts, analytics[] join later)
sim.delta() → Uint8Array                                                      // MessagePack: entities changed since the last snapshot/delta
sim.query(json{type: "catalog"}) → json{planes, airportLevels}                 // static content for buy flows
sim.query(json{type: "quote", command}) → json{ok, errorKey?, cashDeltaCents}  // validate + dry run on a copy: exact cost
sim.query(json{type: "routeForecast", from?, to?, route?, priceCents?, priceBizCents?})
  → json{ok, km, refPriceCents, priceCents, demandPerDay, share, forecast, competitors[], outlook[12]}   // §7.5
```
Worker → UI messages carry an **uncompressed** MessagePack buffer, always sent with `transfer: [buf]`. The UI never needs a decompressor; gzip is used only between the simulation and `SaveStore` (ADR-0024).
- **Commands and queries from the UI** go through the Worker with an id: `{kind: "command", id, cmd}` → `{kind: "commandResult", id, ok, errorKey?}` (validated now, applied at the next tick boundary; a later rejection at apply time arrives as `{kind: "error"}`), and `{kind: "query", id, query}` → `{kind: "queryResult", id, result | error}`. On the UI thread, `GameSession` (`web/src/game/session.ts`) owns the Worker and the SaveStore and keeps a small observable store (`Store`, `useStore`) with the screen, view, world, catalog and notifications.
- **`{kind: "init", seq, view, buf}`** is sent after `newGame` or a successful `load`, and when the UI asks with `{kind: "resync"}` after a sequence gap. `buf` (`sim.snapshot()`) holds the full UI **state view**: every entity the UI renders, without simulation-internal caches.
- **`{kind: "update", seq, view, notifications, buf}`** is sent once per pulse; `buf` (`sim.delta()`) is the delta envelope (`sim/bridge/delta.go`, `web/src/world.ts`):
```
{ full, tick,
  changed: { airlines?, countries?, airports?, landingRights?, planes?, routes?, markets?, loans?,
             offers?, missions?, pending?, modifiers?, milestones?, world? },  // collection → ID → full entity
  deleted: { <collection>?: ID[] },                                  // tombstones, sorted
  flights: [{planeId, from, to, departTick, arriveTick}] }            // changed planes in the air
```
  - Changed entities are sent whole, which keeps the UI merge trivial. `world` holds the fuel and used-plane markets as one entity.
  - **Changed-entity tracking** lives in the bridge, not in systems: the `Tracker` keeps a SHA-256 fingerprint of each entity's encoding from the last message and sends the entities whose fingerprint changed. Systems need no dirty flags, so none can be forgotten. Cost: about 4 ms native per pulse on a late-game state (500 planes, 400 routes, 1,000 markets); dirty flags are the fallback if WASM profiling shows it matters.
  - MessagePack only sorts `map[string]any` keys, so encodings are canonicalised (`save.Marshal`) and map-bearing entities are fingerprinted as JSON.
  - `seq` increases by 1 per message. If the UI sees a gap, it sends `resync` once and ignores updates until the fresh `init`.
- **Request priority in the Worker**:
  - Commands and queries are handled **between ticks**, before the next tick runs.
  - `routeForecast` is cheap (no state copy, < 1 ms), so slider queries are answered in order; the UI keeps only the latest answer (`useForecast`). Coalescing in the Worker is the fallback if profiling shows a queue.
  - **Autosave is deferred**: at a day boundary the Worker first sends the tick delta, then answers pending queries, and only then encodes and writes the save (in a later macrotask). A slider never waits behind save encoding.
- Build: standard Go `GOOS=js GOARCH=wasm` with `-trimpath -ldflags="-s -w"`, then `wasm-opt -Oz`. Served brotli-compressed from the CDN.
  - **Realistic budget**: ≤ 10 MB raw and **≤ 2.5 MB brotli** including `expr`, measured in M0 and enforced in CI.
  - Compile and instantiate in ≤ 1.5 s on a low-end Android WebView, also measured in M0.
  - Loaded with `WebAssembly.instantiateStreaming` behind a branded loading screen; cached by the service worker on web and bundled inside the mobile apps.
  - Fallback if size is still a problem: TinyGo, which needs checking against `expr`.
- **Worker → UI traffic**: the simulation can run at 4x, but the UI gets at most **~4 updates per second**.
  - The Worker pulses every 250 ms and posts one update per pulse, however many ticks ran. Each update is a delta envelope with changed entities and tombstones (see above), sent as a transferable `ArrayBuffer` (MessagePack).
  - Plane positions are **not** streamed. The UI receives `{planeId, depart, arrive}` once per flight and interpolates locally.
- Content is compiled to JSON, so no YAML parser is needed in WASM.
- **GC and allocations**: Go WASM has a stop-the-world GC, so the hot paths are allocation-free:
  - Flights, demand allocation and AI candidate scoring use preallocated, reused slices in `TickCtx` and `DecideCtx`, and avoid maps inside the hot loops.
  - Benchmarks assert `allocs/op = 0` for those paths.
  - `debug.SetGCPercent` is tuned after profiling.
  - Target: day-boundary work (Demand + AI + Economy) ≤ 16 ms p95 on a mid-range phone, so no visible stutter.

## 4. State model
The **player is one airline among several**. Every system loops over all airlines, sorted by ID. Ownership lives on the world entities.
```go
type State struct {
  Version int; Seed uint64; Tick int64; Speed int
  Difficulty Difficulty                       // easy | normal | hard (AI count, skill)
  Airlines  map[AirlineID]*Airline            // player = "P", AI = "A1".."A6"
  Countries map[string]*Country               // ISO2 → ownerID ("" = unowned), purchasedTick
  Airports  map[string]*Airport               // IATA → baseLevel (real-world, from datagen), level, hubOf; owner = Countries[iso].ownerID
  LandingRights map[LRKey]*LandingRight       // (airlineID, IATA) → lease, expiry, departures cap
  Planes    map[ID]*Plane                     // airlineID, model, level, ageDays, condition, seatsEco/Biz, routeID, state
  Routes    map[ID]*Route                     // airlineID, from, to, priceEco, priceBiz, planeIDs
  Markets   map[PairKey]*Market               // airport pair → background carriers, last shares per airline
  Loans     map[ID]*Loan                      // airlineID, ...
  Offers    []Offer                           // country buyouts, airline takeovers (between any airlines)
  Missions  []Mission                         // player only
  ConfigSnapshot map[string]any               // sim-affecting remote config (determinism)
  Modifiers []effects.Modifier                // scope may include airlineID
  Pending   []PendingEvent                    // player prompts; AI resolves its own events immediately
  UsedMarket UsedMarket; Fuel FuelMarket      // shared by all airlines
  Milestones map[string]int64
}
type Airline struct {
  ID AirlineID; Name, Color string; Controller Controller // human | ai
  Personality string                          // AI only, content ID
  Home string; CashCents int64; Reputation float64; CreditScore int
  Status Status; RestructuringsLeft int; Hubs []string
}
// Maps are for lookup only. Iteration always goes over sorted keys (see the determinism rules).
// Full diagram: docs/DIAGRAMS.md §8
```
**Implementation notes (M2)**: the code is in `sim/state/state.go`.
- Entity IDs come from a sequential counter (`State.NewID("pl")` → `pl1`, `pl2`, …), so the same commands always produce the same IDs.
- `Airports` holds only airports whose state differs from content; an absent airport runs at its base level. `Countries` holds only owned countries.
- `state.SortedKeys` is the one way to walk a map in game logic.
- **New-game screen** (`web/src/ui/NewGame.tsx`): shown when there is no save, when every copy fails to load, or from the HUD. The player enters an airline name (checked with the same 1–40 character rule) and picks a home country and difficulty; the seed is random. Countries come from `sim.homeOptions()`, which lists each country with an airport, its hub and starting cash, so the screen shows exactly what `NewGame` will give. Names are i18n keys in the `world` namespace (`content/i18n/world`), and the list is sorted by the localized name. The default country is the browser language's region, then GB. A new game gets its save ID only once the Worker confirms it with `init`, so a rejected request never redirects the running game's autosaves.
- A new game (`sim.NewGame`) validates the airline name (1–40 characters), the home country (it must have an airport) and the difficulty. It then gives the player the home country, its **main airport as hub** (largest city served, then longest runway), one starter plane (the cheapest lowest-tier model), and `StartCash` from §7.0.

**Implementation notes (M3)**:
- **Commands** (`sim/command`) are validated and applied with a `Ctx{State, Data, Airline}`. The acting airline comes from the caller: the bridge always uses the player, and AI controllers will queue with `Engine.EnqueueAs(airlineID, cmd)`. Command JSON never names the airline. Every error key is declared with `newError`, and a test checks that each one has English text in `content/i18n/en.json`.
- Commands from an airline in liquidation or bankruptcy are rejected (`errors.cmd.airline_inactive`). Purchases never overdraw: cash must cover the price. Only running costs can push cash below zero.
- **Money** moves only through `Airline.Book(category, cents)`, which updates cash and today's ledger (`Airline.Today`, by category). The Economy system closes the ledger into the daily history (M3.8).
- **Formulas** shared by commands and systems live in `sim/econ`, so a price the UI shows is exactly the price charged.
- **Countries** (M3.1): `buyCountry{country}` buys an unowned country at `econ.CountryPrice`. Ownership is exclusive; owned countries change hands only through buyout offers (M8.5).
- **Airports** (M3.3): the country owner opens an airport with `activateAirport{airport}` (a one-off `activateCostCents` for its current level, from `airport_levels.yaml`). Only active airports cost daily upkeep, and the owner's flights need an active airport; other airlines use landing rights. `upgradeAirport{airport}` raises an active airport by one level (cost = the next level's `upgradeCostCents`, up to level 5). Upgrade spending is kept in `Airport.InvestedCents` for net worth. The home hub starts active at its base level. The level sets passengers/day, route slots and the largest plane tier (`econ.AirportLevel`, `econ.Level`).
- **Hubs** (M6.1): `designateHub{airport}` makes an active airport in an owned country at level ≥ `hubs.minLevel` (3) a hub, for `hubs.designateCents` (booked as investment). An airline has at most `hubs.maxHubs` hubs, the home hub included (missions unlock more later). The home hub keeps its role at any level. `removeHub{airport}` ends the role; the last hub can't be removed. `Airline.Hubs` stays sorted.
- **Landing rights** (M3.2): `leaseLandingRights{airport}` in a country the airline doesn't own pays the upfront fee plus the first year's lease. Upfront = `countryPrice · share`, where the share runs linearly from `upfrontShareMin` at level 1 to `upfrontShareMax` at level 5 (this is the size scaling). It is never below the level's activation cost, so cheap or empty countries don't give free access. Yearly lease = `yearlyLeaseShare · upfront`. The departures cap is the level's `leasedDeparturesCap`. The **Leases** system (daily, after the day's income) renews each expired lease for another year if the airline can pay; otherwise the rights end, and the player is notified. `endLandingRights{airport}` gives them up at once, with no refund. `econ.HasAccess` combines both kinds of access: an owner with an active airport, or unexpired rights.
- Notification parameters ending in `Cents` are amounts the UI formats as money.
- **Planes** (M3.4): `buyPlane{model}` buys at the list price; the plane starts idle and unassigned, with all seats in economy. `sellPlane{plane}` sells an idle plane at `econ.PlaneResale` = `price · (1 + 0.1·(level − 1)) · depFactor · condition` (level 1 has no bonus, so a new plane never sells above its price). `assignPlane{plane, route}` moves an idle plane onto one of the airline's routes, and `unassignPlane{plane}` takes it off; repositioning is instant and free. `command.CanFly` checks the route distance against the model's range and, at both ends, the airport level (≥ the model's minimum, and the level's max tier ≥ the model's tier) and the runway length. Daily plane upkeep is part of the Economy system (M3.8).
- **Routes** (M3.5): `openRoute{from, to, priceCents?}` needs access at both ends (`econ.HasAccess`), two different airports at least 100 km apart (`econ.MinRouteKm`, as datagen), no route of the same airline on the pair (either direction), and a free route slot at each end: the level's `routeSlots`, counted per airline. Opening is free. Price 0 means the reference fare. Prices must stay within `[ref/10, ref·10]`. `setPrice{route, priceCents}` sets the single price; the business fare follows at `bizMultiplier` until seat classes (M5). `closeRoute{route}` unassigns its planes (one in the air finishes its flight) and drops the market once no airline flies the pair. Landing rights can't be ended while routes use the airport.
- **Demand** (M3.5, `sim/econ/demand.go`): `BaseDemand` is the §7.0 O–D formula; `Demand` multiplies it by `DemandMods`. A market has two ends, each with its own airport and country modifiers, so the mods are the **geometric mean** of the two endpoint evaluations: a global modifier counts once, and a modifier on one end counts half in log terms. `RefPrice`, `PriceFactor`, `ServiceFactor`, `RepFactor`, `Attractiveness` (economy class, with the `attractiveness` stat for the airline and route) and `Shares` implement the rest of §7.0/§7.1. Demand is only ever computed for routes that exist. The calibration test keeps London–Paris at about 10k passengers a day.
- **Economy** (M3.8, day start):
  - The **Aging** system makes every plane a day older and multiplies `depFactor` by `dailyDepreciation`. Wear from flying is applied per flight.
  - The **Economy** system then closes yesterday for each airline. `Airline.Today` goes into `Airline.History` as a `DaySummary`: flows by category, operating result, closing cash, net worth and ops. The last 365 days are kept for the finance charts.
  - It applies reputation drift from yesterday's on-time rate, then books today's running costs:
    - plane upkeep `upkeepDay · (1 + age/maxAge) · (2 − condition)`;
    - upkeep of **active** airports in owned countries;
    - upkeep of **idle** owned countries;
    - overdraft interest (25%/year, daily) on negative cash.
  - All costs are scaled by the `upkeep` stat.
  - A country is idle when it was bought more than `activeServiceDays` ago and its owner has had no departure from any of its airports in that time (`econ.CountryIdle`). This is the "owning idle countries costs money" rule. Without it, the home country's upkeep (≈$450k a day for the UK) would swamp any starter network.
  - The M0 ledger stub is gone.
- **Ledger categories**: `invest` holds purchases and sales of assets (countries, planes, airport activation and upgrades, landing-rights upfront fees). Every other category is operating: tickets, fuel, fees, fee share, plane, airport and country upkeep, yearly leases and interest. Their sum is the day's operating result (`DaySummary.OperatingCents`).
- **Finance UI (M8.3)**: the Finance tab shows cash and net worth (one small chart each, own scale, last 60 days), daily operating results, 30-day flows by ledger category, the player's loans (repay in full) and a loan form fed by the `loanOffer` query (`{amountCents?, weeks?}` → rate for the credit score, min/max amount, terms, weekly instalment), plus the milestone list (IDs from the catalog).
- **Loans (M8.1)**:
  - `takeLoan{amountCents, weeks}`: at least `finance.minLoanCents`, `minLoanWeeks..maxLoanWeeks` weeks, at `econ.LoanRate` (base rate + the spread of the airline's credit tier; refused in a no-loans tier). Total debt (loans + overdraft) afterwards must stay within `maxDebtShare` (60%) of gross assets (net worth + debt). The money is booked under `financing`, which is not operating.
  - The **Loans** system (day start, after Leases) collects each loan every 7 days from when it was taken: a week's interest (`balance · rate/52`) is added to the balance, then the annuity instalment (`econ.Instalment`; the whole balance in the last week) is paid: interest under `interest`, principal under `financing`. Without the cash the instalment is **missed**: the term runs a week longer, the rate rises by `missedRatePenalty`, the instalment is recomputed and the miss counts against the credit score for 365 days (`Airline.missedTicks`). Repaid loans and missed payments go to the news feed.
  - `repayLoan{loan, amountCents?}` repays early, all of it without an amount; the instalment is recomputed over the weeks left.
  - The credit score (§7 formula, `econ.CreditScore`) is recomputed every day after the instalments: debt service is interest plus principal paid, both from the ledger history.
  - Expressions can read `airline.debt`, `airline.creditScore` and `airline.loans`.
- **Net worth** (`econ.NetWorth`): cash + plane resale values + 0.8 · price of owned countries + 0.5 · upgrade spending at airports in owned countries − loan balances.
- The modifier-pruning system moved from `sim/effects` to `sim/systems/modifiers` (still named `effects`), so `effects` is a pure library that `econ` can use.
- **Distances** (M3.4): `econ.RouteKm` is the great-circle distance in whole km from `detmath.GreatCircleKm`, which uses deterministic `Sin`, `Cos` and `Asin` (only `+ − × ÷` and `Sqrt`, fixed-length series, products wrapped in `float64()`). A test checks it gives the same rounded km as datagen for every precomputed candidate pair, and `testdata/trig.txt` pins the bits across architectures.

**Airport levels and access**:
- Every airport has a real-world `baseLevel` from datagen: OurAirports `large_airport` = 3, `medium_airport` = 2.
- An airport in an **unowned** country, or one leased by non-owners, runs at `level = baseLevel`.
- **Only the country owner can upgrade above `baseLevel`.** The level never drops below `baseLevel`, even after a buyout or restructuring.
- **Lessees use the airport's current level** (capacity, max plane tier), but are limited by their `departuresCap`.
- When passenger capacity is short, the owner's passengers are allocated first, then lessees pro rata by scheduled seats.

## 5. Content (data-driven)
- `planes.yaml`, `airport_levels.yaml`, `balance.yaml`
- `events/*.yaml`: one schema for incidents and investments. Each event has choices; each choice has a cost and outcomes; each outcome has a chance, effects and an optional delayed reveal.
- Conditions and formulas use `expr-lang/expr`. **Implementation (M7.1, `sim/rules`):**
  - Expressions run over `rules.Env`, a read-only view of one airline: `day`, `month`, `params` (the event's target or the mission's parameters), `airline.{cash, netWorth, reputation, routes, planes, airports, countries, hubs, revenue30d, profit30d, paxToday}` (money in cents) and the functions `hasRoute(a, b)`, `distanceKm(a, b)`, `ownsCountry(iso)`, `airportLevel(iata)`, `routePax(a, b)`, `routeLoad(a, b)`. The functions walk sorted keys.
  - Determinism: all builtins are disabled except `abs, ceil, floor, round, min, max, int, float, len` (array predicates like `map`, `count`, `sum` stay: they run in array order); `**` and `^` (math.Pow) are rejected at compile time.
  - Every condition and formula is compiled once when the bundle loads (`bundle.Bundle.Rules`); `contentc check` compiles them too and checks effect scopes (`target`, `airline`, `global`), stats, ops and action kinds (`cash`, `reputation`, `condition`).
  - `rules.Apply` adds an outcome's modifiers (one source per event instance, so the same-source rule holds) and performs its actions. Cash actions are booked under the new ledger category `events`.
  - `expr` adds about 2.7 MB raw to `sim.wasm` (9.9 MB raw, 2.2 MB brotli after `wasm-opt`; budget 10 / 2.5 MB).
- **Event scheduler (M7.2, `sim/systems/events` + `sim/events`)**, daily after Leases:
  1. Due events are settled first: an unanswered decision past `expiresTick` takes its default choice (the one marked `default`, else the last), and a chosen event past `revealTick` is revealed.
  2. Then, per airline in ID order, three draws from the airline's `events` stream: fire (`balance.events.dailyChance`), which event (by weight), which target. No event fires while the airline has `maxPending` open decisions.
  3. Eligible events are off cooldown (`Airline.eventTicks`) and have a target (a route, plane, airport or country of the airline's network; or the airline) for which every condition holds. A condition that fails to evaluate counts as false.
  4. A decision for the human airline waits in `State.pending` for `expiresDays`; it is answered with `resolveEvent{pending, choice}`. AI airlines and single-choice events take the default at once (ADR-0020: the same `events.Choose` path).
  5. A choice pays `max(cost formula, minCostCents)` (ledger `events`). Its outcome is rolled from the stream `events/<instance>/outcome` at reveal time, now or after `revealAfterDays`; modifiers use the source `event:<instance>`.
  6. Every outcome is added to the news feed (`State.news`, newest `newsKept` items, `{tick, airline, key, params}`), sent to the UI as the `news` entity.
- **UI (M7.5)**: open decisions are cards at the top of the side panel, on every tab, with one button per choice (the `catalog` query lists each event's choice IDs; outcomes and chances stay hidden) priced by the usual `quote` dry run; the top bar shows how many wait. The Missions tab lists accepted missions with days left, the board with Accept buttons, chosen events awaiting their outcome, and the news feed (the player's and the world's items, newest first). Params are shown as names: airports, countries, plane models; `target` as money.
- **Missions (M7.4, `sim/systems/missions`)**, after Events, player only:
  - Templates (`content/missions/*.yaml`): `weight`, `requires` (conditions), `params` (picked in order), `goal` (condition), `deadlineDays`, `reward` and `penalty` (cash or reputation actions).
  - Param pickers, each one draw over a sorted list: `network_airport` (route ends), `airport_near` (an airport outside the network `minKm..maxKm` from an earlier param), `route` (also sets `from`, `to`), `country_near` (an unowned country with an airport within `maxKm` of the network), `formula` (a number, rounded). Numeric params are readable as `nums.<name>`.
  - Board: every `missions.refreshDays` the unaccepted offers are replaced by up to `missions.slots` new ones (stream `missions`), one per template, chosen by weight among templates whose requirements hold and whose params can be picked. Next refresh: `State.boardTick`.
  - `acceptMission{mission}` starts the deadline; at most `missions.maxActive` at once.
  - On the last tick of each day every active mission's goal is checked: met → reward; past the deadline → penalty. Either way the mission leaves the state and a news item (`missions.news.completed|failed`, params: `mission` + its params) is added.
- **Pipeline** (M1): YAML in `content/` (`planes.yaml`, `airport_levels.yaml`, `balance.yaml`, `seasons.yaml`, `holidays.yaml`) is loaded **strictly** by `tools/contentc` (unknown or misspelled fields are errors) and validated by `sim/content.Validate` against the world data (country and region references) and `content/i18n/en.json` (name keys). `sim/content` has the Go types and a strict JSON `Decode`; it has no YAML dependency, because the simulation only reads compiled JSON. `make content-check` runs `datagen check` and `contentc verify`.
- **Bundle** (M1.8): `make content-build` compiles the content and the simulation's subset of `content/world` (countries with stats, airports, cities, candidates; no names or map paths) into `sim/content/bundle/content.json.gz` (≈ 330 KB gzip, 1 MB JSON). It is **embedded** with `go:embed` in `sim.wasm` and the server, and **committed** so builds stay hermetic; `contentc verify` fails CI if it is stale. `contentVersion` = `"c"` + 12 hex digits of the SHA-256 of the content and world JSON, so it changes exactly when content changes. gzip output carries no timestamp, so builds are byte-identical. The bridge returns `contentVersion` in its view, and the server reports it at `GET /content/latest`.
- Each content build has a `contentVersion`, which is stored in saves and analytics.
- Later: the server can serve newer content bundles, so new events ship without an app release.

## 6. Effects / modifiers
- A **Modifier** is `{id, source, scope, target, stat, op(add|mul|set), value, priority, expiresTick}`. Scopes: `global`, `country`, `airport`, `route`, `plane`, `airline`.
- An **Action** is an instant effect: cash, reputation, damage, give plane.

### Stacking order (normative)
For a stat on a target, collect the active modifiers whose scope matches the target, either directly or via its parents (plane → route → airport → country → airline → global).
1. **Sort** by `(scopeRank, priority, expiresTick, id)`, with scopeRank `global < airline < country < airport < route < plane`. Float addition and multiplication don't commute exactly, so this fixed order is required for determinism.
2. **Same-source rule**: only one modifier per `(source, stat, target)` is active. Re-applying refreshes `expiresTick` and value; it doesn't stack.
3. **Evaluate**: `v = (base + Σ add) × Π mul`, in the sorted order.
4. **Clamp**: `v = clamp(v, stat.min, stat.max)`, using per-stat bounds from the stat registry (`sim/effects/stats.go`, e.g. demand multiplier ∈ [0.2, 3.0]). This prevents runaway compounding.
5. **Set overrides**: if any `set` modifiers exist, the **last one in sorted order** wins and replaces `v`. It's used for `airportClosed`, `routeSuspended` and similar flags.

Modifiers are pruned at the first tick ≥ `expiresTick`.

## 7. Formulas
These are starting values; all coefficients live in `content/balance.yaml`. Money is in cents (`RoundCents` once per result). `^` uses the rules in §3 determinism, rule 7.

### 7.0 Base economy (restored from rev 1, updated)
| Thing | Formula / rule |
|---|---|
| Country price | `k_country · pop^0.5 · gdpPc^0.7`, with the exponents precomputed in datagen as `countryPriceBase` |
| Country upkeep | daily `0.0005 · countryPrice` (owning idle countries costs money) |
| Start cash | `startBase · (maxCountryPrice / homePrice)^0.3`, clamped to `[startMin, startMax]`; `^0.3` via `detmath.Pow` once at new game |
| O–D base demand / day | `D_OD = d0 · popFactor_A · popFactor_B / distFactor_AB · wealthAvg · airportSizeFactor · mods`, where `popFactor = cityPop^0.5` and `distFactor = distKm^0.8` (both from datagen; for pairs outside the precomputed set, `distFactor` comes from `detmath.Pow` and is cached in `Markets`) |
| Wealth | `wealth = gdpPc / worldMedianGdpPc`, clamped to [0.3, 3]; `wealthAvg = (wealth_A + wealth_B)/2` |
| Reference price (economy) | `ref_eco = (25 + 0.09 · km) · wealthAvg` dollars → cents |
| Price factor | `x = ref/price`; economy `clamp(x·√x, 0.1, 2.0)` (elasticity 1.5); business `clamp(detmath.Pow(x, 0.8), 0.1, 2.0)` |
| Service factor | `0.7 + 0.3·avgCondition + 0.05·avgPlaneLevel + 0.03·airportLevel` (business: the non-constant part ×2) |
| Reputation factor | `0.5 + reputation/100` (reputation 0–100, starts at 50) |
| Attractiveness | `A = priceF · serviceF · repF · mods` |
| Flight time | `ceil((km / speedKmh) · 60)` minutes, rounded up to whole ticks; turnaround 1 tick; a round trip is 2 legs |
| Fuel cost / leg | `km · burnPerKm · (1 − effBonus(level)) · fuelPrice` |
| Airport fees / leg | `feePerPax(level) · pax + feePerLanding(level)`; at leased airports ×1.5; the owner gets `ownerFeeShare` (30%) of **lessees'** fees, only if it has ≥ 1 own departure from that airport in the last 7 days |
| Flight outcome | `pSuccess = relBase(model) · (0.6 + 0.4·condition) · mods`. On failure: 70% delay (revenue ×0.5 for compensation, reputation −0.2); 30% cancel (no revenue, reputation −1, see §7.4) |
| Reputation drift | daily: `+0.02` per on-time-rate point above 90%, decaying toward 50 by 0.5% per day |
| Condition decay | per flight hour `−0.0002 · (1 + ageDays/maxAgeDays)`; overhaul restores to 1.0 (cost `0.08·price`, 5 days downtime). **Implementation (M6.3):** `overhaulPlane{plane}` (idle plane, condition < 1) books the cost under planes, keeps the plane on its route and grounds it as `overhaul` for `overhaulDays`; Flights sets condition to 1 when it returns. Past `maxAgeDays` a plane is unsafe: its success chance × `overAgeReliability` (0.6). |
| Maintenance / day | `upkeepDay · (1 + ageDays/maxAgeDays) · (2 − condition)` |
| Resale value | `price · (1 + 0.1·level) · depFactor · condition`, where `depFactor` is multiplied **daily** by the constant `dailyDep = 0.88^(1/365)` (stored as a literal in content) |
| Used market (M6.4) | The `usedmarket` system (after `aging`) replaces the list every `usedMarket.refreshDays` (7) with `offers` (8) planes: a uniform model, age `U(ageMin, ageMax)·maxAgeDays`, condition `U(conditionMin, conditionMax)`, level 1, `depFactor = dailyDep^age`, asking price `resale · markup` (1.15). Four draws per offer from the system's stream. A sold plane is listed too (`s<planeId>`, same price rule), keeping at most `maxOffers`, oldest dropped. `buyUsedPlane{offer}` takes the plane as listed (all seats economy) |
| Fuel price (daily) | `p' = p + θ(μ − p) + σ·μ·Z + shock`, θ = 0.05, σ = 0.02, `Z` = Irwin–Hall normal; shock chance 1%/day, size ±U(20%, 60%)·μ, decaying linearly over 20 days; `p` clamped to `[0.4μ, 3μ]`. Kept as a factor `f = p/μ` (`state.Fuel.Factor`, μ snapshotted in `Fuel.MeanCents`): `f' = f + θ((1 + shock) − f) + σZ + Δshock`, so the base reverts to the mean while the shock decays on its own. 90 daily factors are kept for the chart |
| Loan rate (annual) | `baseRate + spread(creditScore)`: ≥ 800 → +1%; 650–799 → +3%; 500–649 → +6%; 350–499 → +10%; < 350 → no new loans |
| Loan instalment (weekly) | annuity `P·r / (1 − (1+r)^−n)`, `r = annual/52`, `(1+r)^n` by repeated multiplication |
| Overdraft | negative cash accrues 25%/year, charged daily |
| Credit score (0–1000) | `100 + 350·equityRatio + 250·min(coverage, 3)/3 + max(0, 200 − 60·missed365) + 100·cashTrend`, with guarded denominators: `equityRatio = assets ≤ 0 ? 0 : clamp((assets − debt)/assets, 0, 1)`; `coverage = debtService90d == 0 ? (opProfit90d ≥ 0 ? 3 : 0) : opProfit90d / debtService90d`; `cashTrend = clamp(Δcash30d / max(|cash|, dailyRevenue30d, 100_00) + 0.5, 0, 1)` (all values in cents) |
| Net worth | `cash + Σ resale(planes) + Σ countryPrice(owned)·0.8 + Σ airport upgrade costs·0.5 − debt` |

### 7.1 New mechanics (formulas)
| Thing | Formula / rule |
|---|---|
| Season factor | `season[country][month] × Π holiday[country][date]` (generated as modifiers by the Season system from `seasons.yaml` and `holidays.yaml`). **Implementation (M5.1):** a fixed calendar (day 0 = 1 January, 365-day years). A country's tourism and business curves (by climate and hemisphere) and its holidays (by ISO2 or UN region) are mixed by its tourism/business profile into a `demand` modifier. A `businessDemand` modifier carries business seasonality ÷ that mix. Both are set daily (country scope, source `season`, expiring at the next day) **only for countries at the end of a flown route**, so the modifier count stays bounded (ADR-0005). |
| Class demand | `D_biz = D · bizShare(gdp, businessProfile) · seasonBiz`; `D_eco = D − D_biz` |
| Class reference price | `ref_eco` as before; `ref_biz = 3.5 · ref_eco` |
| Class elasticity | economy 1.5, business 0.8; business service weight ×2 |
| Market share (per class) | `A_you / (A_you + Σ A_comp_i)`; with no competitors: `min(1, A_you)` |
| Competitor price | daily: `p += 0.1(ref·(1+noise) − p)`; if your share > 60% for 7 days: undercut 5–10% (chance) |
| Direct pax per day | `min(D_class · share, seats_class_per_day)` (see §7.4 for how these are spread over flights) |
| Connecting pax | for each hub H, pairs of legs (O→H, H→D) with no direct O–D by that airline: `D_OD · 0.4 · min(share_leg1, share_leg2)`, limited to the leftover seats on both legs |
| Connecting fare | `(fare_leg1 + fare_leg2) · 0.85`, split between legs by distance ratio for revenue accounting |
| Landing rights | upfront `0.05–0.15 · countryPrice · sizeFactor`, yearly lease `0.3 · upfront`, fees ×1.5, departures/day cap by airport size |
| Seat config | `eco + 2·biz ≤ model.seatUnits`; reconfiguring costs money and takes 48 ticks of downtime. **Implementation (M5.2):** `configureSeats{plane, biz}` sets the business seats, and the rest of the seat units (model plus upgrade levels) are economy seats. It costs `reconfigureCostShare` (1%) of the list price, and the plane is `reconfig` for `reconfigureTicks` on its route. |
| Classes (M5.2) | `businessShare` runs from `businessShareMin` to `businessShareMax` by the two countries' average business profile, and the business part is also × the season's `businessDemand` (capped at the market). Each class has its own reference fare (business = `bizMultiplier` × economy), elasticity and service weight (business ×`businessMultiplier` on the non-constant part), its own shares and its own directional pools. A departure boards each class from its pool and is paid each class's fare. `openRoute` defaults both fares to the reference; `setPrice{route, priceCents?, priceBizCents?}` changes only the classes given. |

### 7.4 From daily demand to hourly flights
Demand is calculated per **day**, while flights depart per **tick**. The two are linked like this:
1. **Day start** (Demand system `OnDay`): for every market, class, airline and **direction**, compute today's **direct pool**: `min(D_class · share, scheduledSeats_class_today)`.
   - Each route has **two directional pools per day** (`from → to` and `to → from`). Planes alternate direction after each leg plus 1 turnaround tick, and the O–D demand splits 50/50 between the two directions.
   - The day is defined by the **departure tick**.
2. **Connecting itineraries are booked at day start**, after the direct pools.
   - Leftover per leg and class = scheduled seats − direct pool.
   - **Contention at a hub**: many connecting pairs `(S_i → H → S_j)` share the same leg capacity. All candidate pairs of an airline at a hub are processed in one pass:
     1. Sort by **connecting fare descending**, then `(originIATA, destIATA)`. This is realistic yield management and fully deterministic.
     2. Reserve greedily: `conn = min(connDemand, leftoverLeg1, leftoverLeg2)`, then subtract it from both legs.
     3. **Fairness cap**: no single pair may take more than 50% of a leg's leftover in the first pass. A second pass (same order) fills whatever remains.
   - The seats are **reserved on both legs**. The second leg's reservation belongs to the first departure of the second leg that is at least 1 tick after the first leg arrives, on that same day or the next.
3. **Each departure** (Flights `OnTick`) does **all of its accounting at the departure tick**:
   - The reliability roll (ok / delay / cancel), boarding, revenue, fuel and fees, and the `route_daily` counters are all booked on the **departure day**. A long-haul flight leaving at 20:00 on day *d* counts fully for day *d*.
   - The plane is then locked in `flying` until `departTick + flightTicks + delayTicks`, plus 1 turnaround tick. The UI animates it across those ticks from the `flights` entries.
   - Boarding from the direction's remaining pool:
   - `boarded = min(seatsLeft, ceil(poolRemaining / departuresRemainingToday))`. This spreads passengers evenly over the day's departures.
   - Direct passengers board first, then the reserved connecting passengers for that leg.
   - Pools are integers, and leftovers go to the last departure of the day.
4. **A cancelled flight** loses its passengers. Up to 50% are rebooked onto later departures of the same airline and route that day, if seats are free. Rebooked connecting passengers keep their second-leg reservation; otherwise both legs' reservations are released.
5. **Day end**: unused pools expire. Nothing carries over to the next day.
6. Load factor, revenue and `route_daily` analytics are summed per day from the actual boardings.

Demand is calculated **only for routes that exist** (and connecting pairs through hubs), cached per day, and recalculated on demand for previews. It is never computed for all ~500k airport pairs.

**Implementation (M3.6)**, with one fare class and no connections or background carriers yet (M5, M6):
- The **Demand** system (`sim/systems/demand`) sets `Route.Today` at day start: market shares by attractiveness (stored in `Market.LastShares`), then per direction `pool = min(round(D/2 · share), seats offered)`. The seats and departures come from `econ.Schedule`, which simulates each plane's legs for the day as if every flight went to plan. A route without today's pools gets pools for the rest of the day, pro rata, on its next tick. That happens when it is opened mid-day, on the first day, or when a plane command marks it stale. A mid-day recompute keeps the day's counters.
- The **Flights** system (`sim/systems/flights`) walks planes in ID order every tick. It lands those due (`At` = destination). An idle plane on a route departs from where it stands, or from the route's start if it stands elsewhere. A departure needs access at both ends, neither airport closed (`airportClosed`), the route not suspended (`routeSuspended`), and, for a lessee, a free slot in the day's departures cap (`LandingRight.Used`).
- Each departure draws three numbers from its own stream (`rng.For(seed, "flights", tick, planeID)`): success, delay vs. cancel, and delay length (1–3 ticks). `pSuccess = reliability(model, level) · (1 − w + w·condition) · reliability mods`.
  - It boards `min(seats, ceil(pool / departures left))`.
  - A **cancellation** costs reputation −1. The plane stays on the ground for the slot. Half of the boarded passengers go back to the pool, and nothing is paid.
  - Otherwise it books ticket revenue (×`revenue` mods, ×0.5 if delayed), fuel (`km · burn · (1 − efficiency) · fuel price · fuelPrice mods`) and the origin airport's fees. Fees are ×1.5 for a lessee; the owner gets 30% of a lessee's fees if the owner has departed from that airport itself within `activeServiceDays` (`Airport.OwnerDepartedTick`). It also applies condition wear, reputation −0.2 if delayed, and `Airline.Ops` / `Route.Today` counters.
  - The plane is busy until `depart + leg + delay + turnaround`.

**Implementation (M6.2), connecting passengers:**
- After the direct pools at day start, the Demand system walks each airline's hubs (`connect.go`). For every pair of its routes O–H and H–D with O ≠ D and no direct O–D route of its own, per class: `conn = D_OD,class · connectFactor · min(share_leg1, share_leg2)`, half per direction. `D_OD` is `econ.ClassDemand` of the O–D market; the shares are the airline's shares on the two legs today.
- Seats: each leg direction and class has `left = seats offered − direct pool`. Itineraries are served by connecting fare (descending), then (from, to, class). In a first pass none takes more than half of a leg's current leftover; a second pass fills the rest. The result is reserved on both legs as `RouteDay.ConnOut/ConnBack` (`ConnPool`: passengers and revenue per class).
- Fare: `(fare_leg1 + fare_leg2) · connectingDiscount`, split between the legs by distance. Each leg's pool carries its share as revenue.
- Flights boards connecting passengers after the direct ones, into the seats left: `min(free, ceil(pool / departures left))`, with `revenue · n / pool` of the pool's revenue (× the same revenue factor, halved when delayed). They pay origin fees per passenger like everyone else. A cancellation puts `cancelRebookShare` of them back with their revenue. `RouteDay.PaxConn` counts them (they are also in `Pax`).
- **Simplifications** (to revisit): the two legs are boarded independently (no second-leg timing), connections don't compete on the O–D market against other airlines' direct flights (the ×0.7 penalty in §7.3), and the route forecast (§7.5) covers direct passengers only.
- `Airline.Flows` (`hubFlows`) keeps today's 10 largest flows (hub, from, to, passengers) for the hub panel.

### 7.5 Route forecast and outlook (M5.4)
`econ.RouteForecast` predicts a route's **next full game day** at the fares being tried, with the same code paths the systems use, so it cannot drift from them:
- Capacity: `econ.Offer` simulates the route's planes from the current tick and counts each class's seats and departures per direction in the next day (the Demand system uses the same function for its pools).
- Passengers per class: `Σ directions min(round(D_class/2 · share_class), seats)`, with `econ.ClassDemand` (today's modifiers, incl. season) and `econ.MarketShares` against the other airlines' routes and the market's background carriers.
- Money: revenue `pax × fare`; fuel per leg as Flights books it (fuel price × `fuelPrice` mods); origin fees per passenger and landing (×1.5 for a lessee); one day of plane upkeep (× `upkeep` mods). Profit is the sum.
- It assumes every flight goes to plan (no delays, cancellations or fuel move). `bridge.TestForecastMatchesNextDay` checks passengers, revenue, fuel and fees against the played day within 5%, seat-limited and demand-limited.
- For a route not yet opened, there are no planes, so the forecast has demand and share but no seats.
- `competitors`: each other seller's fares, seats a day and economy share at the tried fares.
- `outlook` (`econ.Outlook`): 12 months from the current one, `BaseDemand × √(season_a · season_b)` on the 15th, holidays included. Events are left out: they are not known in advance.

UI: the route panel has an economy and a business fare slider (0.5–2.5× the usual fare) with the forecast updating live, the outlook bars and the competitors list; the plane panel has a seat-layout slider (`configureSeats`).

### 7.2 Content files added
`seasons.yaml`, `holidays.yaml` (by game-calendar dates), `competitors.yaml` (background carriers: name parts per region, behaviour profiles), `ai_personalities.yaml`, `difficulty.yaml`, `airline_names.yaml`, `missions/*.yaml` (templates: goal expression, parameter pickers, deadline, reward, penalty), `tutorial.yaml` (steps: textKey, highlight UI ID, `completeWhen` expression), `ads.yaml` (rewarded reward definitions as Effects/Actions).

## 7.3 AI airlines
### Principles
- **Same rules as the player.** AI airlines are full `Airline` entities. They act **only by issuing the same commands** as the player, through the same validation. There are no hidden bonuses, except an optional small cash multiplier on Hard (`difficulty.yaml`).
- **Deterministic.** The AI runs inside the simulation (WASM) with its own RNG stream per airline (`hash(seed, "ai", airlineID, tick)`), so AI behaviour replays exactly.
- **Pluggable controllers.** `Controller` is an interface (`human`, `ai`, later `remote` for multiplayer):
```go
type Controller interface { Decide(c *DecideCtx, a AirlineID) []command.Command }
```

### Decision model: utility AI
- Each AI decides **once per game day**, at a staggered hour (A1 at 02:00, A2 at 05:00, ...) to spread CPU load. It also reacts at once to urgent triggers: cash < 0, an offer received, a price war.
- **Timing**: the AI system runs **before Offers** in the tick. Its commands carry `issuedTick` and are applied at the next tick boundary.
  - The Offers system accepts a response if `issuedTick ≤ expiresTick`, so the 1-tick latency can never make an AI miss an offer.
  - Every offer lasts at least 24 ticks.
  - Urgent cash triggers act 1 tick later, which is acceptable because liquidation needs 14 days.
- **Candidate generators** propose actions:

| Generator | Examples |
|---|---|
| Expansion | buy an unowned country, lease landing rights, make a country buyout offer |
| Network | open a route from **precomputed top-K candidate pairs** (datagen keeps the 30 best destinations per airport by demand/distance), designate a hub |
| Fleet | buy new or used planes, assign, upgrade, overhaul, reconfigure seats, sell old planes |
| Pricing | adjust each route's price by ±2–10% using the route forecast (hill-climbing on profit) |
| Finance | take, repay or refinance loans; keep a cash reserve |
| Corporate | accept or decline offers, make takeover offers, choose event outcomes by expected value × risk tolerance |

- Each candidate gets a score: **score = expected profit over horizon × personality weights − risk penalty**.
  - The AI picks the best actions within its budget, up to `maxActionsPerDay`.
  - Forecasts use the same `routeForecast` as the player's UI, with **difficulty noise** added (Easy ±30%, Normal ±12%, Hard ±4%).

### Personalities (`ai_personalities.yaml`)
| Personality | Behaviour |
|---|---|
| Budget | low prices (0.75–0.9 × reference), economy-only, high load factor, older or used planes |
| Premium | high prices, more business seats, new planes, high service |
| Regional | expands within a few nearby countries first, many short routes, strong hub |
| Aggressive | fast expansion on loans, undercuts the leader, starts price wars, bids on countries |
| Conservative | low debt, high cash reserve, profitable routes only |

Each personality is a set of weights: `riskTolerance, priceBias, bizShareBias, expansionRate, debtLimit, regionFocus, reserveDays, aggression, planeAgePref`. New personalities need no code.

### Difficulty (`difficulty.yaml`)
| | Easy | Normal | Hard |
|---|---|---|---|
| AI airlines | 2 | 4 | 6 |
| Forecast noise | ±30% | ±12% | ±4% |
| Mistake chance (random suboptimal pick) | 20% | 8% | 2% |
| Max actions per day | 2 | 4 | 6 |
| Reaction delay to your price changes | 7 days | 3 days | 1 day |
| AI start cash multiplier | 0.8 | 1.0 | 1.2 |

AI home countries are picked by seed, avoiding the player's home and each other's regions.

### Market share with real competitors
- On an airport pair, the airlines competing are **every airline flying that pair** (player and AI) plus **background carriers** (the virtual competitors from rev 3, now standing in for the airlines we don't model).
- `share_i = A_i / (Σ A_airlines + Σ A_background)`, per class. Connecting passengers through a hub compete on the O–D pair against direct flights by other airlines, with a connection penalty (×0.7 attractiveness).
- Background carriers shrink on a pair when real airlines add capacity there, so the market doesn't saturate.
- **Implementation (M5.3)**, in `sim/systems/competition`, which runs before Demand:
  - **Seeding:** when a market is first flown, it gets 0–1 carriers (demand < `smallMarketPax`), 1–2, or 2–3 (≥ `bigMarketPax`), drawn from the market's own stream. Each has a quality in [`qualityMin`, `qualityMax`] and fares at ref · (1 ± `priceSpread`).
  - **Daily drift:** fares move `priceAdjust` of the way toward ref · (1 ± `priceNoise`), kept within [ref/10, ref·10].
  - **Shrinking:** weight = clamp(1 − realSeats/demand, `minWeight`, 1), where `Market.RealSeats` is the seats real airlines offer per day, set by Demand.
  - **Undercutting:** after `undercutDays` with one airline above `undercutShare`, carriers cut below that airline's fares by `undercutMin`–`undercutMax` with daily chance `undercutChance`. The player is notified.
  - A carrier's attractiveness is its price factor (class reference and elasticity) × quality × weight. `econ.MarketShares` computes `A_i / (Σ A_routes + Σ A_background)` per class; a route alone on a pair keeps `min(1, A)`.

### Country ownership and buyouts (exclusive)
- Each country has at most **one owner**. Other airlines reach its airports only through landing rights, which the owner can't block.
- The owner earns a share of **lessees'** landing fees, but **only at airports where it has run its own departures in the last 7 days**.
- Every owned country costs a **daily upkeep** (§7.0).
- Together, these stop the "toll booth" strategy of buying many cheap micro-states just for fee income.
- **Buyout offers** (any airline → owner): `offer ≥ countryValue × (1 + premium)` is accepted if:
  - `premium` depends on how important the country is to the owner: home = never sold; hub country ×1.5; otherwise 0.2–0.5, scaled by personality.
  - Financial distress lowers the premium: DISTRESS −50%, LIQUIDATION accepts any offer ≥ 0.8 × value.
  - The AI answers immediately. The player gets a prompt (an `Offer` that expires after 7 days).
- On transfer, the airports and their levels go to the buyer. The seller's existing routes there become **landing rights for 1 year** (grace period).

### Takeovers (both ways)
- **Airline valuation** = net worth + goodwill, where goodwill = 3 × average monthly route profit (last 90 days) × (reputation / 50).
- An offer is accepted when `price ≥ valuation × (1 + takeoverPremium)`. The premium is lower when the target is in DISTRESS or LIQUIDATION, or is losing money.
- **The player acquires an AI**: all of its assets, routes and debt merge into the player's airline; its brand is retired. A monopoly check blocks **any** takeover (player or AI, of any target) where the combined airline would hold **> 50% of world capacity**. World capacity is the seats per day of all real airlines; background carriers are excluded.
- **An AI offers to buy the player** only when the player is in DISTRESS or LIQUIDATION. Accepting ends the game with a **"Sold"** ending and a final score, as an alternative to restructuring.
- **AI bankruptcy**: its planes go to the used market, its countries become unowned (purchasable), and its routes close. A news event follows, plus a "Market opportunity" mission.

### Player-facing features
- **Rivals panel**: ranking by net worth, countries, routes, passengers, reputation. Per rival: personality hint, home, recent moves.
- **Map**: each airline has its own colour and pattern for owned countries; rival routes can be toggled on and off.
- **News feed**: "SkyMerid opened 4 routes in Brazil", "Price war on LHR–JFK".
- **Missions** involving rivals: "Beat Aurora Air's share on route X", "Acquire a rival".
- **Milestones**: "First takeover", "#1 airline by net worth".
- **Tutorial (M8.4)**: `content/tutorial.yaml`, a list of `{id, highlight?, completeWhen?}`; texts `tutorial.<id>.title/body`. `State.Tutorial{active, step, skipped, doneTick}` starts active in a new game (older saves decode it inactive). The `tutorial` system checks the current step's `completeWhen` every tick and moves at most one step per tick; a step without one waits for `tutorial{action: next}`. `skip` ends it, `restart` starts it again (Finance → Replay tutorial). The bridge sends it as the `tutorial` entity and the steps in the catalog; the UI card shows the step and outlines the element with `data-tutorial="<highlight>"` (map, panel, speed, tab-<name>). Facts added for it: `airline.assigned`, `airline.landingRights`, `airline.missions`, `airline.profitYesterday`. Landing rights are only explained: a lease costs most of the starting cash.
- **Milestones (M8.3)**: `content/milestones.yaml`, a list of `{id, condition, reward?}` (reward actions: cash, reputation). The `milestones` system (last, after Missions) checks each open milestone at the end of every day for the player and records it in `State.Milestones` (ID → tick), applies the reward and adds `milestones.news.reached{milestone}`. Expression facts added for them: `airline.regions` (world regions its routes touch) and `rank()` (place by net worth among airlines not bankrupt; a function, so it is only computed when used). Texts: `milestones.<id>.title/body`.

### Performance budget
AI decisions take ≤ 5 ms per airline per day in WASM on a mid-range phone, with a hard cap on candidates per generator (e.g. 50). The `Markets` index means demand is only computed for pairs that some airline actually flies.

### Bonus: the AI is the balance bot
`tools/balancebot` runs headless AI-only games (all personalities × difficulties × seeds) for 10 game years and reports bankruptcy rates, net-worth curves and dominant strategies in CI.

## 8. Bankruptcy and restructuring
```
OK → WARNING (cash<0) → DISTRESS (missed payment) → LIQUIDATION (14 days negative, auto-sell)
   → if restructuringsLeft > 0: RESTRUCTURING offer (accept = continue, decline = bankrupt)
   → else BANKRUPT (read-only save)
```
Restructuring: all debt becomes one loan (10 years, high rate); the lowest-value 50% of planes are sold; non-hub airports lose one level; reputation −30; credit score set to 250; home country and hubs are kept.

Implementation (M8.2):
- `sim/systems/status` runs at day start after Loans. It counts `negativeDays`; DISTRESS lasts `distressDays` after the last missed instalment (`missedTicks`), whatever the cash.
- LIQUIDATION (`negativeDays ≥ liquidationDays`) sells planes lowest resale value first (`sim/finance.Liquidate`) until cash ≥ 0, then drops back to OK/WARNING/DISTRESS. If cash stays negative with no planes left:
  - restructurings left, human: status `restructuring` with an offer for `restructureOfferDays`; `answerRestructuring{accept}` answers it, and an unanswered offer is accepted by default;
  - restructurings left, AI: restructures at once;
  - none left: BANKRUPT, final.
- Commands from an airline in liquidation, restructuring or bankruptcy are rejected (`errors.cmd.airline_inactive`), except `answerRestructuring`.
- UI (M8.5): a banner while WARNING/DISTRESS/LIQUIDATION; a dialog for the restructuring offer (the game pauses; Accept / Decline); a bankrupt screen (pauses; New game). The tutorial card hides while either is open. `tools/scriptsave` writes a save of a golden script after N days, for e2e tests of these states.
- Restructuring (`sim/finance.Restructure`) books a negative cash balance back to zero under `financing`; the new loan carries all debt at `restructureRate` over `restructureWeeks`. Each status change is news (`finance.news.status_changed{previous,status}`, `restructure_offer`, `restructured`, `bankrupt`).

## 9. Local saves
- `SaveStore` interface with one implementation per platform:
  - **Web**: IndexedDB.
  - **iOS/Android**: Capacitor Filesystem (the app data dir; avoids iOS WebView storage eviction).
- Snapshot = **gzip(MessagePack state)** behind a `JTSV` header (ADR-0009, ADR-0024; zstd was dropped for WASM size). A JSON export exists for debugging and bug reports.
  - Each snapshot also has metadata `{saveId, revision, tick, schemaVersion, contentVersion, deviceId, updatedAt, summary{cash, netWorth, day}}`.
- Autosave: every game day, on pause, and when the app goes to the background. Keep the last 3 rolling copies (corruption safety).
  - The Worker encodes (`sim.save()`) and posts `{kind: "save", view, buf}`; the UI thread writes it, since the Capacitor Filesystem plugin is only reachable there. Day and pause saves run in a later macrotask, after the update is posted; a background save runs at once. A save is skipped if the tick hasn't changed since the last one.
  - Both platforms share one rolling store (`web/src/platform/saves/rolling.ts`) over a flat key → bytes backend: IndexedDB on the web (in memory if it is unavailable), files under `Data/saves/` on iOS/Android. A revision is written data first, then metadata, so a half-written revision is never listed.
  - On start-up the newest save is continued. If its newest copy fails to load (`loadFailed`), the next older copy is tried. If every copy fails, a new game starts and the old copies are kept. The next revision is numbered above every kept one, so a corrupt copy is never overwritten in place.
  - `deviceId` is a UUIDv7 created on first use and kept in the same store; `saveId` is a UUIDv7 per new game. `summary.netWorth` joins the metadata with the finance systems (M3).
- Old saves are upgraded on load by versioned Go migrator funcs inside the simulation.
  - Bump `SchemaVersion` (with a migrator and a fixture) when a field changes meaning or type. A purely **additive** field whose zero value is a correct default needs no bump: older saves decode with the zero value, and `state.New` initialises every map.

## 10. Accounts and auth (server)
- **Guest**: on first launch the device generates `deviceId` and `localUserId`, and the game is fully playable offline. The first time it goes online, it registers `POST /auth/guest` → anonymous user + tokens.
- **Link**: Sign in with Apple (required on iOS if Google is offered), Google, or email + magic link.
  - **Identity is new**: it is attached to the current guest user.
  - **Identity already belongs to another user** (guest U1 on device B signs in with an Apple ID owned by U2): **merge U1 into U2** in one transaction:
    - Move U1's `saves`, `devices` and `refresh_tokens` to U2. Save IDs are UUIDv7, so they never collide, and blob keys are per save (§11), so no objects move.
    - Set `users.merged_into = U2` and `deleted_at` on U1. Revoke U1's tokens and issue tokens for U2.
    - Insert `user_aliases(alias=U1, canonical=U2)` and emit `account_merged{from, to}`. ClickHouse analytics resolve aliases through a dictionary.
    - The device then lists U2's saves. Both airlines appear, and the player picks which to continue. No save is overwritten.
  - Signing in on a new device pulls the cloud saves.
- **Tokens**: JWT access token (15 min) + rotating refresh token (stored hashed). Native tokens go in Keychain/Keystore via Capacitor Secure Storage.
- **Account deletion** (`DELETE /account`, an App Store requirement) creates a `deletion_jobs` row (an outbox) and returns 202. A worker then completes these steps, retrying until all succeed:
  1. **Object storage**: delete every object under `saves/{save_id}/` for each save of the user **and its merged aliases**.
  2. **ClickHouse**: `DELETE FROM events WHERE user_id IN (user, aliases)` (lightweight delete).
  3. **Sentry**: delete the user's data through the Sentry data-deletion API.
  4. **Postgres**: delete the user rows (cascading to identities, devices, tokens, saves) and the alias rows.
  - The job is complete only when every step has succeeded. Completion is tracked per step.

```sql
-- migrations/postgres/0001_init.up.sql
CREATE TABLE users (id UUID PRIMARY KEY, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), deleted_at TIMESTAMPTZ,
  merged_into UUID REFERENCES users(id));
CREATE TABLE user_aliases (alias UUID PRIMARY KEY, canonical UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  merged_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE deletion_jobs (id UUID PRIMARY KEY, user_id UUID NOT NULL, requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  storage_done BOOLEAN NOT NULL DEFAULT false, clickhouse_done BOOLEAN NOT NULL DEFAULT false,
  sentry_done BOOLEAN NOT NULL DEFAULT false, postgres_done BOOLEAN NOT NULL DEFAULT false,
  attempts INT NOT NULL DEFAULT 0, last_error TEXT);
CREATE TABLE identities (user_id UUID REFERENCES users(id) ON DELETE CASCADE,
  provider TEXT NOT NULL, subject TEXT NOT NULL, email TEXT, PRIMARY KEY (provider, subject));
CREATE TABLE devices (id UUID PRIMARY KEY, user_id UUID REFERENCES users(id) ON DELETE CASCADE,
  platform TEXT NOT NULL, app_version TEXT, last_seen TIMESTAMPTZ);
CREATE TABLE refresh_tokens (token_hash BYTEA PRIMARY KEY, user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  device_id UUID, expires_at TIMESTAMPTZ NOT NULL, revoked_at TIMESTAMPTZ);
CREATE TABLE saves (id UUID PRIMARY KEY, user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL, revision BIGINT NOT NULL, tick BIGINT NOT NULL,
  schema_version INT NOT NULL, content_version TEXT NOT NULL,
  summary JSONB NOT NULL,                              -- day, cash, net worth (for list + conflict UI)
  blob_key TEXT NOT NULL,                              -- object storage key: saves/{save_id}/{revision}
  blob_size INT NOT NULL, blob_sha256 BYTEA NOT NULL,  -- integrity + "unchanged" detection
  device_id UUID, updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX ON saves (user_id);
```
Save files live in **object storage**, not Postgres, which keeps the `saves` rows small and avoids TOAST bloat from frequent rewrites. **Retention of old revisions is done by the server, not by S3**:
- S3/MinIO lifecycle rules work by object age or noncurrent versions only. They can't keep "the highest 3 revisions" under a prefix.
- After a commit of revision *R*, the server enqueues deletion of `saves/{save_id}/{R−3}` (and any lower revision still present) in a `blob_gc` table processed by a background worker. So the last **3 committed revisions** are kept.
- **Uploads that are never committed** (upload-url issued and blob uploaded, but no `PUT /saves/{id}`) go to a staging prefix `staging/{save_id}/{uuid}`. A **lifecycle rule expires `staging/` after 24 h**. On commit, the server copies the staged object to `saves/{save_id}/{R}` (a server-side copy) and deletes the staged one.
```sql
CREATE TABLE blob_gc (key TEXT PRIMARY KEY, enqueued_at TIMESTAMPTZ NOT NULL DEFAULT now(), attempts INT NOT NULL DEFAULT 0);
CREATE TABLE save_quotas (user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE, max_saves INT NOT NULL DEFAULT 10);
```
```sql
```

## 11. Cloud save sync
Single player, so the protocol is simple and conflicts are explicit:
- **Skip when unchanged**: the client compares the snapshot's sha256 with the last synced hash and uploads nothing if they match.
- Upload in **3 steps**, so save bytes never pass through the API:
  1. `POST /saves/{id}/upload-url {baseRevision, sha256, size}` returns a presigned PUT URL for `staging/{save_id}/{uuid}`. It is rejected early with 409 if `baseRevision` is stale, 413 if `size > maxSaveSizeBytes`, or 429 if the user is over quota. Details below.
  2. The client PUTs the blob directly to object storage, with headers `Content-Length: size` and `x-amz-checksum-sha256: base64(sha256)`.
  3. `PUT /saves/{id}` commits `{baseRevision, uploadId, sha256, summary}`. This is a conditional update (`WHERE revision = baseRevision`). The server checks the staged object (HEAD: size and checksum) and copies it to `saves/{save_id}/{R}`.
  - If the revision matches: `revision+1`, and the new revision is returned.
  - Otherwise: return **409** with the server's metadata. The client shows "This device: Day 210, $45M / Cloud: Day 180, $30M — keep which?"
- **Abuse protection**:
  - **Size cap**: `size ≤ maxSaveSizeBytes` (remote config, default **4 MB**; typical saves are 50–500 KB).
  - **Signed headers**: the presigned `PutObject` **signs `Content-Length` and `ChecksumSHA256`** (`x-amz-checksum-sha256`), so the storage layer itself rejects uploads with a different size or hash. A client can't claim 50 KB and upload gigabytes.
  - **Short-lived URLs**: they expire after 5 minutes.
  - **Rate limit**: `upload-url` is limited per user in Redis (e.g. 30 per hour).
  - **Quotas**:
    - At most **10 saves per user** (`save_quotas.max_saves`, adjustable). Creating an 11th returns 429 `quota.saves_exceeded`, and the UI offers to delete an old save.
    - At most 3 revisions are retained per save (above).
    - Storage per user is therefore bounded at roughly 10 × 3 × 4 MB.
- **First upload of a new save** (`baseRevision = 0`):
  - Save IDs are client-generated **UUIDv7**.
  - `upload-url` checks that no row exists for the ID, or that one exists for the same user with the same sha256 (a retry).
  - The commit is an `INSERT ... ON CONFLICT (id) DO NOTHING RETURNING revision`, which creates revision 1. If no row is returned:
    - Existing row owned by the same user with the same sha256 and revision 1 → **200** (idempotent retry).
    - Owned by the same user but different → **409**.
    - Owned by another user → **403**.
- Every save operation checks `saves.user_id = caller`, and returns 403 otherwise.
- `GET /saves` lists metadata. `GET /saves/{id}` returns metadata + a presigned download URL.
- Sync triggers: app start, every 5 min of play while online, app background, manual "Sync now".
- Later (anti-cheat, for leaderboards): upload the command log; the server replays it in the same Go simulation to verify.

## 12. Analytics → ClickHouse
### Flow
1. The simulation emits gameplay events via `Track()`; the UI emits product events.
2. Both go into a durable **TelemetryQueue** on the device (IndexedDB / file), so nothing is lost offline.
3. When online, the client sends batches: `POST /telemetry` (≤500 events, gzip). Each event has a client-generated `event_id`.
4. **Idempotent retries**:
   - Each client batch has a stable `batch_id` (UUIDv7). The batch's composition is persisted in the local queue, so a retry sends the identical batch.
   - The API runs `SET NX tlm:{user_id}:{batch_id}` in Redis (TTL 48 h). If the key already exists, it returns **202 without publishing**. If the publish fails, it deletes the key.
   - The ingestor also skips messages whose `batch_id` is in `ing:{batch_id}` (set after a successful insert, TTL 48 h). This covers requeues that rebuild ClickHouse batches with a different composition (and so a different dedup token).
   - Both guards matter because materialized views count rows **at insert time**, before ReplacingMergeTree merges, so `sum()` rollups would double-count duplicates.
   - Remaining risk: a crash between the ClickHouse insert and setting the Redis key. It's rare and accepted; exact figures use `uniqExact(event_id)` on raw events.
5. The API checks the Redis rate limit, then validates and enriches each event (user_id, geo country from IP, received_at, then drops the IP).
6. The API publishes the batch to **RabbitMQ** (`telemetry.events`, a durable **quorum queue**, persistent messages, **publisher confirms**). It returns **202 only after the confirm**, so the client deletes its local copy only when the events are safe.
7. The **ingestor** service (`cmd/ingestor`) consumes with prefetch about 10k:
   - It builds one ClickHouse batch per ~5 s or 10k events (clickhouse-go v2 native batch), using `insert_deduplication_token` = hash of the message IDs.
   - It acks the messages (`multiple=true`) **only after** ClickHouse accepts the insert.
   - On a failed insert: nack + requeue, with exponential backoff.
   - Malformed messages go to the dead-letter exchange → `telemetry.dlq`, where they can be inspected and replayed.
8. Delivery is **at-least-once**. Duplicates are removed by `event_id` (ReplacingMergeTree) plus the insert dedup token (`non_replicated_deduplication_window` on single-node ClickHouse).
9. If ClickHouse is down, events wait in RabbitMQ, which has queue length and disk limits with alerting. If RabbitMQ is down, the API returns 503 and clients keep events in their local queue and retry later. **No data loss in either case.**
10. The API and ingestor scale separately. Publishing sits behind a `Sink` interface, which has an in-memory implementation for tests and local dev.

### Event catalog (v1)
- **Product**: `app_open`, `session_start`, `session_end{duration}`, `screen_view{screen}`, `tutorial_step{step}`, `account_linked{provider}`, `sync_conflict{resolution}`, `consent_changed`.
- **Gameplay**: `game_started{home}`, `country_bought{iso, price}`, `airport_built/upgraded{iata, level}`, `plane_bought/sold/upgraded/overhauled{model, level, age, value, used}`, `route_opened{from, to, km, price}`, `price_changed{route, old, new, refPrice}`, `route_daily{route, flights, pax, loadFactor, revenue, cost}` (aggregated daily, **not per flight**), `event_presented/choice/outcome{eventId, choice, outcome}`, `loan_taken/repaid/missed{amount, rate}`, `status_changed{from, to}`, `bankrupt{day, netWorthPeak}`, `milestone_reached{id}`, `daily_snapshot{cash, netWorth, debt, routes, planes, reputation, fuel}`.

### Schema
- Frequently filtered fields are **typed columns**, not Map lookups. Rare fields stay in the Maps.
- **Codecs** keep storage small.
- **Raw events are kept 90 days**; dashboards read **rollups** kept 2 years.
```sql
-- migrations/clickhouse/0001_events.up.sql
CREATE TABLE events (
  event_id        UUID                     CODEC(ZSTD(1)),
  event_name      LowCardinality(String),
  ts              DateTime64(3, 'UTC')     CODEC(Delta, ZSTD(1)),   -- client time
  received_at     DateTime64(3, 'UTC')     CODEC(Delta, ZSTD(1)),
  event_date      Date MATERIALIZED toDate(ts),
  user_id         UUID,
  device_id       UUID                     CODEC(ZSTD(1)),
  session_id      UUID                     CODEC(ZSTD(1)),
  save_id         UUID                     CODEC(ZSTD(1)),
  platform        LowCardinality(String),        -- web | ios | android
  app_version     LowCardinality(String),
  content_version LowCardinality(String),
  geo_country     LowCardinality(String),
  game_day        UInt32                   CODEC(Delta, ZSTD(1)),
  -- hot gameplay fields as typed columns (0 / '' when not applicable, no Nullable)
  route_id        String                   CODEC(ZSTD(1)),
  ref_id          LowCardinality(String),  -- eventId / missionId / modelId / milestone / screen
  amount_cents    Int64                    CODEC(T64, ZSTD(1)),     -- price, revenue, cost, loan
  value           Float64                  CODEC(Gorilla, ZSTD(1)), -- load factor, fps, ms
  props           Map(LowCardinality(String), String)  CODEC(ZSTD(3)),
  metrics         Map(LowCardinality(String), Float64) CODEC(ZSTD(3))
) ENGINE = ReplacingMergeTree(received_at)          -- removes duplicates from retries
PARTITION BY toYYYYMM(event_date)
ORDER BY (event_name, event_date, user_id, event_id)
TTL event_date + INTERVAL 90 DAY;

-- daily active users (pre-aggregated)
CREATE TABLE dau (day Date, platform LowCardinality(String), users AggregateFunction(uniq, UUID))
ENGINE = AggregatingMergeTree ORDER BY (day, platform);
CREATE MATERIALIZED VIEW dau_mv TO dau AS
SELECT toDate(ts) AS day, platform, uniqState(user_id) AS users FROM events
WHERE event_name = 'session_start' GROUP BY day, platform;

-- route economics per day (balance dashboards)
CREATE TABLE route_daily_agg (day Date, platform LowCardinality(String), content_version LowCardinality(String),
  routes AggregateFunction(uniq, String), revenue SimpleAggregateFunction(sum, Int64),
  load_factor AggregateFunction(quantiles(0.5, 0.9), Float64))
ENGINE = AggregatingMergeTree ORDER BY (day, platform, content_version) TTL day + INTERVAL 2 YEAR;
CREATE MATERIALIZED VIEW route_daily_mv TO route_daily_agg AS
SELECT toDate(ts) AS day, platform, content_version, uniqState(route_id) AS routes,
  sum(amount_cents) AS revenue, quantilesState(0.5, 0.9)(value) AS load_factor
FROM events WHERE event_name = 'route_daily' GROUP BY day, platform, content_version;

-- event / investment outcomes
CREATE TABLE event_outcomes_agg (day Date, ref_id LowCardinality(String), choice LowCardinality(String),
  outcome LowCardinality(String), n SimpleAggregateFunction(sum, UInt64))
ENGINE = AggregatingMergeTree ORDER BY (day, ref_id, choice, outcome) TTL day + INTERVAL 2 YEAR;
CREATE MATERIALIZED VIEW event_outcomes_mv TO event_outcomes_agg AS
SELECT toDate(ts) AS day, ref_id, props['choice'] AS choice, props['outcome'] AS outcome, count() AS n
FROM events WHERE event_name = 'event_outcome' GROUP BY day, ref_id, choice, outcome;
```
- More rollups follow the same pattern: economy progression per game day (net-worth percentiles), retention cohorts, client performance by app version, ad funnel.
- **Rule: Grafana dashboards read only rollup tables**, never raw `events`. Raw events are for ad-hoc analysis within 90 days.
- **Sampling**: `client_perf` events are sent by 10% of sessions (the rate is a remote config value) and are already aggregated on the client. All gameplay and product events are 100%.

### Dashboards (Grafana)
- **Product**: DAU/MAU, D1/D7/D30 retention, session length, platform split, tutorial funnel.
- **Balance**: time to first route, net-worth curve by game day, bankruptcy rate and day, loan usage, chosen price vs. reference price, event accept rates and outcomes, most profitable models/routes.

Added events: `ai_action{airline, personality, action}` (sampled), `rival_ranked{rank}` (daily), `buyout_offer{from, to, iso, price, accepted}`, `takeover{acquirer, target, price}`, `game_ended{ending: bankrupt|sold}`, `ad_offered/shown/rewarded/failed{placement, reward}`, `interstitial_shown`, `mission_offered/accepted/completed/failed{template}`, `tutorial_step/skipped`, `hub_designated`, `landing_rights_leased/expired`, `seat_config_changed`, `competitor_price_war`, `restructured`, `flag_exposure{flag, variant}` (for A/B analysis).

### Privacy
- Consent on first launch uses **Google UMP** (the GDPR/CMP consent form AdMob requires) together with analytics consent.
- iOS shows the **App Tracking Transparency** prompt before personalised ads; if declined, ads are non-personalised.
- No email, name or IP in ClickHouse; `user_id` is pseudonymous.
- Account deletion → `DELETE FROM events WHERE user_id IN (user, aliases)` (lightweight delete), run by the deletion job (§10).
- **Account merges**: a `user_aliases` ReplacingMergeTree table, synced from Postgres, backs a dictionary. Retention and funnel queries use `dictGetOrDefault('user_alias', 'canonical', user_id, user_id)`.

## 13. Server API
```
POST /auth/guest | /auth/apple | /auth/google | /auth/email/start | /auth/email/verify
POST /auth/refresh            DELETE /account
GET  /saves                   GET /saves/{id} (meta + presigned download)   DELETE /saves/{id}
POST /saves/{id}/upload-url   (size cap, signed Content-Length + SHA-256, 5 min, quota)   PUT /saves/{id} (commit revision)
POST /telemetry               (batch, idempotent by event_id)
GET  /content/latest          (version check; bundle download later)
GET  /config?platform=&appVersion=&locale=   (remote config + flags, ETag-cached)
POST /ads/reward/verify       (AdMob server-side verification callback, later)
GET  /healthz
```
The server is stateless, so it scales horizontally.
- **Redis** handles rate limits: a token bucket per user/device/IP for `/telemetry`, `/auth/*` and `upload-url`. It also caches `/config`, with a 30 s TTL plus invalidation on update.
- **CDN caching**:
  - `/content/{version}` is immutable (`Cache-Control: max-age=31536000, immutable`).
  - `/config` is cached on the CDN for 60 s and varies by platform and app version. Per-user flag buckets are computed **on the client** from `hash(flagKey+userId)`, so the response can be shared and cached.

## 14. Frontend and mobile
- **Map rendering in layers**, all sharing one `d3-geo` projection and pan/zoom transform:
  1. **SVG base layer**: country shapes **pre-projected by `datagen`** (Natural Earth I projection, 1000-unit-wide viewBox) into compact SVG path strings with relative coordinates rounded to 0.1 unit (`content/world/map/world-110m.json` ≈ 27 KB gzip, `world-50m.json` ≈ 134 KB gzip). Because paths are pre-projected, TopoJSON and runtime projection are not needed. Two detail levels: world zoom and regional zoom. The layer also has ownership fill plus a **pattern or outline** for owned/leased (colour-blind safe), airport dots. Changes rarely; used for click hit-testing.
  2. **Canvas overlay**: route arcs (great-circle) and **moving planes**, redrawn with `requestAnimationFrame`.
     - DPR-aware sizing.
     - Viewport culling.
     - Capped at 30 fps on mobile and in low-power mode; stops when paused and nothing is moving.
     - Planes are hit-tested through a quadtree.
  3. **HTML layer**: labels, tooltips and selection popups.
- **Layout**: responsive. Desktop has a side panel; mobile has a bottom sheet plus a tab bar (Map · Fleet · Routes · Finance · Offers). Touch targets ≥ 44 px.
- **Platform adapter** (`src/platform/`): storage, secure tokens, sign-in, haptics, lifecycle. The web implementation and Capacitor plugins share one interface.
- **Capacitor plugins**: App, Filesystem, Preferences, Haptics, Local Notifications (e.g. "Your loan payment is due" when you return), Sign in with Apple, Google Auth, Secure Storage.
- **Game UI (M4)** (`web/src/ui`, `web/src/map`):
  - A top bar shows the day, cash and speed. The map sits beside a side panel (desktop) or under a bottom sheet (≤ 800 px wide). A tab bar switches between Map (selection), Fleet, Routes and Finance.
  - Panels: country (buy), airport (open, upgrade, lease or end landing rights, open a route with a forecast), route (per-class fare sliders with live forecast, 12-month outlook, competitors, planes, close), plane (seat layout, move, take off route, sell), fleet (buy models from the catalog) and finance (today's ledger, net worth, 14-day operating bars).
  - Every action button asks the simulation for a **quote** (`useQuote`: the command is validated and dry-run), so it shows the exact cost, or is disabled with the error text.
  - Map performance: only airports inside the visible area are drawn. Taps select the **nearest** drawn airport within 12 px, with the player's own airports winning ties; dots take no pointer events, so close airports like LHR and LTN can both be picked. Theme colours for the canvas are read at most once a second. Quotes refresh once per game day and after a command applies, not on every cash change.
  - Accessibility: ownership has patterns as well as colours (hatch for yours, dots for rivals, dashed rival routes, striped loss bars). Dark mode follows the system. The welcome panel links to the home country and hub, so everything is reachable without the map. Controls have labels for screen readers.
  - The map covers its element (`xMidYMid slice`). Pan and zoom are limited to the visible rectangle, and selections are centred above the bottom sheet on phones.
  - World data and the simulation's i18n catalog (`content/i18n/en.json`, e.g. plane names and errors) load into the UI.
- **Performance budget**: ≤ 300 map paths visible, `requestAnimationFrame` plane animation, simulation off the main thread.

## 15. Testing
- Simulation: formula unit tests, golden tests (seed + commands → state hash), and the balance bot over 5 game years.
  - Golden scripts (`sim/script/scripts/*.json`) declare the new-game choices, the days to run and timed steps. A step queues a command or, with `saveReload`, saves and continues from the loaded save. They run natively and as WASM (`make determinism`).
  - Scenario scripts check outcomes as well as hashes, through `script.Play`, which returns the final game and any rejected commands:
    - `first_route_profit` is the M3 exit check. A UK starter kit opens LHR–EDI with its one plane, and every day from day 1 has a positive operating result.
    - `overextended` spends its cash on unused assets. It loses money every day, goes into overdraft once its home country is idle, and pays interest.
  - `save_reload` is the M2 exit check: a 30-day game at 4x with save round trips. A test also reruns every script with a save and reload at the start of each day and requires the same day hashes.
  - Save compatibility: every schema version has a committed save in `sim/save/testdata/schemaN.save` that must still load, and every older version has a migrator. Bumping `SchemaVersion` without both fails CI.
- Content validator in CI: IDs, references, chances sum to 1, expressions compile.
- Server: integration tests against real Postgres/ClickHouse (testcontainers).
- Mobile: Playwright on the web build; occasional device testing.
  - `make e2e` (`web/e2e/m3-loop.mjs`) starts Vite and plays the M3 loop in Chromium by mouse (desktop) and by touch (Pixel 7 profile): open a second airport, open a route from the hub, assign the plane, see ticket revenue. It fails on any console error. It also measures the frame rate on the phone profile with the CPU throttled 4× while planes fly and the map is panned, and requires at least 30 fps.

## 16. Implementation plan
| # | Milestone | Done when |
|---|---|---|
| M0 | Monorepo scaffold, wasm build, Vite, Capacitor shell, docker-compose (PG, CH, Prometheus, Grafana), Sentry wiring, i18n skeleton, CI with determinism check | `make dev` runs the web app with a stub simulation |
| M1 | datagen: countries, about 1,000 airports, stats, localized names, seasons/holidays → content.json | content validates |
| M2 | Simulation core + WASM bridge + Worker + local saves | new game / tick / save / load in browser |
| M3 | Countries, landing rights, airports, planes, routes, flights, fuel | profit loop works |
| M4 | Map UI (SVG + canvas layers) + responsive panels | playable on web and phone browser |
| M5 | Seat classes, pricing per class, competitors + market share, forecast, seasons | price decisions matter |
| M6 | Hubs + connecting passengers, aging, overhaul, used market | network strategy |
| M7 | Effects engine, 8 events + 3 investments, missions | |
| M8 | Loans, credit, restructuring/bankruptcy, milestones, finance charts, tutorial | single-player loop complete |
| M8.5 | **AI airlines**: controller interface, utility AI, 5 personalities, difficulty, multi-airline markets, country buyouts, takeovers, rivals panel, news feed, AI-driven balance bot | **offline MVP complete** |
| M9 | Server: auth, cloud sync (object storage + presigned URLs), remote config + flags, Redis rate limits, CDN | cross-device play, flags live |
| M10 | Telemetry queue, RabbitMQ + ingestor, ClickHouse + rollups, Prometheus metrics + alerts, Grafana dashboards | metrics + alerts live |
| M11 | AdMob rewarded/interstitial, UMP/ATT consent, iOS/Android builds, beta | apps in testers' hands |

## 17. Ads
- `AdsService` interface in `src/platform/`: `isAvailable(placement)`, `showRewarded(placement) → result`, `showInterstitial()`.
  - Capacitor implementation: `@capacitor-community/admob`.
  - Web / offline implementation: a no-op stub (buttons hidden).
- **Rewards are applied through the simulation as commands** (`{type: "adReward", rewardId}`), so they become normal Effects/Actions and stay deterministic and replayable.
- Pacing rules come from remote config (`ads.interstitial.minIntervalSec`, `ads.rewarded.dailyCap`, placement on/off).
- Never during the tutorial, a decision prompt or the first session.
- Later: server-side verification of rewarded ads (`/ads/reward/verify`) if cheating matters (e.g. leaderboards).

## 18. Remote config and feature flags
- **Model** (Postgres):
```sql
CREATE TABLE config_params (key TEXT PRIMARY KEY, value JSONB NOT NULL, description TEXT, updated_at TIMESTAMPTZ DEFAULT now());
CREATE TABLE feature_flags (key TEXT PRIMARY KEY, enabled BOOLEAN NOT NULL DEFAULT false,
  variants JSONB,            -- e.g. [{"name":"A","weight":50},{"name":"B","weight":50}]
  rules JSONB,               -- targeting: platform, minAppVersion, locale, geo_country, user percentage
  sim_affecting BOOLEAN NOT NULL DEFAULT false, updated_at TIMESTAMPTZ DEFAULT now());
```
- **Assignment** is stable: `bucket = hash(flagKey + userId) % 100`, the same on every device.
- **Client**:
  - Bundled `defaults.json`, so the app works offline on first launch.
  - Fetches `/config` with an ETag on start and every 30 min; the cache is stored locally.
  - UI flags apply immediately.
  - **Sim-affecting** values (balance overrides, new mechanics) are applied only at a new game or day boundary, through a `setConfig` command, and are **recorded in the save** to keep determinism.
- Every exposure emits `flag_exposure`, so A/B results can be analysed in ClickHouse.
- **Admin**: SQL or a small protected admin API first; an admin UI later. A Redis cache can be added in front when traffic needs it.
- Also carries `minAppVersion` (force-update prompt) and `contentVersion` (download a new content bundle).

## 19. Localization
- **No hardcoded strings.** UI and content reference keys (`nameKey`, `textKey`).
  - The simulation emits notifications as `{key, params}`, never as finished text.
- Files: `web/src/i18n/{locale}.json` (UI) and `content/i18n/{locale}.json` (events, missions, tutorial). Both use ICU MessageFormat (plurals, gender, select).
- Numbers, currency (the in-game $), dates and the game calendar are formatted with `Intl.*` for the active locale.
- **Country and city names** use localized fields from Natural Earth and OurAirports, with English as the fallback.
- CI: missing-key check and an **en-XA pseudo-locale** build (longer strings, accents) to catch layout overflow.
- Layout uses logical CSS properties, so RTL (Arabic, Hebrew) is possible later.
- Launch locales: English first. More are added through a translation platform (e.g. Crowdin / Weblate) without code changes.

## 20. Crash and error reporting (Sentry)
- **App**: `@sentry/capacitor` covers JS errors, native crashes (iOS/Android), ANRs and performance traces (sampled).
- **Simulation (WASM)**: the bridge recovers Go panics and reports them to Sentry with context: `seed`, `tick`, `schemaVersion`, `contentVersion`, active flags, and the **last 200 commands**. Because the simulation is deterministic, the bug can be reproduced exactly from the last save plus those commands.
- **Server**: `sentry-go` middleware, request tracing, with panics captured.
- **Releases** are tagged `appVersion+contentVersion`. CI uploads source maps and dSYM/ProGuard mappings.
- **Privacy**: user ID only (pseudonymous), no email or IP; respects the consent choice; `beforeSend` scrubbing.
- Alerts on new issues and crash-free rate drops; the release health dashboard is used to gate store rollouts (staged rollout %).

## 21. Technical metrics (Prometheus + Grafana)
**Split of responsibilities**:
- Prometheus: system health. Low-cardinality time series, alerting.
- ClickHouse: per-user and per-event analytics.
- Sentry: errors and crashes.
- Grafana shows all three: Prometheus and ClickHouse as data sources, with links out to Sentry.

### Server instrumentation (`prometheus/client_golang`, `/metrics` on a separate internal port)
| Metric | Type | Labels |
|---|---|---|
| `http_requests_total` | counter | `route` (template, not raw path), `method`, `status` |
| `http_request_duration_seconds` | histogram | `route`, `method` |
| `auth_logins_total` | counter | `provider`, `result` |
| `save_sync_total` | counter | `result` (ok, conflict, error) |
| `save_size_bytes` | histogram | — |
| `telemetry_events_received_total` | counter | `platform` |
| `telemetry_events_dropped_total` | counter | `reason` |
| `telemetry_publish_duration_seconds` | histogram | — (includes publisher confirm) |
| `telemetry_publish_errors_total` | counter | `reason` |
| `ingestor_batch_size` | histogram | — |
| `ingestor_messages_total` | counter | `result` (inserted, requeued, dead_lettered) |
| `ingestor_lag_seconds` | gauge | — (now − oldest unacked received_at) |
| `ratelimit_rejected_total` | counter | `endpoint` |
| `save_upload_url_total` | counter | `result` |
| `clickhouse_insert_duration_seconds` | histogram | `table` |
| `clickhouse_insert_errors_total` | counter | `table` |
| `config_requests_total` | counter | `cache` (hit, 304, miss) |
| `db_pool_*` | gauges | via `pgx` pool stats collector |
| Go runtime | standard | `go_*`, `process_*` |

Rule: **no user IDs, save IDs or raw paths as labels**, to keep cardinality bounded.

### Infrastructure exporters
- RabbitMQ's built-in `rabbitmq_prometheus` plugin (port 15692): queue depth, unacked messages, publish/deliver rates, consumers
- `redis_exporter`
- MinIO/S3 metrics endpoint
- `postgres_exporter`
- ClickHouse's built-in Prometheus endpoint (`<prometheus>` config, port 9363)
- `node_exporter` / cAdvisor for host and containers
- Grafana's own metrics

### Client-side technical metrics
- Prometheus can't scrape phones. Clients send technical metrics in the same telemetry batch as analytics, as aggregated `client_perf` events: `fps_p50/p95`, `tick_duration_ms_p95`, `wasm_load_ms`, `save_duration_ms`, `memory_mb`.
  - These land in ClickHouse.
  - The server also aggregates them into Prometheus histograms labelled by `platform` and `app_version`, for live dashboards.
- Sentry Performance covers detailed traces.

### Dashboards (provisioned as code in `deploy/grafana/`)
1. **API overview**: RPS, error rate, p50/p95/p99 latency per route.
2. **Sync and auth**: sync conflicts, failures, login success by provider.
3. **Telemetry pipeline**: received → published → queue depth → inserted / requeued / DLQ, ingestor lag, ClickHouse insert latency.
4. **Databases**: Postgres connections, slow queries, replication; ClickHouse parts, merges, query time.
5. **Client performance**: fps, tick time and WASM load time by platform and app version.
6. **Infrastructure**: CPU, memory, disk, containers.

### Alerts (Alertmanager → e.g. email, Slack or Telegram)
| Alert | Condition |
|---|---|
| API error rate | 5xx > 2% for 5 min |
| API latency | p95 > 500 ms for 10 min |
| Telemetry backlog | `telemetry.events` depth growing for 15 min, or `ingestor_lag_seconds` > 300 |
| Ingestor down | no consumers on `telemetry.events` for 2 min |
| Dead letters | `telemetry.dlq` depth > 0 |
| RabbitMQ resources | memory or disk alarm raised |
| Publish failures | `telemetry_publish_errors_total` rate > 0 for 5 min |
| ClickHouse inserts failing | `clickhouse_insert_errors_total` rate > 0 for 5 min |
| Sync conflicts spike | conflict ratio > 10% (likely a client bug) |
| Postgres | connections > 80% of max, or exporter down |
| Target down | any `up == 0` for 2 min |
| Disk | < 15% free |

### Deployment
`deploy/docker-compose.yml` adds `rabbitmq`, `redis`, `minio`, `ingestor`, `prometheus`, `alertmanager`, `grafana`, `postgres_exporter`, `redis_exporter` and `node_exporter`. The Prometheus scrape config, alert rules and Grafana dashboards/data sources are all versioned in the repo.
