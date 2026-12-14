package scenario_test

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"
)

// /set headgear off and on send SEQ-430's intent to the real server; its
// show_headgear_changed answer flips the setting.
func TestSetHeadgearOverTheWire(t *testing.T) {
	w, p := walker(t)
	p.Resize(140, 45)
	command(p, "/set headgear off")
	w.Advance(tick)
	p.Model(func(m *model.Model) {
		if !m.Self.HideHeadgear || !hasLog(m, "show_headgear_changed", "hidden") {
			t.Fatalf("hide %v; log %v", m.Self.HideHeadgear, m.Log)
		}
	})
	command(p, "/set headgear on")
	w.Advance(tick)
	p.Model(func(m *model.Model) {
		if m.Self.HideHeadgear {
			t.Fatalf("on left it hidden; log %v", m.Log)
		}
	})
}
