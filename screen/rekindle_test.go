package screen_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

func rekindledWorld(rec *pb.RekindleInfo) *model.Model {
	m := model.New()
	pos := &pb.Pos{X: 10000, Y: 10000}
	apply(m,
		&pb.ServerMessage{Body: &pb.ServerMessage_ZoneMap{ZoneMap: &pb.ZoneMap{Space: "z", Name: "Thornwick", ViewRadiusMm: 20000, Bounds: &pb.Rect{MaxX: 40000, MaxY: 40000}}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{Classes: []*pb.ClassInfo{{Id: "warrior", Name: "Warrior"}, {Id: "cleric", Name: "Dawn Cleric"}}}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1, GameTimeMs: 1000,
			Self:     &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Level: 1, Hp: 10, MaxHp: 10, Pos: pos}, Crowns: 12, Rekindle: rec, Class: "warrior"},
			Entities: []*pb.EntityState{{Id: "cora", Name: "Cora", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Level: 40, Class: "cleric", Title: "the Kindled", Pos: &pb.Pos{X: 10500, Y: 10000}, Hp: 10, MaxHp: 10}},
			Npcs: []*pb.NpcInfo{
				{Id: "isolde", Name: "Isolde", Title: "Binder", Role: "binder", ReachMm: 5000, Pos: pos},
				{Id: "bertram", Name: "Bertram", Title: "Banker", Role: "banker", ReachMm: 5000, Pos: pos},
			}}}})
	m.Self.Name = "Hale"
	return m
}

func render(m *model.Model, v screen.View) string {
	v.Conn = screen.ConnOnline
	return screen.Render(m, v, 140, 45, screen.Plain())
}

func mustHave(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(out, s) {
			t.Errorf("the screen lacks %q:\n%s", s, out)
		}
	}
}

func mustLack(t *testing.T, out string, not ...string) {
	t.Helper()
	for _, s := range not {
		if strings.Contains(out, s) {
			t.Errorf("the screen has %q:\n%s", s, out)
		}
	}
}

// The title stands beside the name in the who list; a character with none has the
// bare name.
func TestWhoShowsTitlesBesideNames(t *testing.T) {
	m := rekindledWorld(nil)
	out := render(m, screen.View{Social: &screen.SocialUI{Tab: screen.TabWho, WhoAsked: true, Who: []*pb.WhoEntry{
		{Name: "Cora", ClassId: "cleric", Level: 40, Zone: "Thornwick", Title: "the Kindled"},
		{Name: "Dane", ClassId: "warrior", Level: 12, Zone: "Thornwick"},
	}}})
	mustHave(t, out, "Cora <the Kindled>", "Dane ")
	mustLack(t, out, "Dane <")
}

// The party panel and the look card carry the title.
func TestPartyAndLookShowTitles(t *testing.T) {
	m := rekindledWorld(&pb.RekindleInfo{Count: 1, Title: "the Kindled"})
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_Party{Party: &pb.PartyState{Id: "p", Leader: "Hale", Members: []*pb.PartyMemberInfo{
		{Name: "Hale", Online: true, Leader: true},
		{Name: "Cora", Online: true, Zone: "Thornwick", Level: 40, Hp: 10, MaxHp: 10, Title: "the Kindled"},
		{Name: "Dane", Online: true, Zone: "Thornwick", Level: 12, Hp: 10, MaxHp: 10}}}}})
	mustHave(t, render(m, screen.View{}), "Cora <the Kindled>  Lv 40", "Dane  Lv 12")
	lines := screen.LookLines(m, "cora", 60)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "Cora <the Kindled>  Lv 40") {
		t.Errorf("look card %q", lines)
	}
}

// The whois card has the title; the character sheet has the count and the title,
// and neither at count 0.
func TestWhoisCardAndSheetCount(t *testing.T) {
	c := &screen.CharCard{Name: "Cora", State: screen.CardFound, Class: "cleric", Level: 40, Online: true, Zone: "Thornwick", Title: "the Kindled"}
	if got := c.Info()[0]; got != "Cora <the Kindled>" {
		t.Errorf("card head %q", got)
	}
	c.Title = ""
	if got := c.Info()[0]; got != "Cora" {
		t.Errorf("card head %q", got)
	}
	sheet := &pb.CharacterSheet{MaxHp: 100}
	for _, c := range []struct {
		rec  *pb.RekindleInfo
		want []string
		not  []string
	}{
		{&pb.RekindleInfo{Count: 3, Title: "the Thrice-Kindled"}, []string{"Rekindled 3 times: the Thrice-Kindled"}, nil},
		{&pb.RekindleInfo{Count: 1}, []string{"Rekindled once"}, []string{"Rekindled once:"}},
		{nil, nil, []string{"Rekindled"}},
		{&pb.RekindleInfo{Eligible: true}, nil, []string{"Rekindled"}},
	} {
		m := rekindledWorld(c.rec)
		m.Self.Sheet = sheet
		out := render(m, screen.View{Char: true})
		mustHave(t, out, c.want...)
		mustLack(t, out, c.not...)
	}
}

// The preview, as the server told it: what starts over, what stays, the bank note
// with the held crowns, the classes, and the way to confirm; once lapsed, it says
// so and offers nothing to confirm.
func TestRekindlePreviewScreen(t *testing.T) {
	m := rekindledWorld(&pb.RekindleInfo{Eligible: true})
	v := screen.View{Rekindle: &screen.Rekindle{NPC: "isolde"}}
	mustHave(t, render(m, v), "Rekindling at Isolde", "Asking for the preview")
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 2, GameTimeMs: 5000, Text: "Isolde: begin again?", Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{
		Kind: "preview", Npc: "isolde", Text: "Isolde: begin again?", Preview: &pb.RekindlePreviewInfo{Token: "t1", ExpiresAtMs: 125_000, Count: 2, Title: "the Twice-Kindled",
			Classes: []string{"warrior", "cleric"}, Resets: []string{"Your level, back to 1"}, Stays: []string{"Your name and your count"}, Banked: 7, Purse: 340}}}}}})
	out := render(m, v)
	mustHave(t, out, "Isolde: begin again?", "Starts over", "Your level, back to 1", "Stays", "Your name and your count",
		"7 items go to the bank, 340 crowns to the purse", "locked for deposits only", "Rekindled 2 times, the Twice-Kindled",
		"warrior", "Dawn Cleric (cleric)", "holds for 120 s", "/rekindle confirm CLASS", "doing nothing cancels")
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 3, GameTimeMs: 130_000}}})
	mustHave(t, render(m, v), "That offer has lapsed")
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 4, GameTimeMs: 131_000, Text: "The offer ran out", Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{Kind: "expired", Text: "The offer ran out"}}}}})
	mustHave(t, render(m, v), "Asking for the preview", "The offer ran out")
}

// The bank view marks the lock and says why, shows the held purse apart from the
// crowns carried, and the server's reason takes the place of the fallback once a
// withdrawal has been refused; an unlocked bank shows none of it.
func TestLockedBankView(t *testing.T) {
	traders := screen.View{Traders: &screen.Traders{NPC: "bertram", Open: true}}
	m := rekindledWorld(&pb.RekindleInfo{Count: 1, Title: "the Kindled", Locked: true, Purse: 340})
	out := render(m, traders)
	mustHave(t, out, "LOCKED: deposits only.", "Held purse: 340 crowns", "kept apart from the 12 crowns you carry", "locked: Enter is refused", "12 crowns (+340 held)")
	m.IntentSent("w1", 1, "bank_withdraw")
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_IntentResult{IntentResult: &pb.IntentResult{IntentId: "w1", Reason: "bank_locked", Text: "The vault stays shut until you meet the gate again"}}})
	mustHave(t, render(m, traders), "LOCKED: deposits only. The vault stays shut until you meet the gate again")
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 9, Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{Kind: "unlocked", Text: "open"}}}}})
	out = render(m, traders)
	mustLack(t, out, "LOCKED", "Held purse", "+340 held")
	mustHave(t, out, "Enter takes one")
}
