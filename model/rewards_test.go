package model_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protojson"
)

// fixtureSeq numbers the events the fixtures carry, which all share one sequence
// number: the model takes an event once.
var fixtureSeq uint64 = 1000

// server loads a message the server sent, as the server's own fixtures record it.
func server(t *testing.T, name string) *pb.ServerMessage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "rewards", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	msg := &pb.ServerMessage{}
	if err := protojson.Unmarshal(data, msg); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if e := msg.GetEvent(); e != nil {
		fixtureSeq++
		e.Seq = fixtureSeq
	}
	return msg
}

// rekindleNow applies a rekindle event the server sends next.
func rekindleNow(m *model.Model, r *pb.RekindleEvent) {
	fixtureSeq++
	rekindleEvent(m, fixtureSeq, r)
}

func rewardsWorld(t *testing.T, snapshot string) *model.Model {
	t.Helper()
	m := model.New()
	if snapshot != "" {
		m.Apply(server(t, snapshot))
	}
	return m
}

// The embers, boons and vows of the record are what the server sent, and the
// unspent embers are its earned less its spent.
func TestEmbersBoonsAndVowsFromTheRecord(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_rewards")
	k := m.Self.Rekindle
	if !m.HasRewards() || k.GetEmbers() != 3 || k.GetSpent() != 1 || m.Unspent() != 2 || k.GetEmberCapLeft() != 1 {
		t.Errorf("embers: has %v, record %v, unspent %d", m.HasRewards(), k, m.Unspent())
	}
	if got := m.BoonID("vigor"); got != "vigor" {
		t.Errorf("BoonID(vigor) = %q", got)
	}
	if got := m.BoonID(" VIGOR "); got != "vigor" {
		t.Errorf("BoonID by name = %q", got)
	}
	if got := m.BoonID("nonesuch"); got != "nonesuch" {
		t.Errorf("an unknown boon is sent as typed, got %q", got)
	}
	if got := model.BoonEffect(k.GetBoons()[0]); got != "+5% max hp" {
		t.Errorf("BoonEffect = %q", got)
	}
	if got := []string{model.VowState(k.GetVows()[0]), model.VowState(k.GetVows()[1])}; got[0] != "holding" || got[1] != "broken" {
		t.Errorf("vow states = %v", got)
	}
}

// Nothing is kept or shown when the server sends none of the rewards.
func TestNoRewardsWhenTheServerSendsNone(t *testing.T) {
	m := rewardsWorld(t, "")
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Pos: &pb.Pos{}}}}}})
	if m.HasRewards() || m.Unspent() != 0 || m.BoonPrev != nil || m.EchoPrev != nil || m.Roll != nil || m.Self.Echo.Ability != "" {
		t.Errorf("rewards held with none sent: %+v %+v", m.Self.Rekindle, m.Self.Echo)
	}
	if m.EchoActive() || len(m.EchoChoices()) != 0 {
		t.Error("an Echo is held with none sent")
	}
}

// A boon preview is held with its token until the ember is spent, which raises the
// boon's ranks and counts the ember spent; a lapsed or cancelled one is dropped.
func TestBoonPreviewThenEmberSpent(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_rewards")
	m.Apply(server(t, "event_rekindle_boon_preview"))
	o := m.BoonPrev
	if o == nil || o.Token() != "3a7d0c9e1f2b4c58" || o.NPC != "binder" || o.Info.GetBoonId() != "vigor" || o.Info.GetMaxRanks() != 3 {
		t.Fatalf("boon preview = %+v", o)
	}
	if o.Expired(1000) || !o.Expired(160550) {
		t.Error("the preview's expiry is the server's game time")
	}
	m.Apply(server(t, "event_rekindle_ember_spent"))
	k := m.Self.Rekindle
	if m.BoonPrev != nil || k.GetSpent() != 2 || k.GetEmberCapLeft() != 0 || k.GetBoons()[0].GetRanks() != 1 {
		t.Errorf("after the spend: preview %v, record %v", m.BoonPrev, k)
	}
	if m.RekindleKind != "ember_spent" || m.RekindleLast != "You spend an ember: Vigor is now rank 1." {
		t.Errorf("the server's line: %q %q", m.RekindleKind, m.RekindleLast)
	}
	m.Apply(server(t, "event_rekindle_boon_preview"))
	rekindleNow(m, &pb.RekindleEvent{Kind: "boon_expired"})
	if m.BoonPrev != nil {
		t.Error("an expired preview is kept")
	}
}

// A boon bought for the first time joins the record, named by its preview.
func TestFirstRankOfABoonJoinsTheRecord(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_echo")
	m.Apply(server(t, "event_rekindle_boon_preview"))
	m.Apply(server(t, "event_rekindle_ember_spent"))
	bs := m.Self.Rekindle.GetBoons()
	if len(bs) != 1 || bs[0].GetId() != "vigor" || bs[0].GetName() != "Vigor" || bs[0].GetRanks() != 1 {
		t.Errorf("boons = %v", bs)
	}
	// What the new rank adds is the preview's, not 0% until the next sheet.
	if got := model.BoonEffect(bs[0]); got != "+5% max hp" {
		t.Errorf("a new boon reads %q", got)
	}
}

// A vow broken, kept or taken updates the run's vows; a vow not held is added.
func TestVowEvents(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_rewards")
	rekindleNow(m, &pb.RekindleEvent{Kind: "vow_kept", Vow: "unbroken", Text: "Your vow unbroken is kept."})
	vs := m.Self.Rekindle.GetVows()
	if model.VowState(vs[0]) != "kept" {
		t.Errorf("unbroken = %s", model.VowState(vs[0]))
	}
	m.Apply(server(t, "event_rekindle_vow_broken"))
	if got := model.VowState(m.Self.Rekindle.GetVows()[1]); got != "broken" {
		t.Errorf("alone = %s", got)
	}
	rekindleNow(m, &pb.RekindleEvent{Kind: "vow_taken", Vow: "fasting"})
	if vs := m.Self.Rekindle.GetVows(); len(vs) != 3 || vs[2].GetId() != "fasting" || model.VowState(vs[2]) != "holding" {
		t.Errorf("vows = %v", vs)
	}
	var lines []string
	for _, e := range m.Log {
		if e.Kind == "rekindle" {
			lines = append(lines, e.Text)
		}
	}
	if len(lines) < 2 || lines[1] != "Your vow alone is broken." {
		t.Errorf("the server's break line is in the log: %v", lines)
	}
}

// The Echo comes in the snapshot's slot 9: it is in the model's slots, usable by
// its key, and its choices are the server's.
func TestEchoInSlotNine(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_echo")
	if m.Self.Echo.Ability != "warrior-bash" || m.SlotOf("warrior-bash") != model.EchoSlot || !m.EchoActive() {
		t.Errorf("echo %+v slot %d active %v", m.Self.Echo, m.SlotOf("warrior-bash"), m.EchoActive())
	}
	if g, _ := m.Slot(model.EchoSlot, 23000); g == model.SlotEmpty {
		t.Error("slot 9 is empty")
	}
	if g, _ := m.Slot(model.EchoSlot+1, 0); g != model.SlotEmpty {
		t.Error("there is no slot 10")
	}
	if m.Self.Slots[0].Ability != "" {
		t.Error("slot 9 leaked into slot 1")
	}
	cs := m.EchoChoices()
	if len(cs) != 1 || cs[0].GetAbilityId() != "warrior-taunt" {
		t.Errorf("choices = %v", cs)
	}
	for _, c := range []struct{ typed, want string }{
		{"warrior:warrior-taunt", "warrior:warrior-taunt"},
		{"WARRIOR:Warrior-Taunt", "warrior:warrior-taunt"},
		{"taunt", "warrior:warrior-taunt"},
		{"warrior-taunt", "warrior:warrior-taunt"},
		{"bash", "bash"},
	} {
		if got := m.EchoID(c.typed); got != c.want {
			t.Errorf("EchoID(%q) = %q, want %q", c.typed, got, c.want)
		}
	}
}

// A silent Echo (the record says it is not active) is not usable.
func TestSilentEcho(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_echo")
	m.Self.Rekindle.Echo.Active = false
	if m.EchoActive() {
		t.Error("a silent Echo is active")
	}
}

// An Echo previewed is held with its token; choosing it fills the slot and the
// record and drops the offer.
func TestEchoPreviewThenChosen(t *testing.T) {
	m := rewardsWorld(t, "")
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "char-aria", Name: "Aria", Pos: &pb.Pos{}}, Rekindle: &pb.RekindleInfo{Count: 1,
			EchoOffer: []*pb.EchoOption{{ClassId: "warrior", AbilityId: "warrior-bash", Name: "Bash", Level: 1}}}}}}})
	m.Apply(server(t, "event_rekindle_echo_preview"))
	o := m.EchoPrev
	if o == nil || o.Token() != "5c2e9a1d7b3f4e60" || o.Ref() != "warrior:warrior-bash" || o.Info.GetSlot() != 9 {
		t.Fatalf("echo preview = %+v", o)
	}
	m.Apply(server(t, "event_rekindle_echo_chosen"))
	e := m.Self.Rekindle.GetEcho()
	if m.EchoPrev != nil || e.GetName() != "Bash" || e.GetSlot() != 9 || len(m.Self.Rekindle.GetEchoOffer()) != 0 || m.Self.Echo.Ability != "warrior-bash" {
		t.Errorf("after the choice: preview %v, echo %v, offer %v, slot %v", m.EchoPrev, e, m.Self.Rekindle.GetEchoOffer(), m.Self.Echo)
	}
	if m.RekindleLast != "Bash echoes in you now: it is yours in slot 9." {
		t.Errorf("the server's line: %q", m.RekindleLast)
	}
}

// A confirmed Rekindling drops the previews of boons and Echoes.
func TestConfirmDropsRewardPreviews(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_rewards")
	m.Apply(server(t, "event_rekindle_boon_preview"))
	m.Apply(server(t, "event_rekindle_echo_preview"))
	rekindleNow(m, &pb.RekindleEvent{Kind: "confirm", Count: 4})
	if m.BoonPrev != nil || m.EchoPrev != nil {
		t.Error("previews outlive the Rekindling")
	}
}

// public_rekindling sets and clears the record's private flag.
func TestPublicSetting(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_rewards")
	rekindleNow(m, &pb.RekindleEvent{Kind: "public_rekindling", PublicRekindling: false, Text: "You are off the Roll."})
	if !m.Self.Rekindle.GetPrivate() || m.RekindleKind != "public_rekindling" {
		t.Error("off did not set private")
	}
	m.Apply(server(t, "event_rekindle_public"))
	if m.Self.Rekindle.GetPrivate() || m.RekindleLast != "You are on the Roll of the Hearth and in its news again." {
		t.Errorf("on: private %v, line %q", m.Self.Rekindle.GetPrivate(), m.RekindleLast)
	}
}

// A news line of the world is a line in the log under its own kind: no banner, no
// "Server:" prefix; the operators' announcement still has both.
func TestNewsLineIsItsOwnChannel(t *testing.T) {
	m := rewardsWorld(t, "snapshot_rekindled_rewards")
	m.Apply(server(t, "announcement_news"))
	if m.Banner != nil {
		t.Error("a news line raised the banner")
	}
	last := m.Log[len(m.Log)-1]
	if last.Kind != "hearth_news" || last.Text != model.NewsPrefix+"Aria the Rekindled has Rekindled (2)." {
		t.Errorf("news line = %+v", last)
	}
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Text: "Restart at noon"}}})
	last = m.Log[len(m.Log)-1]
	if m.Banner == nil || last.Kind != "announcement" || last.Text != model.ServerPrefix+"Restart at noon" {
		t.Errorf("announcement = %+v banner %v", last, m.Banner)
	}
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Kind: "news"}}})
	if got := len(m.Log); m.Log[got-1] != last {
		t.Error("an empty news line was logged")
	}
}

// The Roll is kept as the server sent it, and its board is only the NPC the server
// marks.
func TestRollKept(t *testing.T) {
	m := rewardsWorld(t, "snapshot_roll_board")
	if m.Roll != nil || m.RollN != 0 {
		t.Error("a Roll before one was read")
	}
	m.Apply(server(t, "roll"))
	r := m.Roll
	if m.RollN != 1 || r.GetSeason() != 3 || len(r.GetAllTime()) != 2 || r.GetRecent()[0].GetClassTo() != "cleric" || r.GetVows()[0].GetVow() != "unbroken" {
		t.Errorf("roll = %v", r)
	}
}

// The board is the NPC the server marks, however far, and not one named like it.
func TestRollBoardIsTheMarkedNPC(t *testing.T) {
	m := rewardsWorld(t, "snapshot_roll_board")
	if got := m.RollBoard().GetId(); got != "hearth-board" {
		t.Errorf("board = %q, want the marked NPC", got)
	}
	// reading the Roll elsewhere does not move the board
	m.Apply(server(t, "roll"))
	if got := m.RollBoard().GetId(); got != "hearth-board" {
		t.Errorf("board after a read = %q", got)
	}
}

// An NPC whose id, name or role says roll is not the board without the mark, and
// with no mark known there is no board.
func TestUnmarkedRollNPCIsNoBoard(t *testing.T) {
	m := rewardsWorld(t, "snapshot_roll_unmarked")
	if got := m.RollBoard(); got != nil {
		t.Errorf("an unmarked NPC was taken as the board: %v", got)
	}
	m.Apply(server(t, "roll"))
	if got := m.RollBoard(); got != nil {
		t.Errorf("a Roll read made %v the board", got)
	}
	if got := model.New().RollBoard(); got != nil {
		t.Errorf("a board with nobody known: %v", got)
	}
}

// A board that appears later, as the server tells it, is found by its mark; the
// nearest of two marked ones is taken.
func TestRollBoardAppears(t *testing.T) {
	m := rewardsWorld(t, "snapshot_roll_unmarked")
	m.Apply(server(t, "event_npc_appeared_roll_board"))
	if got := m.RollBoard().GetId(); got != "hearth_roll" {
		t.Errorf("board = %q", got)
	}
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 9000, Body: &pb.Event_NpcAppeared{NpcAppeared: &pb.NpcAppeared{
		Npc: &pb.NpcInfo{Id: "near-board", RollBoard: true, Pos: &pb.Pos{X: 1100, Y: 2000}}}}}}})
	if got := m.RollBoard().GetId(); got != "near-board" {
		t.Errorf("nearest marked board = %q", got)
	}
}
