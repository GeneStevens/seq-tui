package screen_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protojson"
)

// fixture loads a message the server sent (testdata/rewards: the server's own
// fixtures of the Rekindling's rewards).
func fixture(t *testing.T, name string) *pb.ServerMessage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "rewards", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	msg := &pb.ServerMessage{}
	if err := protojson.Unmarshal(data, msg); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return msg
}

var fixtureSeq uint64 = 1000

// feed applies fixtures in order; each event takes the next sequence number, as
// the server's own would.
func feed(t *testing.T, m *model.Model, names ...string) {
	t.Helper()
	for _, n := range names {
		msg := fixture(t, n)
		if e := msg.GetEvent(); e != nil {
			fixtureSeq++
			e.Seq = fixtureSeq
		}
		m.Apply(msg)
	}
}

// fixtureWorld is a world with the classes and the zone's map, in which the
// fixture's snapshot has been told.
func fixtureWorld(t *testing.T, names ...string) *model.Model {
	t.Helper()
	m := model.New()
	apply(m,
		&pb.ServerMessage{Body: &pb.ServerMessage_ZoneMap{ZoneMap: &pb.ZoneMap{Space: "thornwick", Name: "Thornwick", ViewRadiusMm: 20000, Bounds: &pb.Rect{MaxX: 40000, MaxY: 40000}}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{Classes: []*pb.ClassInfo{{Id: "warrior", Name: "Warrior"}, {Id: "cleric", Name: "Dawn Cleric"}}}}})
	feed(t, m, names...)
	return m
}

// statsView is the character screen on its Stats tab, the character sheet.
func statsView() screen.View {
	return screen.View{Char: true, Side: &screen.Sidebar{Tab: screen.TabStats}}
}

// withAbility gives the world's character one ability in slot 1: a bar to show.
func withAbility(m *model.Model) {
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "thornwick", Seq: 9000, GameTimeMs: 1000,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Level: 1, Hp: 10, MaxHp: 10, Pos: &pb.Pos{X: 1000, Y: 2000}},
			Abilities: []*pb.AbilityInfo{{Id: "strike", Name: "Strike"}}, Slots: []*pb.AbilitySlot{{Slot: 1, Ability: "strike"}}}}}})
}

func TestEmbersPage(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards")
	out := render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageEmbers}})
	mustHave(t, out, "Embers and boons", "3 earned, 1 spent, 2 unspent; 1 may still buy boons",
		"Vigor", "rank 1", "+5% max hp", "(vigor)",
		"unbroken", "holding", "alone", "broken", "unbroken over all your runs: taken 2, broken 0, kept 1",
		"/boon ID previews what an ember buys")
	mustLack(t, out, "An ember would buy", "off the Roll")
}

func TestEmbersPageShowsTheBoonPreviewAndSaysItIsFinal(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards")
	feed(t, m, "event_rekindle_boon_preview")
	out := render(m, screen.View{Rekindle: &screen.Rekindle{NPC: "binder", Page: screen.PageEmbers}})
	mustHave(t, out, "An ember would buy", "An ember would buy rank 1 of Vigor: confirm within two minutes",
		"rank 1 of 3, 5% of the base max hp", "1 ember(s) unspent", "A spent ember is final", "The offer holds for 120 s",
		"Type /boon confirm vigor to spend the ember, for good")
	feed(t, m, "event_rekindle_ember_spent")
	out = render(m, screen.View{Rekindle: &screen.Rekindle{NPC: "binder", Page: screen.PageEmbers}})
	mustLack(t, out, "An ember would buy", "A spent ember is final")
	mustHave(t, out, "3 earned, 2 spent, 1 unspent")
}

func TestEmbersPageKeepsOffTheRollNotice(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards")
	m.Self.Rekindle.Private = true
	mustHave(t, render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageEmbers}}), "You are off the Roll of the Hearth", "set public on")
}

// With none of the rewards sent, the page says so and the sheet shows nothing of them.
func TestNoRewardsShowsNothing(t *testing.T) {
	m := rekindledWorld(nil)
	mustHave(t, render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageEmbers}}), "You have no embers, boons or vows")
	mustHave(t, render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageEcho}}), "You have no Echo, and none is on offer")
	mustLack(t, render(m, statsView()), "Boons:", "Vows:", "Echo:")
	withAbility(m)
	out := render(m, screen.View{})
	mustHave(t, out, "keys 1-8", "1 Strike")
	mustLack(t, out, "keys 1-9", "News:")
}

func TestSheetShowsBoonsVowsAndEcho(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards")
	out := render(m, statsView())
	mustHave(t, out, "Boons: Vigor 1", "Vows: unbroken (holding), alone (broken)")
	m = fixtureWorld(t, "snapshot_rekindled_echo")
	m.Self.Sheet = &pb.CharacterSheet{Level: 1, MaxHp: 50} // the echo fixture carries no sheet
	out = render(m, statsView())
	mustHave(t, out, "Echo: Bash, key 9")
	mustLack(t, out, "Boons:", "Vows:")
	m.Self.Rekindle.Echo.Active = false
	mustHave(t, render(m, statsView()), "Echo: Bash, silent")
}

func TestEchoShownInTheAbilityBarAndSlotScreen(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_echo")
	out := render(m, screen.View{})
	mustHave(t, out, "keys 1-9", "9 Bash")
	out = render(m, screen.View{Slots: &screen.Slots{}})
	mustHave(t, out, "9  Bash", "your Echo: its key, not a slot to set")
	m.Self.Rekindle.Echo.Active = false
	mustHave(t, render(m, screen.View{}), "9 Bash silent")
}

func TestEchoPageListsTheChoicesAndThePreview(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_echo")
	out := render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageEcho}})
	mustHave(t, out, "Your Echo", "Bash (warrior:warrior-bash), key 9", "It changes only at your next Rekindling")

	m = rekindledWorld(&pb.RekindleInfo{Count: 1, EchoOffer: []*pb.EchoOption{{ClassId: "warrior", AbilityId: "warrior-bash", Name: "Bash", Level: 1, Resource: "endurance"}}})
	out = render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageEcho}})
	mustHave(t, out, "You have no Echo yet", "Bash (warrior:warrior-bash, level 1, paid from endurance)", "/echo CLASS:ABILITY shows one")
	feed(t, m, "event_rekindle_echo_preview")
	out = render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageEcho}})
	mustHave(t, out, "Previewed", "You may carry Bash with you as your Echo", "Bash (warrior:warrior-bash), level 1, key 9",
		"Type /echo confirm warrior:warrior-bash to take it")
}

func TestRollPage(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards", "roll")
	all := render(m, screen.View{Rekindle: &screen.Rekindle{NPC: "hearth_roll", Page: screen.PageRoll}})
	mustHave(t, all, "The Roll of the Hearth", "Season 3, ends 18 Sep 2026",
		"Most Rekindlings, all time", "1. Aria <the Rekindled>  2", "2. Bram  1",
		"Most Rekindlings this season", "Most recent Rekindlings", "Aria <the Rekindled> (2): Warrior to Dawn Cleric",
		"Keepers of the vows", "unbroken")
	for filter, want := range map[string][]string{
		"all":    {"all time", "2. Bram"},
		"season": {"this season"},
		"recent": {"Most recent Rekindlings", "Warrior to Dawn Cleric"},
		"vows":   {"Keepers of the vows", "unbroken"},
	} {
		out := render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageRoll, Filter: filter}})
		mustHave(t, out, want...)
		for other, lines := range map[string]string{"all": "all time", "season": "this season", "recent": "Most recent", "vows": "Keepers of the vows"} {
			if other != filter {
				mustLack(t, out, lines)
			}
		}
	}
}

func TestRollPageWithoutSeasonsOrAnyRoll(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards")
	mustHave(t, render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageRoll}}), "The Roll has not been read")
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Roll{Roll: &pb.RollBoard{Npc: "hearth_roll", Top: 10}}})
	mustHave(t, render(m, screen.View{Rekindle: &screen.Rekindle{Page: screen.PageRoll}}), "This world keeps no seasons.", "no seasons here", "nobody yet")
}

// The preview shows the vows, the Echoes and the kept bank where the server offered them.
func TestRekindlePreviewShowsRewards(t *testing.T) {
	m := rekindledWorld(nil)
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 5, GameTimeMs: 2000, Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{
		Kind: "preview", Npc: "isolde", Text: "Isolde offers: unbroken breaks at your first death; alone, when you join a party.",
		Preview: &pb.RekindlePreviewInfo{Token: "t", ExpiresAtMs: 120000, Count: 2, Classes: []string{"warrior", "cleric"}, Resets: []string{"your level"},
			BankKept: true, Embers: 2, Vows: []string{"unbroken", "alone"}, Echo: "warrior:warrior-bash",
			Echoes: []*pb.EchoOption{{ClassId: "warrior", AbilityId: "warrior-taunt", Name: "Taunt", Level: 1, ForClasses: []string{"cleric"}}}}}}}}})
	out := render(m, screen.View{Rekindle: &screen.Rekindle{NPC: "isolde"}})
	mustHave(t, out, "unbroken breaks at your first death", "Your bank and purse stay open", "Embers unspent after it: 2",
		"Vows you may take for the run", "  unbroken", "  alone",
		"Echoes you may take", "Yours now: warrior:warrior-bash", "Taunt (warrior:warrior-taunt, level 1) for: cleric",
		"/rekindle confirm CLASS [VOW ...] [echo=CLASS:ABILITY]")
	mustLack(t, out, "locked for deposits only")
}

func TestRekindlePreviewWithoutRewardsIsAsBefore(t *testing.T) {
	m := rekindledWorld(nil)
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 5, GameTimeMs: 2000, Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{
		Kind: "preview", Npc: "isolde", Preview: &pb.RekindlePreviewInfo{Token: "t", Count: 1, Classes: []string{"warrior"}, Banked: 3, Purse: 5}}}}}})
	out := render(m, screen.View{Rekindle: &screen.Rekindle{NPC: "isolde"}})
	mustHave(t, out, "locked for deposits only", "/rekindle confirm CLASS to Rekindle")
	mustLack(t, out, "Vows you may take", "Echoes you may take", "Embers unspent", "[VOW", "echo=")
}

// A news line is in the message pane under its own mark, and no banner is raised.
func TestNewsLineInTheLog(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards", "announcement_news")
	out := render(m, screen.View{})
	mustHave(t, out, "~", "News: Aria the Rekindled has Rekindled (2).")
}

// The sheet shows the show_headgear setting (SEQ-430): shown by default, hidden
// when the server says so, with the command that flips it.
func TestSheetShowsTheHeadgearSetting(t *testing.T) {
	m := fixtureWorld(t, "snapshot_rekindled_rewards")
	mustHave(t, render(m, statsView()), "Headgear: shown", "/set headgear off")
	m.Self.HideHeadgear = true
	out := render(m, statsView())
	mustHave(t, out, "Headgear: hidden", "/set headgear on")
	mustLack(t, out, "Headgear: shown")
}
