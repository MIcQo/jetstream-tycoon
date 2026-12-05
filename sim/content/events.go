package content

// Event kinds (ADR-0004: one schema for incidents, news and investments).
const (
	EventIncident = "incident" // happens to the airline; may ask for a decision
	EventNews     = "news"     // information only
	EventOffer    = "offer"    // an investment to accept or decline
)

// Event targets: what an event is about, picked from the airline's network.
const (
	TargetAirline = ""        // the airline itself
	TargetAirport = "airport" // an airport the airline flies from
	TargetRoute   = "route"   // one of its routes
	TargetPlane   = "plane"   // one of its planes
	TargetCountry = "country" // a country at an end of one of its routes
)

// Event is a random event or investment (content/events/*.yaml). The daily
// scheduler picks among the eligible events by weight; see TECH_DESIGN §5.
type Event struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Weight       float64  `json:"weight"`
	CooldownDays int      `json:"cooldownDays"`          // per airline, from when it last fired
	ExpiresDays  int      `json:"expiresDays,omitempty"` // a decision waits this long; then the default choice applies
	Target       string   `json:"target,omitempty"`
	Conditions   []string `json:"conditions,omitempty"` // expressions, all must hold
	Choices      []Choice `json:"choices"`              // one choice = no decision
}

// Choice is one answer to an event. The default choice (the last one, unless
// one is marked) is taken when a decision expires and by AI airlines for now.
type Choice struct {
	ID              string    `json:"id"`
	Default         bool      `json:"default,omitempty"`
	Cost            string    `json:"cost,omitempty"` // formula in cents, paid when chosen
	MinCostCents    int64     `json:"minCostCents,omitempty"`
	RevealAfterDays int       `json:"revealAfterDays,omitempty"` // the outcome is known (and applies) later
	Outcomes        []Outcome `json:"outcomes,omitempty"`
}

// Outcome is one possible result of a choice. Chances of a choice sum to 1.
type Outcome struct {
	ID         string       `json:"id"`
	Chance     float64      `json:"chance"`
	MessageKey string       `json:"messageKey"`
	Effects    []EffectSpec `json:"effects,omitempty"`
	Actions    []ActionSpec `json:"actions,omitempty"`
}

// EffectSpec is a modifier an outcome adds (ADR-0005). Scope "target" means the
// event's target; "airline" the airline; "global" everyone.
type EffectSpec struct {
	Scope string  `json:"scope"`
	Stat  string  `json:"stat"`
	Op    string  `json:"op"`
	Value float64 `json:"value"`
	Days  int     `json:"days"` // 0 = permanent
}

// ActionSpec is an instant change: cash and reputation for the airline,
// condition for the target plane. Formula gives the amount (cents for cash).
type ActionSpec struct {
	Action  string `json:"action"`
	Formula string `json:"formula"`
}
