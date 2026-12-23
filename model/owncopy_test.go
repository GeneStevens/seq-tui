package model_test

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// The crowd count comes with a snapshot, a frame changes it, and a frame that
// does not carry it leaves it as it was (D279.4). Who says the zone's count.
func TestTheCrowdCountAndWhosZoneCount(t *testing.T) {
	m := model.New()
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Self: &pb.SelfState{Entity: &pb.EntityState{Id: "me"}, Crowd: 176}}}})
	if m.Crowd != 176 {
		t.Fatalf("snapshot: crowd %d", m.Crowd)
	}
	zero := uint32(0)
	for _, c := range []struct {
		crowd *uint32
		want  uint32
	}{{nil, 176}, {&zero, 0}} {
		m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_TickFrame{TickFrame: &pb.TickFrame{Crowd: c.crowd}}})
		if m.Crowd != c.want {
			t.Errorf("frame %v: crowd %d, want %d", c.crowd, m.Crowd, c.want)
		}
	}
	// A client without tick frames is told it in a message of its own.
	if m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_CrowdCount{CrowdCount: &pb.CrowdCount{Crowd: 9}}}); m.Crowd != 9 {
		t.Errorf("crowd_count: crowd %d", m.Crowd)
	}
	for _, c := range []struct {
		n     int
		count uint32
		zone  string
		asked bool
		want  string
	}{
		{40, 12, "Thornwick", false, "Who (40) · 12 in Thornwick"},
		{0, 0, "Thornwick", true, "Who (0) · 0 in Thornwick"},
		{3, 0, "Thornwick", false, "Who (3)"}, // an older server sends no count
	} {
		if got := model.WhoTitle(c.n, c.count, c.zone, c.asked); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
