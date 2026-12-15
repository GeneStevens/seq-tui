package scenario_test

import (
	"strings"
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

// A character who never set the headgear setting is on the default, shown: the
// Stats tab of the sheet says so from the first snapshot (the server sends
// hide_headgear false, not a missing value), the sidebar line follows the
// command, and the command's answer is on the status line.
func TestHeadgearLineOnTheSheetOfAFreshCharacter(t *testing.T) {
	w, p := walker(t)
	p.Resize(140, 45)
	const shown = "Headgear: shown (/set headgear off hides it)"
	const hidden = "Headgear: hidden from others (/set headgear on)"
	sheet := func() string {
		p.Press("c", "tab", "tab") // the character screen, to its Stats tab
		defer p.Press("esc")
		return p.Screen(140, 45)
	}
	if s := sheet(); !strings.Contains(s, shown) || strings.Contains(s, hidden) {
		t.Fatalf("the sheet of a character that never set it:\n%s", s)
	}
	command(p, "/set headgear off")
	w.Advance(tick)
	notice(t, p, "headgear is off: others no longer see what is on your head", false)
	if s := sheet(); !strings.Contains(s, hidden) || strings.Contains(s, shown) {
		t.Fatalf("the sheet after /set headgear off:\n%s", s)
	}
	command(p, "/set headgear on")
	w.Advance(tick)
	notice(t, p, "headgear is on: others see what is on your head", false)
	if s := sheet(); !strings.Contains(s, shown) {
		t.Fatalf("the sheet after /set headgear on:\n%s", s)
	}
}
