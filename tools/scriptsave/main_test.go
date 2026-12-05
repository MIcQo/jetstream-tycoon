package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/save"
	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

func TestRun(t *testing.T) {
	out := filepath.Join(t.TempDir(), "s.jtsv")
	if err := run("status_chain", 57, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := save.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if s.Tick != 57*24 || s.Player().Status != state.StatusRestructure {
		t.Errorf("tick %d status %s", s.Tick, s.Player().Status)
	}
	for _, bad := range [][2]string{{"", out}, {"status_chain", ""}, {"nope", out}} {
		if run(bad[0], 0, bad[1]) == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
