package model_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protojson"
)

var standingSeq uint64 = 5000

// standingWorld applies the snapshot of NPCs in every standing, then the
// dialogues named: the server's own shapes, from testdata/standing.
func standingWorld(t *testing.T, dialogues ...string) *model.Model {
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
	return m
}

func actions(opts []*pb.DialogueOption) []string {
	var out []string
	for _, o := range opts {
		out = append(out, o.GetAction())
	}
	return out
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A talk lists the train action only for a welcome offer: a not_yet, elsewhere
// or outgrown trainer lists none, and what is not a train, bind or Rekindling
// action stays.
func TestTalkListsTheTrainActionOnlyWhenWelcome(t *testing.T) {
	m := standingWorld(t, "event_dialogue_welcome", "event_dialogue_not_yet", "event_dialogue_elsewhere", "event_dialogue_outgrown")
	for _, tc := range []struct {
		npc  string
		want []string
	}{
		{"trainer-welcome", []string{"train", "buy"}},
		{"trainer-notyet", []string{"buy"}},
		{"trainer-elsewhere", []string{"buy"}},
		{"trainer-outgrown", []string{"buy"}},
	} {
		if got := actions(m.TalkOptions(tc.npc)); !same(got, tc.want) {
			t.Errorf("%s lists %v, want %v", tc.npc, got, tc.want)
		}
	}
}

// With no standing from the server, every option is listed and no reason is given.
func TestNoStandingFromTheServerChangesNothing(t *testing.T) {
	m := standingWorld(t, "event_dialogue_absent")
	if got := actions(m.TalkOptions("trainer-absent")); !same(got, []string{"train", "buy"}) {
		t.Errorf("lists %v", got)
	}
	if m.StandingsOf("trainer-absent") != nil {
		t.Errorf("standings from nowhere: %v", m.StandingsOf("trainer-absent"))
	}
	if why := m.NotYetWhy("trainer-absent", model.OfferTrain, ""); why != "" {
		t.Errorf("a reason from nowhere: %q", why)
	}
	if why := m.QuestNotYetWhy("trainer-absent"); why != "" {
		t.Errorf("a quest reason from nowhere: %q", why)
	}
	if got := m.TalkOptions("nobody"); got != nil {
		t.Errorf("an NPC never talked to lists %v", got)
	}
}

// The binder's bind stays while the Rekindling it is not yet ready for is left
// out; when the bind itself stands not yet, it is left out too.
func TestServiceActionsFollowTheirOwnStanding(t *testing.T) {
	m := standingWorld(t, "event_dialogue_binder", "event_dialogue_binder_notyet")
	if got := actions(m.TalkOptions("binder")); !same(got, []string{"bind", "buy"}) {
		t.Errorf("binder lists %v", got)
	}
	if got := actions(m.TalkOptions("binder-notyet")); len(got) != 0 {
		t.Errorf("a binder that is not yet for either lists %v", got)
	}
}

// A not_yet offer is told in the server's reason, in plain words, for the NPC
// and offer the command is tried on; a welcome, elsewhere or outgrown one is not
// (the server answers those itself).
func TestNotYetReasonsInPlainWords(t *testing.T) {
	m := standingWorld(t)
	for _, tc := range []struct {
		npc, kind, id, want string
	}{
		{"trainer-notyet", model.OfferTrain, "", "Brenna Ironhand won't teach you yet: you need level 6."},
		{"binder", model.OfferService, model.ServiceRekindle, "Isolde Fenn won't Rekindle you yet: you need level 12."},
		{"binder-notyet", model.OfferService, model.ServiceBind, "Cora Wend won't bind you here yet: you can't yet."},
		{"binder", model.OfferQuest, "grave-goods", "Isolde Fenn won't give you Grave Goods yet: you need level 6."},
		{"giver-mixed", model.OfferQuest, "bears", "Hob Reed won't give you Bears yet: finish the quest wolves first."},
		{"binder", model.OfferService, model.ServiceBind, ""},
		{"trainer-welcome", model.OfferTrain, "", ""},
		{"trainer-elsewhere", model.OfferTrain, "", ""},
		{"trainer-outgrown", model.OfferTrain, "", ""},
		{"trainer-absent", model.OfferTrain, "", ""},
	} {
		if got := m.NotYetWhy(tc.npc, tc.kind, tc.id); got != tc.want {
			t.Errorf("%s %s %s: %q, want %q", tc.npc, tc.kind, tc.id, got, tc.want)
		}
	}
}

func TestReasonWords(t *testing.T) {
	for reason, want := range map[string]string{
		"level:6":        "you need level 6",
		"quest:grave":    "finish the quest grave first",
		"condition:ally": "come back later",
		"gate":           "you can't yet",
		"":               "not yet",
		"level:x":        "not yet",
	} {
		if got := model.ReasonWords(reason); got != want {
			t.Errorf("ReasonWords(%q) = %q, want %q", reason, got, want)
		}
	}
}

// Only a welcome quest chain is listed; talking again tells why a chain is not
// yet only when none is welcome.
func TestQuestChainsAreListedOnlyWhenWelcome(t *testing.T) {
	m := standingWorld(t)
	listed := func(npc string) (out []string) {
		for _, o := range model.QuestOffers(m.NPC(npc)) {
			if m.QuestListed(npc, o) {
				out = append(out, o.GetId())
			}
		}
		return out
	}
	for npc, want := range map[string][]string{
		"giver-welcome": {"first-steps"},
		"giver-mixed":   {"wolves"},
		"binder":        nil,
	} {
		if got := listed(npc); !same(got, want) {
			t.Errorf("%s lists %v, want %v", npc, got, want)
		}
	}
	if why := m.QuestNotYetWhy("binder"); why != "Isolde Fenn won't give you Grave Goods yet: you need level 6." {
		t.Errorf("binder: %q", why)
	}
	for _, npc := range []string{"giver-welcome", "giver-mixed", "trainer-notyet"} {
		if why := m.QuestNotYetWhy(npc); why != "" {
			t.Errorf("%s: %q", npc, why)
		}
	}
}

// The standing a talk came with speaks for an NPC the snapshot has not described.
func TestTheDialogueStandingStandsInForTheNPC(t *testing.T) {
	m := model.New()
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "me", Name: "Me", Pos: &pb.Pos{}}}}}})
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 2, Body: &pb.Event_Dialogue{Dialogue: &pb.Dialogue{
		Actor: "me", Npc: "gorran", Options: []*pb.DialogueOption{{Action: "train", Label: "Train"}},
		Standing: []*pb.OfferStanding{{Kind: "train", Id: "warrior", Standing: "not_yet", Reason: "level:4", Main: true}}}}}}})
	if got := m.TalkOptions("gorran"); len(got) != 0 {
		t.Errorf("lists %v", got)
	}
	if why := m.NotYetWhy("gorran", model.OfferTrain, ""); why == "" {
		t.Errorf("no reason from the dialogue's standing")
	}
}
