package content

// Mission parameter pickers (TECH_DESIGN §5). Candidates are sorted, so a pick
// is one RNG draw over a fixed list.
const (
	PickNetworkAirport = "network_airport" // an airport at an end of one of the airline's routes
	PickAirportNear    = "airport_near"    // an airport outside the network, minKm..maxKm from param Of
	PickRoute          = "route"           // one of the airline's routes; also sets params from and to
	PickCountryNear    = "country_near"    // an unowned country with an airport within maxKm of the network
	PickFormula        = "formula"         // a number: the formula's value now, rounded
)

// MissionTemplate is a contract for the mission board (content/missions/*.yaml).
// Its parameters are picked when the mission is offered; numbers can be read
// in expressions as nums.<name>.
type MissionTemplate struct {
	ID           string       `json:"id"`
	Weight       float64      `json:"weight"`
	Requires     []string     `json:"requires,omitempty"` // conditions to be offered
	Params       []ParamSpec  `json:"params,omitempty"`   // picked in order; later ones may use earlier ones
	Goal         string       `json:"goal"`               // checked at the end of every day
	DeadlineDays int          `json:"deadlineDays"`       // from acceptance
	Reward       []ActionSpec `json:"reward"`
	Penalty      []ActionSpec `json:"penalty,omitempty"`
}

// ParamSpec picks one mission parameter.
type ParamSpec struct {
	Name    string `json:"name"`
	Pick    string `json:"pick"`
	Of      string `json:"of,omitempty"` // airport_near: the param it is near
	MinKm   int    `json:"minKm,omitempty"`
	MaxKm   int    `json:"maxKm,omitempty"`
	Formula string `json:"formula,omitempty"`
}

// Mission returns a mission template by ID.
func (c *Content) Mission(id string) *MissionTemplate {
	for i := range c.Missions {
		if c.Missions[i].ID == id {
			return &c.Missions[i]
		}
	}
	return nil
}
