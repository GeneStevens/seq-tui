package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/GeneStevens/seq-tui/client"
	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protojson"
)

var fixtureSeq uint64 = 1000

// feed applies messages the server sent (testdata/rewards: the server's own
// fixtures); each event takes the next sequence number.
func feed(t *testing.T, m *model.Model, names ...string) {
	t.Helper()
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join("..", "testdata", "rewards", n+".json"))
		if err != nil {
			t.Fatal(err)
		}
		msg := &pb.ServerMessage{}
		if err := protojson.Unmarshal(data, msg); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if e := msg.GetEvent(); e != nil {
			fixtureSeq++
			e.Seq = fixtureSeq
		}
		m.Apply(msg)
	}
}

func rewardsApp(t *testing.T, names ...string) (*App, *model.Model) {
	t.Helper()
	m := model.New()
	feed(t, m, names...)
	return New(client.NewSession(client.Config{Model: m})), m
}

func TestRewardCommandsAreCommands(t *testing.T) {
	for _, c := range []string{"rekindle", "embers", "boon", "echo", "roll", "set"} {
		if got := lineVerb(c); got != c {
			t.Errorf("/%s: %q", c, got)
		}
	}
}

// The words after the class of a confirm are the vows and the Echo, as the preview
// offered them; one it did not offer goes as typed.
func TestConfirmChoices(t *testing.T) {
	m := model.New()
	feed(t, m, "snapshot_rekindled_echo")
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 5000, Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{
		Kind: "preview", Npc: "binder", Preview: &pb.RekindlePreviewInfo{Token: "t", Classes: []string{"cleric"}, Vows: []string{"unbroken", "alone"},
			Echoes: []*pb.EchoOption{{ClassId: "warrior", AbilityId: "warrior-taunt", Name: "Taunt", ForClasses: []string{"cleric"}}}}}}}}})
	for _, c := range []struct {
		extra string
		echo  string
		vows  []string
	}{
		{"", "", nil},
		{"unbroken", "", []string{"unbroken"}},
		{"UNBROKEN alone", "", []string{"unbroken", "alone"}},
		{"unbroken,alone", "", []string{"unbroken", "alone"}},
		{"echo=taunt", "warrior:warrior-taunt", nil},
		{"alone ECHO=warrior:warrior-taunt", "warrior:warrior-taunt", []string{"alone"}},
		{"fasting echo=nonesuch", "nonesuch", []string{"fasting"}},
	} {
		echo, vows := confirmChoices(m, c.extra)
		if echo != c.echo || !reflect.DeepEqual(vows, c.vows) {
			t.Errorf("confirmChoices(%q) = %q %v, want %q %v", c.extra, echo, vows, c.echo, c.vows)
		}
	}
}

// A boon or Echo confirm goes to the NPC its preview came from; a preview or a
// first step to the nearest binder.
func TestStepNPC(t *testing.T) {
	m := model.New()
	at := func(x int64) *pb.Pos { return &pb.Pos{X: x} }
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Pos: at(0)}},
		Npcs: []*pb.NpcInfo{{Id: "binder", Role: "binder", Pos: at(3000)}, {Id: "other", Role: "binder", Pos: at(9000)}}}}})
	feed(t, m, "event_rekindle_boon_preview")
	if got := stepNPC(m, false, m.BoonPrev.NPC); got != "binder" {
		t.Errorf("first step: %q", got)
	}
	if got := stepNPC(m, true, "other"); got != "other" {
		t.Errorf("confirm: %q", got)
	}
	if got := stepNPC(m, true, ""); got != "binder" {
		t.Errorf("confirm with no preview: %q", got)
	}
}

// Key 9 uses the Echo when the character has one, and does nothing else.
func TestEchoKey(t *testing.T) {
	_, plain := rewardsApp(t, "snapshot_rekindled_rewards")
	if got := playSlotKey(plain, "9"); got != 0 {
		t.Errorf("9 with no Echo is slot %d", got)
	}
	_, m := rewardsApp(t, "snapshot_rekindled_echo")
	for key, want := range map[string]int{"1": 1, "8": 8, "9": 9, "0": 0, "x": 0} {
		if got := playSlotKey(m, key); got != want {
			t.Errorf("key %q = slot %d, want %d", key, got, want)
		}
	}
	if got := slotLabel(m, 9); got != "key 9 Bash" {
		t.Errorf("slotLabel(9) = %q", got)
	}
	if got := slotWords(m, 9); got != "Bash (key 9)" {
		t.Errorf("slotWords(9) = %q", got)
	}
	if got := slotWords(m, 10); got != "key 10" {
		t.Errorf("slotWords(10) = %q", got)
	}
	// slot 9 is no slot to set: the slot screen's keys still stop at 8
	if got := slotKey("9"); got != 0 {
		t.Errorf("the slot screen takes 9: %d", got)
	}
	if got := action(Action{Kind: UseAbility}.Kind); !got {
		t.Error("an ability use is an action")
	}
}

// With none of the rewards sent, the commands say so and open nothing.
func TestRewardCommandsWithNothingSent(t *testing.T) {
	a, _ := rewardsApp(t)
	for name, r := range map[string]resultMsg{
		"embers": a.embersCommand(),
		"boon":   a.boonCommand(context.Background(), ""),
		"echo":   a.echoCommand(context.Background(), ""),
	} {
		if r.note == "" || r.bad || r.after != nil {
			t.Errorf("/%s with none sent: %+v", name, r)
		}
	}
}

func TestRewardCommandsOpenTheirPages(t *testing.T) {
	a, _ := rewardsApp(t, "snapshot_rekindled_rewards")
	r := a.embersCommand()
	if r.after == nil {
		t.Fatalf("/embers opened nothing: %+v", r)
	}
	r.after(a)
	if a.rekindle == nil || a.rekindle.Page != "embers" {
		t.Errorf("page = %+v", a.rekindle)
	}
	a.rekindle = nil
	a, _ = rewardsApp(t, "snapshot_rekindled_echo")
	r = a.echoCommand(context.Background(), "")
	r.after(a)
	if a.rekindle == nil || a.rekindle.Page != "echo" {
		t.Errorf("echo page = %+v", a.rekindle)
	}
}

// A command the client cannot read is refused with its usage, and nothing is sent.
func TestRewardCommandUsage(t *testing.T) {
	a, _ := rewardsApp(t, "snapshot_rekindled_rewards")
	ctx := context.Background()
	for name, r := range map[string]resultMsg{
		"boon confirm":     a.boonCommand(ctx, "confirm"),
		"boon two words":   a.boonCommand(ctx, "vigor extra"),
		"echo confirm":     a.echoCommand(ctx, "confirm"),
		"roll nonsense":    a.rollCommand(ctx, "nonsense"),
		"set nothing":      a.setCommand(ctx, ""),
		"set public maybe": a.setCommand(ctx, "public maybe"),
		"set other":        a.setCommand(ctx, "title on"),
	} {
		if !r.bad || r.note == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// With nobody to ask, a boon or an echo says so rather than sending.
func TestRewardCommandsWithNobodyToAsk(t *testing.T) {
	a, _ := rewardsApp(t, "snapshot_rekindled_rewards")
	ctx := context.Background()
	for name, r := range map[string]resultMsg{
		"boon preview": a.boonCommand(ctx, "vigor"),
		"echo preview": a.echoCommand(ctx, "warrior:warrior-bash"),
	} {
		if !r.bad || r.note == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// With no NPC the server marks as the board, /roll says so, plainly, and sends
// nothing, whether nobody is near or one is named like a board.
func TestRollWithNoMarkedBoard(t *testing.T) {
	ctx := context.Background()
	for _, snapshot := range []string{"snapshot_rekindled_rewards", "snapshot_roll_unmarked"} {
		a, _ := rewardsApp(t, snapshot)
		for _, arg := range []string{"", "Season", "vows"} {
			r := a.rollCommand(ctx, arg)
			if !r.bad || r.note != "There is no Roll board here." || r.after != nil {
				t.Errorf("%s /roll %q: %+v", snapshot, arg, r)
			}
		}
	}
}

// With a marked board known, /roll goes on to talk to it: it is not turned away
// for want of one. (The test session has no connection, so the talk itself fails.)
func TestRollWithAMarkedBoardAsksIt(t *testing.T) {
	a, m := rewardsApp(t, "snapshot_roll_board")
	if got := m.RollBoard().GetId(); got != "hearth-board" {
		t.Fatalf("board = %q", got)
	}
	r := a.rollCommand(context.Background(), "")
	if r.note == "There is no Roll board here." {
		t.Errorf("a marked board was not found: %+v", r)
	}
	if r := a.rollCommand(context.Background(), "nonsense"); r.note != rollUsage {
		t.Errorf("usage: %+v", r)
	}
}

// /set headgear is a /set word: a wrong word or value is the usage; an older server
// refuses the intent as unknown and the command says it is not supported.
func TestSetHeadgearWords(t *testing.T) {
	a, _ := rewardsApp(t, "snapshot_rekindled_rewards")
	for _, arg := range []string{"", "headgear", "headgear maybe", "hair on"} {
		if r := a.setCommand(context.Background(), arg); !r.bad || r.note != setUsage {
			t.Errorf("/set %q: %+v", arg, r)
		}
	}
	// Not connected: the intent is not sent, and that is said.
	if r := a.setCommand(context.Background(), "headgear off"); !r.bad || r.note != "set headgear not sent: not connected" {
		t.Errorf("/set headgear off, no connection: %+v", r)
	}
	for _, c := range []struct {
		st   model.IntentStatus
		on   bool
		note string
		bad  bool
	}{
		// The server's own reason codes and words, from the seq checkout:
		// unknown_intent: core/types.go:597, said by sim/step.go:790, "The game doesn't know that command" (core/text.go:132).
		// malformed_command: core/journal.go:91, said by server/session.go:1900 for an intent body a
		// server does not know (protocol/convert.go:366), "The game couldn't understand that command" (core/text.go:407).
		// rate_limited: server/stream.go:319, said by server/session.go:1882, "You're sending commands too fast; slow down" (core/text.go:415).
		// not_controllable: core/types.go:598, said by sim/step.go:662 to a companion, "You can't command that" (core/text.go:134).
		{model.IntentStatus{State: model.IntentDenied, Reason: "unknown_intent", Text: "The game doesn't know that command"}, true, headgearNotSupported, true},
		{model.IntentStatus{State: model.IntentDenied, Reason: "unknown_intent"}, true, headgearNotSupported, true},
		{model.IntentStatus{State: model.IntentDenied, Reason: "malformed_command", Text: "The game couldn't understand that command"}, false, headgearNotSupported, true},
		{model.IntentStatus{State: model.IntentDenied, Reason: "rate_limited", Text: "You're sending commands too fast; slow down"}, false, "You're sending commands too fast; slow down", true},
		{model.IntentStatus{State: model.IntentDenied, Reason: "not_controllable", Text: "You can't command that"}, true, "You can't command that", true},
		{model.IntentStatus{State: model.IntentDenied, Reason: "rate_limited"}, false, "too many commands too fast (rate_limited)", true},
		{model.IntentStatus{State: model.IntentAccepted}, true, "headgear is on: others see what is on your head", false},
		{model.IntentStatus{State: model.IntentAccepted}, false, "headgear is off: others no longer see what is on your head (it is still worn, with its stats)", false},
	} {
		if r := headgearResult(c.st, c.on); r.note != c.note || r.bad != c.bad {
			t.Errorf("%+v on=%v: %+v", c.st, c.on, r)
		}
	}
}
