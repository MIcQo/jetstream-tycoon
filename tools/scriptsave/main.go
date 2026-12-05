// Command scriptsave plays an embedded golden script (sim/script) for a
// number of days and writes the game as a save file, for e2e tests that need
// a game in a given state (e.g. a restructuring offer on day 56).
//
//	go run ./tools/scriptsave -script status_chain -days 57 -out offer.jtsv
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/MIcQo/jetstream-tycoon/sim/content/bundle"
	"github.com/MIcQo/jetstream-tycoon/sim/save"
	"github.com/MIcQo/jetstream-tycoon/sim/script"
)

func main() {
	name := flag.String("script", "", "embedded script name")
	days := flag.Int("days", 0, "days to play (0 = the script's own)")
	out := flag.String("out", "", "save file to write")
	flag.Parse()
	if err := run(*name, *days, *out); err != nil {
		fmt.Fprintln(os.Stderr, "scriptsave:", err)
		os.Exit(1)
	}
}

func run(name string, days int, out string) error {
	if name == "" || out == "" {
		return fmt.Errorf("-script and -out are required")
	}
	all, err := script.All()
	if err != nil {
		return err
	}
	for _, e := range all {
		if e.Script.Name != name {
			continue
		}
		sc := e.Script
		if days > 0 {
			sc.Days = days
		}
		res, err := script.Play(sc)
		if err != nil {
			return err
		}
		b, err := bundle.Load()
		if err != nil {
			return err
		}
		data, err := save.Encode(res.Engine.State, b.ContentVersion)
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o600)
	}
	return fmt.Errorf("no script %q", name)
}
