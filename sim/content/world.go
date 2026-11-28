package content

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// World is the subset of content/world the simulation needs. Display data (names,
// map paths, label points) stays in the UI files.
type World struct {
	Countries  []Country              `json:"countries"`
	Airports   []Airport              `json:"airports"`
	Cities     []City                 `json:"cities"`
	Candidates map[string][]Candidate `json:"candidates"`
}

// Country is a playable country with its economic and climate data.
type Country struct {
	ISO2      string       `json:"iso2"`
	Region    string       `json:"region"`
	Subregion string       `json:"subregion"`
	Stats     CountryStats `json:"stats"`
}

// CountryStats are precomputed by tools/datagen (see content/world/ATTRIBUTION.md).
type CountryStats struct {
	Population      int64   `json:"population"`
	GDPPerCapitaUSD float64 `json:"gdpPerCapitaUsd"`
	TourismArrivals int64   `json:"tourismArrivals"`
	Business        float64 `json:"business"`
	Tourism         float64 `json:"tourism"`
	Wealth          float64 `json:"wealth"`
	PriceBase       float64 `json:"priceBase"`
	Hemisphere      string  `json:"hemisphere"`
	Climate         string  `json:"climate"`
}

// Airport is a playable airport.
type Airport struct {
	IATA      string  `json:"iata"`
	ISO2      string  `json:"iso2"`
	CityID    string  `json:"cityId"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	Size      string  `json:"size"`
	BaseLevel int     `json:"baseLevel"`
	RunwayFt  int     `json:"runwayFt"`
}

// City is the population centre airports serve.
type City struct {
	ID        string  `json:"id"`
	ISO2      string  `json:"iso2"`
	Pop       int64   `json:"pop"`
	PopFactor float64 `json:"popFactor"`
}

// Candidate is a destination considered from an airport, stored as [to, km, distFactor].
type Candidate struct {
	To         string
	Km         int
	DistFactor float64
}

// MarshalJSON writes [to, km, distFactor].
func (c Candidate) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{c.To, c.Km, c.DistFactor})
}

// UnmarshalJSON reads [to, km, distFactor].
func (c *Candidate) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if len(raw) != 3 {
		return fmt.Errorf("candidate: want [to, km, distFactor], got %d elements", len(raw))
	}
	if err := json.Unmarshal(raw[0], &c.To); err != nil {
		return err
	}
	if err := json.Unmarshal(raw[1], &c.Km); err != nil {
		return err
	}
	return json.Unmarshal(raw[2], &c.DistFactor)
}

// CountryNameKey is the i18n key of a country's name in content/i18n/world.
func CountryNameKey(iso2 string) string { return "country." + strings.ToLower(iso2) + ".name" }

// CityNameKey is the i18n key of a city's name in content/i18n/world:
// "ne:1159151622" → "city.ne_1159151622.name". ":" would be read as an i18next
// namespace separator, so it and "-" become "_".
func CityNameKey(id string) string {
	return "city." + strings.ToLower(strings.NewReplacer(":", "_", "-", "_").Replace(id)) + ".name"
}

// CheckSorted reports an error unless countries, airports and cities are sorted
// by their key without duplicates, which the lookups below rely on.
func (w *World) CheckSorted() error {
	for i := 1; i < len(w.Countries); i++ {
		if w.Countries[i-1].ISO2 >= w.Countries[i].ISO2 {
			return fmt.Errorf("countries not sorted at %s", w.Countries[i].ISO2)
		}
	}
	for i := 1; i < len(w.Airports); i++ {
		if w.Airports[i-1].IATA >= w.Airports[i].IATA {
			return fmt.Errorf("airports not sorted at %s", w.Airports[i].IATA)
		}
	}
	for i := 1; i < len(w.Cities); i++ {
		if w.Cities[i-1].ID >= w.Cities[i].ID {
			return fmt.Errorf("cities not sorted at %s", w.Cities[i].ID)
		}
	}
	return nil
}

// The world slices are sorted by their key (datagen writes them sorted and
// `datagen check` enforces it), so lookups are binary searches.

// Country returns the country with the ISO2 code.
func (w *World) Country(iso2 string) (Country, bool) {
	i, ok := slices.BinarySearchFunc(w.Countries, iso2, func(c Country, k string) int { return strings.Compare(c.ISO2, k) })
	if !ok {
		return Country{}, false
	}
	return w.Countries[i], true
}

// Airport returns the airport with the IATA code.
func (w *World) Airport(iata string) (Airport, bool) {
	i, ok := slices.BinarySearchFunc(w.Airports, iata, func(a Airport, k string) int { return strings.Compare(a.IATA, k) })
	if !ok {
		return Airport{}, false
	}
	return w.Airports[i], true
}

// City returns the city with the ID.
func (w *World) City(id string) (City, bool) {
	i, ok := slices.BinarySearchFunc(w.Cities, id, func(c City, k string) int { return strings.Compare(c.ID, k) })
	if !ok {
		return City{}, false
	}
	return w.Cities[i], true
}
