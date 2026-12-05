// Package content defines the data-driven game content (ADR-0004): plane models,
// airport levels, balance coefficients, seasons and holidays. Content is authored
// as YAML in content/, validated by tools/contentc and compiled to JSON. The
// simulation only ever decodes JSON (no YAML parser in sim.wasm).
//
// Money is in int64 cents; rates and multipliers are float64 factors.
package content

// Content is the complete, validated game content.
type Content struct {
	Planes        []PlaneModel      `json:"planes"`
	AirportLevels []AirportLevel    `json:"airportLevels"`
	Balance       Balance           `json:"balance"`
	Seasons       []Season          `json:"seasons"`
	Holidays      []Holiday         `json:"holidays"`
	Events        []Event           `json:"events"`
	Missions      []MissionTemplate `json:"missions"`
	Milestones    []Milestone       `json:"milestones"`
	Tutorial      []TutorialStep    `json:"tutorial"`
}

// Expressions lists every condition and formula in the content, for
// compiling them once (sim/rules).
func (c *Content) Expressions() (bools, numbers []string) {
	for _, e := range c.Events {
		bools = append(bools, e.Conditions...)
		for _, ch := range e.Choices {
			if ch.Cost != "" {
				numbers = append(numbers, ch.Cost)
			}
			for _, o := range ch.Outcomes {
				for _, a := range o.Actions {
					numbers = append(numbers, a.Formula)
				}
			}
		}
	}
	for _, m := range c.Missions {
		bools = append(bools, m.Requires...)
		bools = append(bools, m.Goal)
		for _, p := range m.Params {
			if p.Formula != "" {
				numbers = append(numbers, p.Formula)
			}
		}
		for _, a := range append(append([]ActionSpec{}, m.Reward...), m.Penalty...) {
			numbers = append(numbers, a.Formula)
		}
	}
	for _, m := range c.Milestones {
		bools = append(bools, m.Condition)
		for _, a := range m.Reward {
			numbers = append(numbers, a.Formula)
		}
	}
	for _, st := range c.Tutorial {
		if st.CompleteWhen != "" {
			bools = append(bools, st.CompleteWhen)
		}
	}
	return bools, numbers
}

// Event returns an event by ID.
func (c *Content) Event(id string) *Event {
	for i := range c.Events {
		if c.Events[i].ID == id {
			return &c.Events[i]
		}
	}
	return nil
}

// PlaneModel is an aircraft type. Names are fictional (no manufacturer brands).
type PlaneModel struct {
	ID              string       `json:"id"`
	Tier            int          `json:"tier"`
	NameKey         string       `json:"nameKey"`
	SeatUnits       int          `json:"seatUnits"` // economy seats; a business seat uses 2 units
	RangeKm         int          `json:"rangeKm"`
	SpeedKmh        int          `json:"speedKmh"`
	MinRunwayFt     int          `json:"minRunwayFt"`
	MinAirportLevel int          `json:"minAirportLevel"`
	PriceCents      int64        `json:"priceCents"`
	UpkeepDayCents  int64        `json:"upkeepDayCents"`
	BurnPerKm       float64      `json:"burnPerKm"`   // fuel units per km
	Reliability     float64      `json:"reliability"` // base probability a flight goes as planned
	MaxAgeDays      int          `json:"maxAgeDays"`
	Levels          []PlaneLevel `json:"levels"` // upgrades, level 2 onwards
}

// PlaneLevel is one upgrade step of a plane model.
type PlaneLevel struct {
	CostCents   int64   `json:"costCents"`
	SeatUnits   int     `json:"seatUnits"`   // added seat units
	Efficiency  float64 `json:"efficiency"`  // added fuel saving (fraction)
	Reliability float64 `json:"reliability"` // added reliability
}

// AirportLevel describes one of the airport levels 1..5 (TECH_DESIGN §4).
type AirportLevel struct {
	Level               int   `json:"level"`
	PaxPerDay           int   `json:"paxPerDay"`
	RouteSlots          int   `json:"routeSlots"`
	MaxPlaneTier        int   `json:"maxPlaneTier"`
	UpgradeCostCents    int64 `json:"upgradeCostCents"`  // to reach this level from the one below
	ActivateCostCents   int64 `json:"activateCostCents"` // the owner's cost to open an airport at this level
	UpkeepDayCents      int64 `json:"upkeepDayCents"`
	FeePerPaxCents      int64 `json:"feePerPaxCents"`
	FeePerLandingCents  int64 `json:"feePerLandingCents"`
	LeasedDeparturesCap int   `json:"leasedDeparturesCap"` // per day, for airlines holding landing rights
}

// Season is a monthly demand profile for countries of one climate zone and hemisphere.
type Season struct {
	Climate    string      `json:"climate"`    // tropical, subtropical, temperate, cold
	Hemisphere string      `json:"hemisphere"` // north, south
	Tourism    [12]float64 `json:"tourism"`    // multiplier per month, January first
	Business   [12]float64 `json:"business"`
}

// Holiday raises or lowers demand in matching countries for a period of the game
// calendar (fixed dates; moving holidays use a representative date).
type Holiday struct {
	ID        string   `json:"id"`
	NameKey   string   `json:"nameKey"`
	Start     string   `json:"start"` // "MM-DD"
	Days      int      `json:"days"`
	Countries []string `json:"countries,omitempty"` // ISO2 codes
	Regions   []string `json:"regions,omitempty"`   // UN regions, e.g. "Europe"
	Tourism   float64  `json:"tourism"`
	Business  float64  `json:"business"`
}

// Plane returns the plane model with the ID.
func (c *Content) Plane(id string) (PlaneModel, bool) {
	for _, p := range c.Planes {
		if p.ID == id {
			return p, true
		}
	}
	return PlaneModel{}, false
}
