package econ

import (
	"slices"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// The game calendar: day 0 is 1 January of year 1, and every year has 365 days
// (no leap years), so holidays fall on the same date every year.

// DaysPerYear is the length of a game year.
const DaysPerYear = 365

var monthDays = [12]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// Date returns the calendar date of a game day: year (from 1), month (1–12) and
// day of the month (from 1).
func Date(day int64) (year, month, dom int) {
	year = int(day/DaysPerYear) + 1
	d := int(day % DaysPerYear)
	for m, n := range monthDays {
		if d < n {
			return year, m + 1, d + 1
		}
		d -= n
	}
	return year, 12, 31 // not reached
}

// dayOfYear returns the 0-based day of the year of a month and day.
func dayOfYear(month, dom int) int {
	d := dom - 1
	for m := 0; m < month-1; m++ {
		d += monthDays[m]
	}
	return d
}

// parseMonthDay reads "MM-DD" (validated by content.Validate).
func parseMonthDay(s string) (month, dom int) {
	if len(s) != 5 {
		return 1, 1
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), int(s[3]-'0')*10 + int(s[4]-'0')
}

// HolidayActive reports whether a holiday covers a game day: it starts on its
// "MM-DD" date and lasts Days days, wrapping into the next year.
func HolidayActive(h content.Holiday, day int64) bool {
	start := dayOfYear(parseMonthDay(h.Start))
	doy := int(day % DaysPerYear)
	return (doy-start+DaysPerYear)%DaysPerYear < h.Days
}

// HolidayApplies reports whether a holiday is celebrated in a country (by ISO2
// or by UN region).
func HolidayApplies(h content.Holiday, c content.Country) bool {
	return slices.Contains(h.Countries, c.ISO2) || slices.Contains(h.Regions, c.Region)
}

// SeasonFactors are a country's demand multipliers for one day.
type SeasonFactors struct {
	// Demand multiplies all demand to and from the country.
	Demand float64
	// Business multiplies the business-class part on top of Demand, so business
	// travel follows its own season: business seasonality ÷ Demand.
	Business float64
}

// Season returns a country's demand factors on a game day (TECH_DESIGN §7.1):
// the monthly tourism and business curves of its climate and hemisphere, mixed
// by its tourism and business profile, times every holiday it celebrates that
// day (mixed the same way).
func Season(c *content.Content, country content.Country, day int64) SeasonFactors {
	_, month, _ := Date(day)
	tour, biz := 1.0, 1.0
	for _, s := range c.Seasons {
		if s.Climate == country.Stats.Climate && s.Hemisphere == country.Stats.Hemisphere {
			tour, biz = s.Tourism[month-1], s.Business[month-1]
			break
		}
	}
	for _, h := range c.Holidays {
		if HolidayActive(h, day) && HolidayApplies(h, country) {
			tour = float64(tour * h.Tourism)
			biz = float64(biz * h.Business)
		}
	}
	wt, wb := country.Stats.Tourism, country.Stats.Business
	mix := (tour + biz) / 2
	if wt+wb > 0 {
		mix = (float64(wt*tour) + float64(wb*biz)) / (wt + wb)
	}
	if mix <= 0 {
		return SeasonFactors{Demand: 1, Business: 1}
	}
	return SeasonFactors{Demand: mix, Business: biz / mix}
}

// FlownCountries lists the countries at either end of any route, sorted: the
// countries whose seasons matter today.
func FlownCountries(s *state.State, w *content.World) []string {
	seen := map[string]bool{}
	for _, id := range state.SortedKeys(s.Routes) {
		r := s.Routes[id]
		for _, iata := range []string{r.From, r.To} {
			if a, ok := w.Airport(iata); ok {
				seen[a.ISO2] = true
			}
		}
	}
	return state.SortedKeys(seen)
}
