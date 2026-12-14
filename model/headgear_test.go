package model_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protojson"
)

var headgearSeq uint64 = 3000

// headgearMsg loads a message of testdata/headgear, as the server's own fixtures
// record it; an event takes the next sequence number (the model takes one once).
func headgearMsg(t *testing.T, name string) *pb.ServerMessage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "headgear", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	msg := &pb.ServerMessage{}
	if err := protojson.Unmarshal(data, msg); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if e := msg.GetEvent(); e != nil {
		headgearSeq++
		e.Seq = headgearSeq
	}
	return msg
}

// The setting is the snapshot's hide_headgear; show_headgear_changed keeps it
// current, and says so in the log (SEQ-430).
func TestHeadgearSettingFollowsTheSnapshotAndTheEvent(t *testing.T) {
	m := model.New()
	m.Apply(headgearMsg(t, "snapshot_headgear_hidden"))
	if !m.Self.HideHeadgear {
		t.Fatal("a snapshot with hide_headgear did not hide it")
	}
	m.Apply(headgearMsg(t, "event_show_headgear_changed_on"))
	if m.Self.HideHeadgear {
		t.Error("show_headgear_changed on left it hidden")
	}
	m.Apply(headgearMsg(t, "event_show_headgear_changed_off"))
	if !m.Self.HideHeadgear {
		t.Error("show_headgear_changed with no on (off) left it shown")
	}
	var kinds int
	for _, l := range m.Log {
		if l.Kind == "show_headgear_changed" {
			kinds++
		}
	}
	if kinds != 2 {
		t.Errorf("log lines of kind show_headgear_changed = %d, want 2", kinds)
	}
}

// Another character's change is not the player's setting; an older server's
// snapshot, with no field, is shown (the default).
func TestHeadgearSettingIsOnlyTheCharacters(t *testing.T) {
	m := model.New()
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Self: &pb.SelfState{Entity: &pb.EntityState{Id: "char-aria"}}}}})
	if m.Self.HideHeadgear {
		t.Fatal("a snapshot with no hide_headgear hid it")
	}
	e := headgearMsg(t, "event_show_headgear_changed_off")
	e.GetEvent().GetShowHeadgearChanged().Actor = "char-other"
	m.Apply(e)
	if m.Self.HideHeadgear {
		t.Error("another character's change hid the player's headgear")
	}
}
