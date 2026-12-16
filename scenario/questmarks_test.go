package scenario_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/scenario"
	"github.com/GeneStevens/seq/core"
	"github.com/GeneStevens/seq/testserver"
)

// markWorld lays a few chains and a story line over the Testgrounds' people so
// that each quest marker of the server (D244.2) stands on one of them for the
// character: the captain offers a chain (offer), the banker one for level 50
// (later), the binder is where the character's own chain says to talk (turn_in)
// and the vendor has a story line the character's flag opens (talk).
func markWorld(_ string, z *core.Zone) {
	if z.ID != "testgrounds" {
		return
	}
	z.Quests = []core.QuestDef{
		{ID: "errand", Name: "The Captain's Errand", Giver: "captain", Steps: []core.QuestStep{{Kind: core.StepTalkTo, NPC: "binder", Text: "Tell the Binder the road is clear."}}},
		{ID: "veteran", Name: "A Veteran's Task", Giver: "banker", MinLevel: 50, Steps: []core.QuestStep{{Kind: core.StepTalkTo, NPC: "captain"}}},
		{ID: "message", Name: "A Message", Giver: "vendor", Steps: []core.QuestStep{
			{Kind: core.StepTalkTo, NPC: "binder", Text: "Take word of the sale to the Binder."},
			{Kind: core.StepTalkTo, NPC: "captain", Text: "Report to the Captain."},
		}},
	}
	z.NPC("vendor").LineSets = []core.LineSet{{When: core.Cond{Flag: "met.vendor"}, Lines: []string{"You again."}}}
}

// The server's quest marker of each NPC shows beside its symbol on the map and
// in words in Nearby, with a legend line for each mark, and the quest's next
// step shows in the sidebar's Stats tab.
func TestQuestMarkersOnTheMapNearbyAndSidebar(t *testing.T) {
	w := scenario.New(t, testserver.Options{Zones: []string{testserver.Testgrounds}, Accounts: one("ann", "hale"), Zone: markWorld})
	w.Place("ann", "hale", 13000, 57000)
	w.Srv.Give("hale", func(cs *core.CharacterSave) {
		cs.Quests = []core.QuestState{{ID: "message", Flags: []string{"met.vendor"}}}
	})
	p := w.Login("ann", "hale")
	s := p.WaitScreen(140, 70, "the people nearby", func(s string) bool { return strings.Contains(s, "[ready to hand in]") })
	for _, want := range []string{
		"[ready to hand in]",     // the binder: the chain's talk is made here
		"[has a task]",           // the captain: a chain to be offered
		"[not yet]",              // the banker: a chain for level 50
		"[has something to say]", // the vendor: a story line
	} {
		if !strings.Contains(s, want) {
			t.Errorf("Nearby lacks %q:\n%s", want, s)
		}
	}
	for _, want := range []string{"H?", "Q!", "B!", "$…"} { // the symbol and its marker beside it
		if !strings.Contains(s, want) {
			t.Errorf("the map lacks %q", want)
		}
	}
	p.GoldenWithout("quest_markers_map", arrival)
	p.Press("m") // the large map, with its legend
	big := p.Screen(140, 45)
	for _, want := range []string{"! new", "… has something to say"} { // the legend lists the marks the map shows; the large map has no free cell beside the others
		if !strings.Contains(big, want) {
			t.Errorf("the legend lacks %q:\n%s", want, big)
		}
	}
	p.Press("esc")
	p.Press("c") // the character view: its Stats tab says the quest's next step
	p.Press("tab")
	p.Press("tab")
	got := p.Screen(140, 45)
	for _, want := range []string{"Quest: A Message (step 1 of 2)", "Next: Take word of the sale to the Binder."} {
		if !strings.Contains(got, want) {
			t.Errorf("the sidebar lacks %q:\n%s", want, got)
		}
	}
	p.GoldenWithout("quest_markers_sidebar", arrival)
}
