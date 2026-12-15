package scenario_test

import (
	"strings"
	"testing"
	"time"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/scenario"
	"github.com/GeneStevens/seq/core"
	"github.com/GeneStevens/seq/testserver"
)

// agile gives every character template this much Agility: each 10 is one percent
// of critical chance, to a ceiling of 50 percent (core.CritChance), so a few
// spells are enough for the server's own roll to come up critical.
func agile(n int) func(string, *core.Zone) {
	return func(_ string, z *core.Zone) {
		for i := range z.Characters {
			z.Characters[i].Stats.Agility = n
		}
	}
}

// A hit the server says was critical (SEQ-439) reads as one in the combat log, on
// the same single line, and the panel shows that line as it shows any hit on the
// target: only the hits that rolled it carry the word.
func TestCriticalHitIsMarkedInTheCombatLog(t *testing.T) {
	w := scenario.New(t, testserver.Options{Zones: []string{testserver.Testgrounds}, Accounts: []testserver.Account{{Name: "ann", Classed: map[string]string{"zedd": "wizard"}}},
		Zone: both(tough(4000), agile(500))})
	p := w.Login("ann", "zedd")
	p.Press("tab")
	var crit, plain string
	for range 40 {
		p.Press("2") // Frost Bolt
		w.Advance(2500 * time.Millisecond)
		p.Model(func(m *model.Model) {
			for _, e := range m.Log {
				if e.Kind != "combat_hit" || e.Actor != m.Self.ID {
					continue
				}
				if strings.HasSuffix(e.Text, " (critical)") {
					crit = e.Text
				} else {
					plain = e.Text
				}
			}
		})
		if crit != "" && plain != "" {
			break
		}
	}
	if crit == "" || plain == "" {
		t.Fatalf("a critical %q and an ordinary %q hit were both expected", crit, plain)
	}
	t.Logf("critical %q, ordinary %q", crit, plain)
	if strings.Contains(crit, "\n") || strings.Count(crit, "critical") != 1 || !strings.Contains(crit, " for ") {
		t.Errorf("the critical line: %q", crit)
	}
	if strings.Contains(plain, "critical") {
		t.Errorf("an ordinary hit says critical: %q", plain)
	}
}
