package sim

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MIcQo/jetstream-tycoon/sim/command"
	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/econ"
	"github.com/MIcQo/jetstream-tycoon/sim/engine"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// NewGameParams are the player's choices for a new game.
type NewGameParams struct {
	Seed        uint64 `json:"seed"`
	AirlineName string `json:"airlineName"`
	HomeCountry string `json:"homeCountry"` // ISO2; must have at least one airport
	Difficulty  string `json:"difficulty"`  // easy | normal | hard
}

// MaxAirlineNameLen is the longest airline name, in characters.
const MaxAirlineNameLen = 40

// New-game validation errors (i18n keys, ADR-0016).
var (
	ErrAirlineName = &command.Error{Key: "errors.newgame.airline_name"}
	ErrHomeCountry = &command.Error{Key: "errors.newgame.home_country"}
	ErrDifficulty  = &command.Error{Key: "errors.newgame.difficulty"}
)

// PlayerColor is the player's airline colour on the map.
const PlayerColor = "#2563eb"

// NewGame validates the player's choices and creates the starting world
// (VISION "Game start"): the player owns the home country, its main airport is the
// hub, the airline has one starter plane, and starting cash is larger for smaller
// home countries. AI airlines are added in M8.5.
func NewGame(p NewGameParams, data *bundle.Bundle) (*engine.Engine, error) {
	name := strings.TrimSpace(p.AirlineName)
	if name == "" || utf8.RuneCountInString(name) > MaxAirlineNameLen {
		return nil, ErrAirlineName
	}
	switch p.Difficulty {
	case "easy", "normal", "hard":
	default:
		return nil, ErrDifficulty
	}
	w := &data.World
	home, ok := w.Country(p.HomeCountry)
	hub := mainAirport(w, p.HomeCountry)
	if !ok || hub == "" {
		return nil, ErrHomeCountry
	}
	c := &data.Content
	b := c.Balance

	s := state.New(p.Seed)
	s.Difficulty = p.Difficulty
	player := &state.Airline{
		ID:                 state.PlayerID,
		Name:               name,
		Color:              PlayerColor,
		Controller:         state.ControllerHuman,
		Home:               home.ISO2,
		CashCents:          econ.StartCash(w, home, b.Countries),
		Reputation:         b.Reputation.Start,
		CreditScore:        500,
		Status:             state.StatusOK,
		RestructuringsLeft: b.Finance.Restructurings,
		Hubs:               []string{hub},
	}
	s.Airlines[player.ID] = player
	s.Tutorial = state.Tutorial{Active: true}
	s.Countries[home.ISO2] = &state.Country{ISO2: home.ISO2, OwnerID: player.ID}
	// The home hub is open from the start; its level stays the real-world base level.
	hubAirport, _ := w.Airport(hub)
	s.Airports[hub] = &state.Airport{IATA: hub, Level: hubAirport.BaseLevel, Active: true}

	model := starterModel(c.Planes)
	planeID := s.NewID("pl")
	s.Planes[planeID] = &state.Plane{
		ID: planeID, AirlineID: player.ID, ModelID: model.ID, Level: 1,
		Condition: 1, DepFactor: 1, SeatsEco: model.SeatUnits, State: state.PlaneIdle, At: hub,
	}
	s.Fuel = state.Fuel{MeanCents: b.Fuel.MeanCentsPerUnit, Factor: 1, History: []float64{1}}
	return engine.New(s, data, Systems()...), nil
}

// mainAirport is the home country's hub: the airport serving the largest city,
// then the longest runway, then the lowest IATA code. "" if the country has none.
func mainAirport(w *content.World, iso2 string) string {
	return mainAirports(w)[iso2].IATA
}

// mainAirports returns each country's main airport (see mainAirport), by ISO2.
func mainAirports(w *content.World) map[string]content.Airport {
	pop := map[string]int64{}
	for _, c := range w.Cities {
		pop[c.ID] = c.Pop
	}
	best := map[string]content.Airport{}
	for _, a := range w.Airports {
		if cur, ok := best[a.ISO2]; !ok || better(a, cur, pop) {
			best[a.ISO2] = a
		}
	}
	return best
}

// HomeOption is a country the player can start in, for the new-game screen.
type HomeOption struct {
	ISO2           string `json:"iso2"`
	NameKey        string `json:"nameKey"`    // i18n key of the country name (world namespace)
	Hub            string `json:"hub"`        // IATA of the main airport
	HubCityKey     string `json:"hubCityKey"` // i18n key of the hub's city name (world namespace)
	StartCashCents int64  `json:"startCashCents"`
}

// HomeOptions lists every country with an airport, in ISO2 order, with the hub
// and starting cash NewGame would give.
func HomeOptions(data *bundle.Bundle) []HomeOption {
	w := &data.World
	hubs := mainAirports(w)
	out := []HomeOption{}
	for _, c := range w.Countries {
		hub, ok := hubs[c.ISO2]
		if !ok {
			continue
		}
		out = append(out, HomeOption{
			ISO2: c.ISO2, NameKey: content.CountryNameKey(c.ISO2), Hub: hub.IATA, HubCityKey: content.CityNameKey(hub.CityID),
			StartCashCents: econ.StartCash(w, c, data.Content.Balance.Countries),
		})
	}
	slices.SortFunc(out, func(a, b HomeOption) int { return strings.Compare(a.ISO2, b.ISO2) })
	return out
}

func better(a, b content.Airport, pop map[string]int64) bool {
	if pa, pb := pop[a.CityID], pop[b.CityID]; pa != pb {
		return pa > pb
	}
	if a.RunwayFt != b.RunwayFt {
		return a.RunwayFt > b.RunwayFt
	}
	return a.IATA < b.IATA
}

// starterModel is the cheapest plane of the lowest tier (ties: lowest ID).
func starterModel(planes []content.PlaneModel) content.PlaneModel {
	best := planes[0]
	for _, p := range planes[1:] {
		if p.Tier < best.Tier || (p.Tier == best.Tier && (p.PriceCents < best.PriceCents || (p.PriceCents == best.PriceCents && p.ID < best.ID))) {
			best = p
		}
	}
	return best
}
