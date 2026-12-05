// Package state holds the serializable simulation state (TECH_DESIGN §4).
//
// The player is one airline among several (ADR-0020). Ownership lives on world
// entities (Country.OwnerID, Route.AirlineID, ...). Maps are for lookup only:
// game logic iterates sorted keys (ADR-0006), using SortedKeys.
//
// Money is int64 cents. Entity IDs are allocated deterministically by NewID.
package state

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
)

// TicksPerDay is the number of ticks (game hours) in a game day.
const TicksPerDay = 24

// SchemaVersion is the current save schema version. Bump it with a migrator in
// sim/save when the shape of State changes.
const SchemaVersion = 3

// PlayerID is the human player's airline.
const PlayerID AirlineID = "P"

// AirlineID identifies an airline: "P" for the player, "A1".."A6" for AI airlines.
type AirlineID string

// ID identifies a plane, route, loan, offer or other created entity.
type ID string

// State is the complete game state.
type State struct {
	Version    int    `json:"version"`
	Seed       uint64 `json:"seed"`
	Tick       int64  `json:"tick"`
	Speed      int    `json:"speed"`
	Difficulty string `json:"difficulty"` // easy | normal | hard
	NextID     int64  `json:"nextId"`

	Airlines      map[AirlineID]*Airline   `json:"airlines"`
	Countries     map[string]*Country      `json:"countries"`     // ISO2 → ownership (only countries with state)
	Airports      map[string]*Airport      `json:"airports"`      // IATA → runtime state (only changed airports)
	LandingRights map[string]*LandingRight `json:"landingRights"` // LandingRightKey(airline, IATA)
	Planes        map[ID]*Plane            `json:"planes"`
	Routes        map[ID]*Route            `json:"routes"`
	Markets       map[string]*Market       `json:"markets"` // MarketKey(a, b)
	Loans         map[ID]*Loan             `json:"loans"`
	Offers        map[ID]*Offer            `json:"offers"`
	Missions      map[ID]*Mission          `json:"missions"`
	Pending       map[ID]*PendingEvent     `json:"pending"`
	Modifiers     map[string]*Modifier     `json:"modifiers"` // by Modifier.ID

	Fuel           Fuel              `json:"fuel"`
	UsedMarket     UsedMarket        `json:"usedMarket"`
	News           []News            `json:"news,omitempty"`      // newest last, at most events.newsKept
	BoardTick      int64             `json:"boardTick,omitempty"` // when the mission board next refreshes
	Milestones     map[string]int64  `json:"milestones"`          // milestone ID → tick achieved
	Tutorial       Tutorial          `json:"tutorial"`            // the player's tutorial (M8.4)
	ConfigSnapshot map[string]string `json:"configSnapshot"`      // simulation-affecting remote config (ADR-0006)
}

// Tutorial is the player's progress through content/tutorial.yaml. A new game
// starts it active at step 0; saves from before M8.4 decode it inactive.
type Tutorial struct {
	Active  bool  `json:"active,omitempty"`
	Step    int   `json:"step"`               // index of the current step
	Skipped bool  `json:"skipped,omitempty"`  // ended by skipping rather than finishing
	DoneAt  int64 `json:"doneTick,omitempty"` // tick it ended (finished or skipped)
}

// Next moves to the following of steps steps, finishing after the last.
func (t *Tutorial) Next(steps int, tick int64) {
	t.Step++
	if t.Step >= steps {
		t.Finish(false, tick)
	}
}

// Finish ends the tutorial, finished or skipped.
func (t *Tutorial) Finish(skipped bool, tick int64) {
	t.Active, t.Skipped, t.DoneAt = false, skipped, tick
}

// Airline controllers.
const (
	ControllerHuman = "human"
	ControllerAI    = "ai"
)

// Airline is one airline, human or AI.
type Airline struct {
	ID                 AirlineID `json:"id"`
	Name               string    `json:"name"`
	Color              string    `json:"color"`
	Controller         string    `json:"controller"`            // human | ai
	Personality        string    `json:"personality,omitempty"` // AI only, content ID
	Home               string    `json:"home"`                  // ISO2
	CashCents          int64     `json:"cashCents"`
	Reputation         float64   `json:"reputation"` // 0..100
	CreditScore        int       `json:"creditScore"`
	Status             string    `json:"status"` // ok | warning | distress | liquidation | bankrupt
	RestructuringsLeft int       `json:"restructuringsLeft"`
	Hubs               []string  `json:"hubs"` // IATA, sorted
	// NegativeDays counts the consecutive day starts with negative cash.
	NegativeDays int `json:"negativeDays,omitempty"`
	// RestructureTick is when an open restructuring offer is taken by default.
	RestructureTick int64 `json:"restructureTick,omitempty"`
	// MissedTicks are the ticks of missed loan instalments in the last 365 days
	// (credit score).
	MissedTicks []int64 `json:"missedTicks,omitempty"`
	// EventTicks is when each event last fired for this airline (cooldowns).
	EventTicks map[string]int64 `json:"eventTicks,omitempty"`
	// Today is today's money flow by ledger category (Cat*), in cents: income
	// positive, costs negative. The Economy system closes it into the daily history.
	Today map[string]int64 `json:"today,omitempty"`
	// Ops counts today's departures by outcome, for reputation drift.
	Ops Ops `json:"ops"`
	// History holds the closed days, oldest first, at most HistoryDays.
	History []DaySummary `json:"history,omitempty"`
	// Flows are today's largest connecting flows through the airline's hubs
	// (M6.2), at most MaxFlows, by passengers.
	Flows []HubFlow `json:"hubFlows,omitempty"`
}

// MaxFlows is how many connecting flows an airline keeps for the UI.
const MaxFlows = 10

// HubFlow is the connecting passengers reserved today between two airports
// through a hub, both directions, all classes.
type HubFlow struct {
	Hub  string `json:"hub"`
	From string `json:"from"`
	To   string `json:"to"`
	Pax  int    `json:"pax"`
}

// HistoryDays is how many closed days an airline keeps for the finance charts.
const HistoryDays = 365

// DaySummary is one closed day of an airline's finances.
type DaySummary struct {
	Day            int64            `json:"day"`
	Flows          map[string]int64 `json:"flows"`          // by ledger category
	OperatingCents int64            `json:"operatingCents"` // every flow except CatInvest
	CashCents      int64            `json:"cashCents"`      // at the end of the day
	NetWorthCents  int64            `json:"netWorthCents"`  // at the end of the day
	Ops            Ops              `json:"ops"`
}

// Ops counts an airline's departures in a day.
type Ops struct {
	Flights   int `json:"flights"`
	OnTime    int `json:"onTime"`
	Delayed   int `json:"delayed"`
	Cancelled int `json:"cancelled"`
}

// Airline statuses (TECH_DESIGN §8).
const (
	StatusOK          = "ok"
	StatusWarning     = "warning"
	StatusDistress    = "distress"
	StatusLiquidation = "liquidation"
	StatusRestructure = "restructuring" // a restructuring offer waits for the airline's answer
	StatusBankrupt    = "bankrupt"
)

// Ledger categories for Airline.Today and the finance charts. CatInvest holds
// purchases and sales of assets; every other category is operating, and their
// sum is the day's operating profit.
const (
	CatInvest    = "invest"    // buying countries, planes and landing rights; opening and upgrading airports; selling planes
	CatCountries = "countries" // country upkeep
	CatAirports  = "airports"  // airport upkeep
	CatLeases    = "leases"    // yearly landing-rights leases
	CatPlanes    = "planes"    // plane upkeep
	CatInterest  = "interest"  // overdraft interest
	CatTickets   = "tickets"   // ticket revenue
	CatFuel      = "fuel"      // fuel for flights
	CatFees      = "fees"      // airport fees paid
	CatFeeShare  = "feeShare"  // the owner's share of other airlines' fees
	CatEvents    = "events"    // event and investment costs and payouts, mission rewards
	CatFinancing = "financing" // loans taken (+) and principal repaid (−); not operating
)

// TicksPerYear is the length of a lease year (365 game days).
const TicksPerYear = 365 * TicksPerDay

// Book changes the airline's cash by cents (negative for a cost) and records it
// under a ledger category. Every change to an airline's cash goes through Book.
func (a *Airline) Book(category string, cents int64) {
	a.CashCents += cents
	if a.Today == nil {
		a.Today = map[string]int64{}
	}
	a.Today[category] += cents
}

// Country is the ownership state of a country. Countries absent from the map are unowned.
type Country struct {
	ISO2          string    `json:"iso2"`
	OwnerID       AirlineID `json:"ownerId"`
	PurchasedTick int64     `json:"purchasedTick"`
}

// Airport is the runtime state of an airport that differs from its content
// defaults (TECH_DESIGN §4: an untouched airport runs at its base level).
type Airport struct {
	IATA  string `json:"iata"`
	Level int    `json:"level"`
	// Active means the country owner has opened the airport for operations
	// (M3.3); an active airport costs upkeep. Lessees need landing rights instead.
	Active bool `json:"active,omitempty"`
	// InvestedCents is what owners have spent on upgrades here; half of it counts
	// toward the owner's net worth.
	InvestedCents int64 `json:"investedCents,omitempty"`
	// OwnerDepartedTick is the last tick the country owner had a departure here
	// (0 = never); the owner's fee share needs one in the last activeServiceDays.
	OwnerDepartedTick int64 `json:"ownerDepartedTick,omitempty"`
}

// LandingRight lets a non-owner fly from an airport.
type LandingRight struct {
	AirlineID        AirlineID `json:"airlineId"`
	IATA             string    `json:"iata"`
	YearlyLeaseCents int64     `json:"yearlyLeaseCents"`
	ExpiresTick      int64     `json:"expiresTick"`
	DeparturesCap    int       `json:"departuresCap"`
	UsedDay          int64     `json:"usedDay,omitempty"` // day of Used
	Used             int       `json:"used,omitempty"`    // departures from here on UsedDay
}

// Plane states.
const (
	PlaneIdle     = "idle"
	PlaneFlying   = "flying"
	PlaneOverhaul = "overhaul"
	PlaneReconfig = "reconfig"
)

// Plane is one owned aircraft.
type Plane struct {
	ID         ID        `json:"id"`
	AirlineID  AirlineID `json:"airlineId"`
	ModelID    string    `json:"modelId"`
	Level      int       `json:"level"`
	AgeDays    int       `json:"ageDays"`
	Condition  float64   `json:"condition"` // 0..1
	DepFactor  float64   `json:"depFactor"` // value depreciation, multiplied daily
	SeatsEco   int       `json:"seatsEco"`
	SeatsBiz   int       `json:"seatsBiz"`
	RouteID    ID        `json:"routeId,omitempty"`
	State      string    `json:"state"`
	BusyUntil  int64     `json:"busyUntil"` // tick when the current flight, overhaul or reconfiguration ends
	FlightFrom string    `json:"flightFrom,omitempty"`
	FlightTo   string    `json:"flightTo,omitempty"`
	DepartTick int64     `json:"departTick,omitempty"`
	At         string    `json:"at,omitempty"` // IATA where the plane stands when not flying
}

// Route is a scheduled connection operated by one airline.
type Route struct {
	ID            ID        `json:"id"`
	AirlineID     AirlineID `json:"airlineId"`
	From          string    `json:"from"`
	To            string    `json:"to"`
	PriceEcoCents int64     `json:"priceEcoCents"`
	PriceBizCents int64     `json:"priceBizCents"`
	PlaneIDs      []ID      `json:"planeIds"` // sorted
	OpenedTick    int64     `json:"openedTick"`
	Km            int       `json:"km"` // great-circle distance, set when the route opens
	Today         RouteDay  `json:"today"`
}

// RouteDay is a route's passenger pools and counters for the current day
// (TECH_DESIGN §7.4). "Out" is From → To, "Back" is To → From. The Demand system
// resets it at the start of each day; departures draw from it.
type RouteDay struct {
	Day         int64 `json:"day"`     // game day + 1 these pools are for (0 = none yet)
	PoolOut     int   `json:"poolOut"` // economy passengers still waiting today
	PoolBack    int   `json:"poolBack"`
	PoolOutBiz  int   `json:"poolOutBiz,omitempty"` // business passengers still waiting today
	PoolBackBiz int   `json:"poolBackBiz,omitempty"`
	Offered     int   `json:"offered,omitempty"` // seats scheduled from the pools' start to the day's end, both directions
	DepsOut     int   `json:"depsOut"`           // scheduled departures still to come today
	DepsBack    int   `json:"depsBack"`
	Pax         int   `json:"pax"` // boarded today, both directions, all classes
	Seats       int   `json:"seats"`
	PaxBiz      int   `json:"paxBiz,omitempty"` // of which business
	SeatsBiz    int   `json:"seatsBiz,omitempty"`
	Flights     int   `json:"flights"`
	Revenue     int64 `json:"revenueCents"`
	// Connecting passengers through a hub reserved on this leg at day start
	// (M6.2), per direction, still to board.
	ConnOut  ConnPool `json:"connOut,omitzero"`
	ConnBack ConnPool `json:"connBack,omitzero"`
	PaxConn  int      `json:"paxConn,omitempty"` // of Pax, connecting passengers boarded today
}

// ConnPool is the connecting passengers waiting for one direction of a leg and
// the revenue this leg earns from them (their fares' share for this leg).
type ConnPool struct {
	Eco        int   `json:"eco,omitempty"`
	Biz        int   `json:"biz,omitempty"`
	EcoRevenue int64 `json:"ecoRevenueCents,omitempty"`
	BizRevenue int64 `json:"bizRevenueCents,omitempty"`
}

// Market is the competition on one airport pair.
type Market struct {
	Key        string                `json:"key"`
	Background []BackgroundCarrier   `json:"background"`
	LastShares map[AirlineID]float64 `json:"lastShares"` // economy share per airline, set daily
	// Seeded is set once the Competition system has created the background carriers.
	Seeded bool `json:"seeded,omitempty"`
	// RealSeats is the seats real airlines offer on the pair per day (both
	// directions, all classes), set at day start.
	RealSeats int `json:"realSeats,omitempty"`
	// LeaderDays counts consecutive days one airline held more than undercutShare.
	LeaderDays int `json:"leaderDays,omitempty"`
}

// BackgroundCarrier stands in for an airline the game doesn't model (TECH_DESIGN §7.3).
type BackgroundCarrier struct {
	ID            string  `json:"id"`
	PriceEcoCents int64   `json:"priceEcoCents"`
	PriceBizCents int64   `json:"priceBizCents"`
	Quality       float64 `json:"quality"`
	SeatsPerDay   int     `json:"seatsPerDay"`      // for display
	Weight        float64 `json:"weight,omitempty"` // 0–1: shrinks as real airlines fill the market
}

// Loan is borrowed money repaid weekly.
type Loan struct {
	ID              ID        `json:"id"`
	AirlineID       AirlineID `json:"airlineId"`
	PrincipalCents  int64     `json:"principalCents"`
	BalanceCents    int64     `json:"balanceCents"`
	AnnualRate      float64   `json:"annualRate"`
	WeeksLeft       int       `json:"weeksLeft"`
	InstalmentCents int64     `json:"instalmentCents"`
	MissedPayments  int       `json:"missedPayments"`
	TakenTick       int64     `json:"takenTick"`
	NextDueTick     int64     `json:"nextDueTick"` // the next weekly instalment
}

// Offer is a country buyout or airline takeover between airlines.
type Offer struct {
	ID          ID        `json:"id"`
	Kind        string    `json:"kind"` // countryBuyout | takeover
	From        AirlineID `json:"from"`
	To          AirlineID `json:"to"`
	Subject     string    `json:"subject"` // ISO2 or airline ID
	PriceCents  int64     `json:"priceCents"`
	ExpiresTick int64     `json:"expiresTick"`
	Status      string    `json:"status"`
}

// Mission is a player contract from the mission board: offered until the
// board refreshes (ExpiresTick), then, once accepted, active until its goal is
// met or DeadlineTick passes. Finished missions leave the state (and go to the news).
type Mission struct {
	ID           ID                `json:"id"`
	TemplateID   string            `json:"templateId"`
	Params       map[string]string `json:"params"`
	DeadlineTick int64             `json:"deadlineTick"`
	ExpiresTick  int64             `json:"expiresTick,omitempty"`
	Status       string            `json:"status"` // offered | active
}

// Mission statuses.
const (
	MissionOffered = "offered"
	MissionActive  = "active"
)

// PendingEvent is an event or investment waiting for the player's choice, or a
// choice whose outcome is revealed later (RevealTick).
type PendingEvent struct {
	ID          ID                `json:"id"`
	EventID     string            `json:"eventId"`
	Airline     AirlineID         `json:"airline"`
	Params      map[string]string `json:"params,omitempty"` // the target: airport, route, plane or country (+ from, to, model)
	ExpiresTick int64             `json:"expiresTick"`
	Chosen      string            `json:"chosen,omitempty"`
	RevealTick  int64             `json:"revealTick,omitempty"`
}

// News is one entry of the news feed (newest last), as an i18n key plus raw
// parameters (ADR-0016).
type News struct {
	Tick    int64             `json:"tick"`
	Airline AirlineID         `json:"airline,omitempty"` // whom it is about, "" for the world
	Key     string            `json:"key"`
	Params  map[string]string `json:"params,omitempty"`
}

// Modifier is a temporary or permanent change to a stat (ADR-0005, TECH_DESIGN §6).
type Modifier struct {
	ID          string  `json:"id"`
	Source      string  `json:"source"`
	Scope       string  `json:"scope"`  // global | airline | country | airport | route | plane
	Target      string  `json:"target"` // ID in the scope, "" for all
	Stat        string  `json:"stat"`
	Op          string  `json:"op"` // add | mul | set
	Value       float64 `json:"value"`
	Priority    int     `json:"priority"`
	ExpiresTick int64   `json:"expiresTick"` // 0 = permanent
}

// Fuel is the global fuel market (TECH_DESIGN §7.0). The price is kept as a
// factor of the mean, so daily moves of a fraction of a cent are not lost to
// rounding; costs use MeanCents · Factor and round once.
type Fuel struct {
	MeanCents int64     `json:"meanCents"` // mean price per fuel unit, from balance.yaml at new game
	Factor    float64   `json:"factor"`    // current price / mean
	History   []float64 `json:"history"`   // daily factors, oldest first, at most FuelHistoryDays
	Shock     float64   `json:"shock"`     // remaining shock offset (factor), decays linearly
	ShockStep float64   `json:"shockStep"` // daily decay of Shock
	ShockLeft int       `json:"shockLeft"` // days until the shock has fully decayed
}

// FuelHistoryDays is how many daily fuel prices are kept for the chart.
const FuelHistoryDays = 90

// FuelPrice returns the fuel price per unit in (fractional) cents.
func (f Fuel) FuelPrice() float64 { return float64(float64(f.MeanCents) * f.Factor) }

// UsedMarket lists second-hand planes for sale.
type UsedMarket struct {
	RefreshTick int64        `json:"refreshTick"`
	Offers      []PlaneOffer `json:"offers"`
}

// PlaneOffer is one used plane for sale.
type PlaneOffer struct {
	ID         ID      `json:"id"`
	ModelID    string  `json:"modelId"`
	Level      int     `json:"level"`
	AgeDays    int     `json:"ageDays"`
	Condition  float64 `json:"condition"`
	DepFactor  float64 `json:"depFactor"`
	PriceCents int64   `json:"priceCents"`
}

// New returns an empty world for a seed. sim.NewGame fills in the airlines.
func New(seed uint64) *State {
	return &State{
		Version:        SchemaVersion,
		Seed:           seed,
		Speed:          1,
		Difficulty:     "normal",
		Airlines:       map[AirlineID]*Airline{},
		Countries:      map[string]*Country{},
		Airports:       map[string]*Airport{},
		LandingRights:  map[string]*LandingRight{},
		Planes:         map[ID]*Plane{},
		Routes:         map[ID]*Route{},
		Markets:        map[string]*Market{},
		Loans:          map[ID]*Loan{},
		Offers:         map[ID]*Offer{},
		Missions:       map[ID]*Mission{},
		Pending:        map[ID]*PendingEvent{},
		Modifiers:      map[string]*Modifier{},
		Milestones:     map[string]int64{},
		ConfigSnapshot: map[string]string{},
	}
}

// Day returns the current game day (0-based).
func (s *State) Day() int64 { return s.Tick / TicksPerDay }

// NewID allocates the next entity ID with a prefix, e.g. "pl1", "rt2". IDs are
// sequential, so the same commands always produce the same IDs.
func (s *State) NewID(prefix string) ID {
	s.NextID++
	return ID(prefix + strconv.FormatInt(s.NextID, 10))
}

// Player returns the human player's airline, or nil before a game is set up.
func (s *State) Player() *Airline { return s.Airlines[PlayerID] }

// SortedKeys returns a map's keys in ascending order. Use it whenever game logic
// walks a map (ADR-0006: never range over a map).
func SortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	return slices.Sorted(maps.Keys(m))
}

// LandingRightKey is the LandingRights map key for an airline at an airport.
func LandingRightKey(airline AirlineID, iata string) string {
	return string(airline) + ":" + iata
}

// MarketKey is the Markets map key for an airport pair, independent of direction.
func MarketKey(a, b string) string {
	if b < a {
		a, b = b, a
	}
	return a + "-" + b
}

// Hash returns a SHA-256 hex digest of the canonical JSON encoding. encoding/json
// writes struct fields in declaration order and map keys sorted, so the digest is
// identical on every platform.
func (s *State) Hash() string {
	b, err := json.Marshal(s)
	if err != nil {
		panic("state: marshal for hash: " + err.Error()) // State contains only marshalable fields
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
