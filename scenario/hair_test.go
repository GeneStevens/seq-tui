package scenario_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/scenario"
	"github.com/GeneStevens/seq/testserver"
)

// SW-056: hair is chosen at creation, named on the character list, changed from
// it any time the character is not in play, and a refusal is said in words.
func TestHairChosenAtCreationAndChangedFromTheList(t *testing.T) {
	w := scenario.New(t, testserver.Options{Zones: scenario.Town, Accounts: townAccount()})

	p := w.Pick("ann")
	p.Type("Hale")
	s := p.Screen(80, 24)
	if !strings.Contains(s, "Style < Default >") || !strings.Contains(s, "Colour < Default >") {
		t.Fatalf("creation lacks the hair lines:\n%s", s)
	}
	p.Press("tab") // the style line: the server lists no second body here
	p.Press("right", "right", "tab", "right")
	if s := p.Screen(80, 24); !strings.Contains(s, "Style < Swept back >") || !strings.Contains(s, "Colour < Black >") {
		t.Fatalf("the choices are not shown by name:\n%s", s)
	}
	p.Press("tab", "1", "enter")
	p.Created()
	p.LogOut()

	q := w.Pick("ann")
	s = q.Screen(80, 24)
	if !strings.Contains(s, "Looks: male, black hair, swept back") || !strings.Contains(s, "Change hair") {
		t.Fatalf("the list does not name the hair chosen at creation:\n%s", s)
	}
	q.Press("h", "right", "tab", "right", "enter")
	s = q.WaitScreen(80, 24, "the change", func(s string) bool { return !strings.Contains(s, "Changing the hair") })
	if !strings.Contains(s, "Hair changed") || !strings.Contains(s, "Looks: male, chestnut hair, long, tied back") {
		t.Errorf("the change did not round-trip:\n%s", s)
	}
}

// A character in play cannot have its hair changed: the list says so in words.
func TestHairChangeRefusedInPlay(t *testing.T) {
	w := scenario.New(t, testserver.Options{Zones: scenario.Town, Accounts: outsideAccount()})
	w.Login("ann", "hale")
	p := w.Pick("ann")
	choose(t, p, "Hale")
	p.Press("h")
	if s := p.Screen(80, 24); !strings.Contains(s, "in play, so its hair cannot be changed") {
		t.Errorf("no plain refusal:\n%s", s)
	}
}
