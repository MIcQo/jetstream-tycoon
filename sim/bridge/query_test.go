package bridge_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/bridge"
)

func TestQuery(t *testing.T) {
	var s bridge.Session
	if _, err := s.Query(`{"type":"catalog"}`); !errors.Is(err, bridge.ErrNotStarted) {
		t.Errorf("before start: %v", err)
	}
	v := decode[bridge.View](t, must(t)(s.NewGame(`{"seed":4,"airlineName":"Q","homeCountry":"GB","difficulty":"normal"}`)))

	cat := decode[bridge.Catalog](t, must(t)(s.Query(`{"type":"catalog"}`)))
	if len(cat.Planes) < 3 || len(cat.AirportLevels) != 5 || cat.Planes[0].PriceCents <= 0 {
		t.Errorf("catalog = %+v", cat)
	}

	// A quote is exact and changes nothing.
	q := decode[bridge.Quote](t, must(t)(s.Query(`{"type":"quote","command":{"type":"activateAirport","airport":"EDI"}}`)))
	if !q.OK || q.CashDeltaCents != -cat.AirportLevels[2].ActivateCostCents {
		t.Errorf("quote = %+v", q)
	}
	if after := decode[bridge.AdvanceResult](t, must(t)(s.Advance(0))).View; after.CashCents != v.CashCents {
		t.Error("a quote changed the game")
	}
	bad := decode[bridge.Quote](t, must(t)(s.Query(`{"type":"quote","command":{"type":"buyCountry","country":"GB"}}`)))
	if bad.OK || bad.ErrorKey != "errors.cmd.country_owned" {
		t.Errorf("bad quote = %+v", bad)
	}
	if q := decode[bridge.Quote](t, must(t)(s.Query(`{"type":"quote","command":{"type":"nope"}}`))); q.ErrorKey != "errors.cmd.unknown_type" {
		t.Errorf("unknown command quote = %+v", q)
	}

	f := decode[bridge.RouteForecast](t, must(t)(s.Query(`{"type":"routeForecast","from":"LHR","to":"EDI"}`)))
	if !f.OK || f.Km < 500 || f.Km > 600 || f.RefPriceCents <= 0 || f.PriceCents != f.RefPriceCents || f.DemandPerDay <= 0 || f.Share <= 0 {
		t.Errorf("forecast = %+v", f)
	}
	if len(f.Outlook) != 12 || f.Outlook[0].Demand <= 0 || f.Forecast.RefBizCents <= f.Forecast.RefEcoCents {
		t.Errorf("outlook/forecast = %+v / %+v", f.Outlook, f.Forecast)
	}
	dear := decode[bridge.RouteForecast](t, must(t)(s.Query(`{"type":"routeForecast","from":"LHR","to":"EDI","priceCents":`+itoa(f.RefPriceCents*3)+`}`)))
	if dear.Share >= f.Share {
		t.Errorf("a higher price did not lower the share: %v vs %v", dear.Share, f.Share)
	}
	for _, bad := range []string{`{"type":"routeForecast","from":"LHR","to":"LHR"}`, `{"type":"routeForecast","from":"ZZZ","to":"EDI"}`} {
		if f := decode[bridge.RouteForecast](t, must(t)(s.Query(bad))); f.OK {
			t.Errorf("%s: %+v", bad, f)
		}
	}
	if _, err := s.Query(`{"type":"weather"}`); err == nil || !strings.Contains(err.Error(), "unknown type") {
		t.Errorf("unknown query: %v", err)
	}
	if _, err := s.Query(`{oops`); err == nil {
		t.Error("malformed query accepted")
	}
}

func itoa(n int64) string {
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
