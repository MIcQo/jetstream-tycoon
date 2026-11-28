package save

import (
	"fmt"
	"os"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// TestEverySchemaHasAMigratorAndFixture enforces the save compatibility policy
// (TECH_DESIGN §9): every schema version up to the current one has a committed
// save in testdata/ that still loads, and every older version has a migrator.
// Bumping state.SchemaVersion therefore needs a migrator and a new fixture
// (go test ./sim/save -run TestFixtureCurrentSchema -update).
func TestEverySchemaHasAMigratorAndFixture(t *testing.T) {
	for v := 1; v <= state.SchemaVersion; v++ {
		if _, ok := migrators[v]; v < state.SchemaVersion && !ok {
			t.Errorf("schema %d has no migrator to %d", v, v+1)
		}
		data, err := os.ReadFile(fmt.Sprintf("testdata/schema%d.save", v))
		if err != nil {
			t.Errorf("schema %d has no fixture: %v", v, err)
			continue
		}
		raw, err := decodeEnvelope(data)
		if err != nil {
			t.Errorf("schema %d fixture: %v", v, err)
			continue
		}
		meta, _ := raw["meta"].(map[string]any)
		if got, err := toInt64(meta["schemaVersion"]); err != nil || got != int64(v) {
			t.Errorf("testdata/schema%d.save holds schema %v", v, meta["schemaVersion"])
		}
		s, _, err := Decode(data)
		if err != nil || s.Version != state.SchemaVersion {
			t.Errorf("schema %d fixture does not load as schema %d: %v", v, state.SchemaVersion, err)
		}
	}
	for v := range migrators {
		if v < 1 || v >= state.SchemaVersion {
			t.Errorf("migrator from schema %d is outside 1..%d", v, state.SchemaVersion-1)
		}
	}
}
