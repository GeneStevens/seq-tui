package model_test

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

var hgSeq uint64 = 1

func headgearEvent(m *model.Model, actor string, on bool) {
	hgSeq++
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: hgSeq, Body: &pb.Event_ShowHeadgearChanged{
		ShowHeadgearChanged: &pb.ShowHeadgearChanged{Actor: actor, On: on}}}}})
}

func TestHeadgearSetting(t *testing.T) {
	m := rekindleWorld(nil)
	if m.Self.HideHeadgear || m.Self.HeadgearKnown {
		t.Fatalf("a server that sends nothing: hide %v known %v", m.Self.HideHeadgear, m.Self.HeadgearKnown)
	}
	headgearEvent(m, "other", false)
	if m.Self.HeadgearKnown {
		t.Fatal("another character's change touched this one")
	}
	headgearEvent(m, "hale", false)
	if !m.Self.HideHeadgear || !m.Self.HeadgearKnown {
		t.Fatalf("off: hide %v known %v", m.Self.HideHeadgear, m.Self.HeadgearKnown)
	}
	headgearEvent(m, "hale", true)
	if m.Self.HideHeadgear || !m.Self.HeadgearKnown {
		t.Fatalf("on again: hide %v known %v", m.Self.HideHeadgear, m.Self.HeadgearKnown)
	}
}
