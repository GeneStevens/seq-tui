package app

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/client"
	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protojson"
)

var standingSeq uint64 = 8000

// trainOption is a talk screen's numbered Train option.
var trainOption = regexp.MustCompile(`\d  Train\b`)

// standingApp is the world of every standing (testdata/standing), the dialogues
// named already told.
func standingApp(t *testing.T, dialogues ...string) (*App, *model.Model) {
	t.Helper()
	m := model.New()
	for _, name := range append([]string{"snapshot_standing"}, dialogues...) {
		data, err := os.ReadFile(filepath.Join("..", "testdata", "standing", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		msg := &pb.ServerMessage{}
		if err := protojson.Unmarshal(data, msg); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if e := msg.GetEvent(); e != nil {
			standingSeq++
			e.Seq = standingSeq
		}
		m.Apply(msg)
	}
	return New(client.NewSession(client.Config{Model: m})), m
}

// The talk screen lists Train only for a welcome trainer, and the key that picks
// an option picks among the ones listed.
func TestTalkScreenListsTrainOnlyWhenWelcome(t *testing.T) {
	a, m := standingApp(t, "event_dialogue_welcome", "event_dialogue_not_yet", "event_dialogue_elsewhere", "event_dialogue_outgrown", "event_dialogue_absent")
	for npc, wantTrain := range map[string]bool{
		"trainer-welcome": true, "trainer-notyet": false, "trainer-elsewhere": false, "trainer-outgrown": false, "trainer-absent": true,
	} {
		a.talk = &screen.Talk{NPC: npc}
		s := screenNow(a)
		if got := trainOption.MatchString(s); got != wantTrain {
			t.Errorf("%s: Train listed %v, want %v:\n%s", npc, got, wantTrain, s)
		}
		if !strings.Contains(s, "Buy") {
			t.Errorf("%s: the other action is gone:\n%s", npc, s)
		}
	}
	a.talk = &screen.Talk{NPC: "trainer-notyet"}
	if act := a.talkKey("2", m); act.Kind != None {
		t.Errorf("key 2 chose an option that is not listed: %+v", act)
	}
}

// The not-yet reasons are said when the command is tried: the lessons, the bind,
// the Rekindling; nothing is sent. A welcome offer sends, and an elsewhere or
// outgrown one is left to the server's own answer.
func TestNotYetIsToldWhenTheCommandIsTried(t *testing.T) {
	a, m := standingApp(t)
	for _, tc := range []struct {
		npc  string
		want Kind
		note string
	}{
		{"trainer-notyet", None, "Brenna Ironhand won't teach you yet: you need level 6."},
		{"trainer-welcome", Train, ""},
		{"trainer-elsewhere", Train, ""},
		{"trainer-outgrown", Train, ""},
		{"trainer-absent", Train, ""},
	} {
		a.traders = &screen.Traders{Open: true, NPC: tc.npc}
		act := a.tradersKey("enter", m)
		if act.Kind != tc.want || (tc.note != "" && act.Note != tc.note) || (tc.note == "" && tc.want == None) {
			t.Errorf("%s: %+v, want kind %v note %q", tc.npc, act, tc.want, tc.note)
		}
	}
	a.traders = &screen.Traders{Open: true, NPC: "binder-notyet"}
	if act := a.tradersKey("enter", m); act.Kind != None || act.Note != "Cora Wend won't bind you here yet: you can't yet." {
		t.Errorf("bind not yet: %+v", act)
	}
	a.traders = &screen.Traders{Open: true, NPC: "binder"}
	if act := a.tradersKey("enter", m); act.Kind != Bind {
		t.Errorf("bind welcome: %+v", act)
	}
}

// Talking again to a giver whose chains are all not yet says why on the status
// line, and still talks; a giver with a welcome chain, or no standing, adds nothing.
func TestTalkingAgainTellsWhyAQuestIsNotYet(t *testing.T) {
	a, m := standingApp(t, "event_dialogue_binder")
	a.talk = &screen.Talk{NPC: "binder"}
	act := a.talkKey("g", m)
	if act.Kind != Talk || act.NPC != "binder" || act.Hint != "Isolde Fenn won't give you Grave Goods yet: you need level 6." {
		t.Errorf("binder: %+v", act)
	}
	for _, npc := range []string{"giver-welcome", "giver-mixed", "trainer-absent"} {
		a.talk = &screen.Talk{NPC: npc}
		if act := a.talkKey("g", m); act.Kind != Talk || act.Hint != "" {
			t.Errorf("%s: %+v", npc, act)
		}
	}
}

// The talk screen lists only the welcome chains.
func TestTalkScreenListsOnlyWelcomeQuestChains(t *testing.T) {
	a, _ := standingApp(t, "event_dialogue_binder", "event_dialogue_giver_mixed")
	a.talk = &screen.Talk{NPC: "giver-mixed"}
	if s := screenNow(a); !strings.Contains(s, "Wolves") || strings.Contains(s, "Bears") {
		t.Errorf("giver-mixed:\n%s", s)
	}
	a.talk = &screen.Talk{NPC: "binder"}
	if s := screenNow(a); strings.Contains(s, "Grave Goods") || strings.Contains(s, "Quests they hold") {
		t.Errorf("binder:\n%s", s)
	}
}

// /rekindle at a binder the server says is not yet for the Rekindling says why,
// and sends nothing.
func TestRekindleTriedNotYetSaysWhy(t *testing.T) {
	a, _ := standingApp(t)
	got := a.rekindleCommand(context.Background(), "")
	if want := "Isolde Fenn won't Rekindle you yet: you need level 12."; got.note != want || !got.bad {
		t.Errorf("got %q (bad %v), want %q", got.note, got.bad, want)
	}
}
