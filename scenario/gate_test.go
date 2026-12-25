package scenario_test

import (
	"testing"
	"time"

	"github.com/GeneStevens/seq-tui/scenario"
)

// No wall time fails a scenario, however long a busy host makes it; only CPU
// time past the runaway limit does (seq-design D290).
func TestOnlyARunawayFailsAScenario(t *testing.T) {
	for _, tc := range []struct {
		name      string
		wall, cpu time.Duration
		fail      bool
	}{
		{"quiet host", 1285 * time.Millisecond, 2 * time.Second, false},
		{"loaded host: TUI-136's 2.268 s", 2268 * time.Millisecond, 2 * time.Second, false},
		{"a host so busy the wall time is a minute", 90 * time.Second, 3 * time.Second, false},
		{"at the limit", time.Minute, scenario.RunawayCPU, false},
		{"a runaway", time.Minute, scenario.RunawayCPU + time.Millisecond, true},
	} {
		if msg := scenario.Runaway("x", tc.wall, tc.cpu, scenario.RunawayCPU); (msg != "") != tc.fail {
			t.Errorf("%s: %q", tc.name, msg)
		}
	}
}
