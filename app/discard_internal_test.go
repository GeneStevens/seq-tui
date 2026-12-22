package app

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// bagsOf is a model carrying three Empty Snail Shells and a Worn Dirk, which the
// server marks discardable, and a Plain Rock and a Worn Cap, which it does not
// (though both are Common and no vendor pays for them), and an App on its Bags
// tab. The stacks are, in order: shells ×3, dirk, rock, cap.
func bagsOf() (*App, *model.Model) {
	m := model.New()
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "me"}, InventorySize: 20,
			Inventory: []string{"snail-shell", "snail-shell", "snail-shell", "worn-dirk", "plain-rock", "worn-cap"}},
		Items: []*pb.ItemInfo{
			{Id: "snail-shell", Name: "Empty Snail Shell", Tier: "common", Discardable: true},
			{Id: "worn-dirk", Name: "Worn Dirk", Tier: "common", Slot: "main_hand", Discardable: true},
			{Id: "plain-rock", Name: "Plain Rock", Tier: "common"},
			{Id: "worn-cap", Name: "Worn Cap", Tier: "common", Slot: "head"},
		}}}})
	a := &App{char: true}
	a.mouse.charTab.Tab = screen.TabBags
	return a, m
}

// keys presses each key on the character view and returns the last action.
func keys(a *App, m *model.Model, ks ...string) Action {
	var act Action
	for _, k := range ks {
		act = a.charKey(k, m)
	}
	return act
}

func TestDiscardFollowsTheServersMarkAlone(t *testing.T) {
	for _, tc := range []struct {
		name     string
		tab, cur int
		ask      bool
	}{
		{"marked stack", screen.TabBags, 0, true},
		{"marked gear", screen.TabBags, 1, true},
		{"unmarked, though Common and unpriced", screen.TabBags, 2, false},
		{"unmarked gear", screen.TabBags, 3, false},
		{"the Gear tab", screen.TabGear, 0, false},
	} {
		a, m := bagsOf()
		sb := &a.mouse.charTab
		sb.Tab, sb.Cur[tc.tab] = tc.tab, tc.cur
		act := keys(a, m, "x")
		if got := sb.Discard != nil; got != tc.ask || act.Kind == DiscardItem {
			t.Errorf("%s: asked %v (want %v), action %v", tc.name, got, tc.ask, act.Kind)
		}
	}
}

func TestOneKeyPressNeverDiscards(t *testing.T) {
	for _, k := range []string{"x", "enter", "y", "space", "d", "u", "X", "delete"} {
		a, m := bagsOf()
		if act := keys(a, m, k); act.Kind == DiscardItem {
			t.Errorf("%q alone discarded", k)
		}
	}
	a, m := bagsOf()
	if act := keys(a, m, "x", "esc"); act.Kind == DiscardItem || a.mouse.charTab.Discard != nil || !a.char {
		t.Errorf("Esc did not keep the item and close only the question: %+v", act)
	}
	if act := keys(a, m, "x", "x", "y"); act.Kind != DiscardItem || act.ID != "snail-shell" || act.Note != "3 Empty Snail Shells" {
		t.Errorf("the yes did not discard the shells: %+v", act)
	}
}

func TestDiscardSendsTheCountChosen(t *testing.T) {
	for _, tc := range []struct {
		cur  int
		ks   []string
		want int
	}{
		{0, []string{"enter"}, 3},
		{0, []string{"down", "enter"}, 2},
		{0, []string{"down", "down", "down", "down", "enter"}, 1},
		{0, []string{"1", "enter"}, 1},
		{0, []string{"9", "enter"}, 3},
		{0, []string{"1", "backspace", "2", "enter"}, 2},
		{1, []string{"up", "enter"}, 1},
	} {
		a, m := bagsOf()
		a.mouse.charTab.Cur[screen.TabBags] = tc.cur
		act := keys(a, m, append([]string{"x"}, tc.ks...)...)
		if act.Kind != DiscardItem || act.Count != tc.want {
			t.Errorf("%v: %+v, want a discard of %d", tc.ks, act, tc.want)
		}
	}
}
