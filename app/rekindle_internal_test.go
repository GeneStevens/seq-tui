package app

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

func TestRekindleIsACommand(t *testing.T) {
	if got := lineVerb("rekindle"); got != "rekindle" {
		t.Errorf("/rekindle: %q", got)
	}
}

// A preview is asked of the nearest binder; a confirm goes to the NPC the preview
// came from; with no binder the nearest NPC is asked and the server says in its
// words that it cannot help.
func TestRekindleNPC(t *testing.T) {
	m := model.New()
	at := func(x int64) *pb.Pos { return &pb.Pos{X: x} }
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Pos: at(0)}},
		Npcs: []*pb.NpcInfo{
			{Id: "guard", Role: "guard", Pos: at(100)},
			{Id: "far-binder", Role: "binder", Pos: at(9000)},
			{Id: "binder", Role: "binder", Pos: at(3000)},
		}}}})
	if got := rekindleNPC(m, false); got != "binder" {
		t.Errorf("preview asked of %q, want the nearest binder", got)
	}
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 2, Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{
		Kind: "preview", Npc: "far-binder", Preview: &pb.RekindlePreviewInfo{Token: "t"}}}}}})
	if got := rekindleNPC(m, true); got != "far-binder" {
		t.Errorf("confirm sent to %q, want the previewer", got)
	}
	if got := rekindleNPC(m, false); got != "binder" {
		t.Errorf("a new preview is asked of %q", got)
	}
	m2 := model.New()
	m2.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Pos: at(0)}},
		Npcs: []*pb.NpcInfo{{Id: "guard", Role: "guard", Pos: at(100)}}}}})
	if got := rekindleNPC(m2, false); got != "guard" {
		t.Errorf("no binder: %q", got)
	}
	if got := rekindleNPC(model.New(), false); got != "" {
		t.Errorf("nobody: %q", got)
	}
}
