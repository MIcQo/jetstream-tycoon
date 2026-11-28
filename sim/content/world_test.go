package content_test

import (
	"encoding/json"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
)

func TestCandidateJSON(t *testing.T) {
	c := content.Candidate{To: "JFK", Km: 5540, DistFactor: 980.5}
	b, err := json.Marshal(c)
	if err != nil || string(b) != `["JFK",5540,980.5]` {
		t.Fatalf("marshal = %s, %v", b, err)
	}
	var back content.Candidate
	if err := json.Unmarshal(b, &back); err != nil || back != c {
		t.Fatalf("unmarshal = %+v, %v", back, err)
	}
	for _, bad := range []string{`{}`, `["JFK",1]`, `["JFK",1,2,3]`, `[1,2,3]`, `["JFK","x",3]`, `["JFK",1,"x"]`} {
		if err := json.Unmarshal([]byte(bad), &back); err == nil {
			t.Errorf("unmarshal(%s) succeeded", bad)
		}
	}
}

func TestDecodeInto(t *testing.T) {
	var w content.World
	if err := content.DecodeInto([]byte(`{"airports":[{"iata":"AAA","baseLevel":3}]}`), &w); err != nil || w.Airports[0].BaseLevel != 3 {
		t.Fatalf("DecodeInto = %+v, %v", w, err)
	}
	if err := content.DecodeInto([]byte(`{"airports":[{"iata":"AAA","name":"x"}]}`), &w); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestWorldLookupsAndSortCheck(t *testing.T) {
	w := content.World{
		Countries: []content.Country{{ISO2: "AA"}, {ISO2: "BB"}},
		Airports:  []content.Airport{{IATA: "AAA"}, {IATA: "BBB"}},
		Cities:    []content.City{{ID: "a"}, {ID: "b"}},
	}
	if err := w.CheckSorted(); err != nil {
		t.Fatal(err)
	}
	if c, ok := w.Country("BB"); !ok || c.ISO2 != "BB" {
		t.Error("country lookup")
	}
	if a, ok := w.Airport("AAA"); !ok || a.IATA != "AAA" {
		t.Error("airport lookup")
	}
	if c, ok := w.City("b"); !ok || c.ID != "b" {
		t.Error("city lookup")
	}
	if _, ok := w.Country("CC"); ok {
		t.Error("missing country found")
	}
	if _, ok := w.Airport("ZZZ"); ok {
		t.Error("missing airport found")
	}
	if _, ok := w.City("z"); ok {
		t.Error("missing city found")
	}
	for name, bad := range map[string]content.World{
		"countries": {Countries: []content.Country{{ISO2: "BB"}, {ISO2: "AA"}}},
		"airports":  {Airports: []content.Airport{{IATA: "AAA"}, {IATA: "AAA"}}},
		"cities":    {Cities: []content.City{{ID: "b"}, {ID: "a"}}},
	} {
		if err := bad.CheckSorted(); err == nil {
			t.Errorf("unsorted %s accepted", name)
		}
	}
}
