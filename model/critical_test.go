package model_test

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

func critical(v bool) *bool { return &v }

// A hit that rolled a critical (SEQ-439) says so at the end of its one line, with
// or without an ability, as the server's own text does; a hit that did not, and
// a flag left out by an older server, read as before. The kind stays combat_hit,
// so the screen colours it as any hit.
func TestCriticalHitLineWhenTheEventHasNoText(t *testing.T) {
	for _, c := range []struct {
		name string
		hit  *pb.Combat
		want string
	}{
		{"auto-attack", &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "a", Target: "b", Amount: 12, Critical: critical(true)}, "a hit b for 12 (critical)"},
		{"ability", &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "a", Target: "b", Amount: 12, Ability: "cleave", Critical: critical(true)}, "a's cleave hit b for 12 (critical)"},
		{"not critical", &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "a", Target: "b", Amount: 6, Critical: critical(false)}, "a hit b for 6"},
		{"flag absent", &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "a", Target: "b", Amount: 6}, "a hit b for 6"},
		{"a heal never says it", &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HEAL, Attacker: "a", Target: "b", Amount: 6, Critical: critical(true)}, "b healed 6"},
	} {
		m := model.New()
		m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 1, Body: &pb.Event_Combat{Combat: c.hit}}}})
		if len(m.Log) != 1 || m.Log[0].Text != c.want {
			t.Errorf("%s: log %+v, want %q", c.name, m.Log, c.want)
		}
	}
}
