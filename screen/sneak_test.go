package screen_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// A sneaking character is drawn dim on the map for as long as its stealth lasts
// (D287), its own figure and another's; its own player reads the ability's name
// with the rest of its effects. The server says it with the stealth effect: in
// the snapshot, on an arrival in view, and in effect_applied and effect_expired.

const (
	dimP     = "\x1b[2mp\x1b[0m"               // another character, dim
	dimSelf  = "\x1b[7m\x1b[2m@\x1b[0m\x1b[0m" // you, reversed and dim
	boldSelf = "\x1b[7m\x1b[1m@\x1b[0m\x1b[0m" // you, as always
)

func sneaker(id, name string, x int64, sneaking bool) *pb.EntityState {
	e := &pb.EntityState{Id: id, Name: name, Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Pos: &pb.Pos{X: x, Y: 10000}, Hp: 100, MaxHp: 100}
	if sneaking {
		e.Effects = []*pb.EffectState{{Ability: "sneak", Kind: "stealth"}}
	}
	return e
}

func effectEvent(seq uint64, target string, on bool) *pb.ServerMessage {
	return event(seq, func(e *pb.Event) {
		if on {
			e.Body = &pb.Event_EffectApplied{EffectApplied: &pb.EffectApplied{Target: target, Ability: "sneak", Kind: "stealth"}}
			return
		}
		e.Body = &pb.Event_EffectExpired{EffectExpired: &pb.EffectExpired{Target: target, Ability: "sneak", Kind: "stealth"}}
	})
}

func sneakWorld(selfSneaks, rogueSneaks bool) *model.Model {
	m := model.New()
	self := &pb.SelfState{Entity: sneaker("hale", "Hale", 10000, selfSneaks), Abilities: []*pb.AbilityInfo{{Id: "sneak", Name: "Sneak"}}}
	if selfSneaks {
		self.Effects = []*pb.EffectState{{Ability: "sneak", Kind: "stealth"}}
	}
	apply(m,
		&pb.ServerMessage{Body: &pb.ServerMessage_ZoneMap{ZoneMap: &pb.ZoneMap{Space: "z", Name: "Dale", ViewRadiusMm: 20000, Bounds: &pb.Rect{MaxX: 40000, MaxY: 40000}}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1, GameTimeMs: 1000, Self: self,
			Entities: []*pb.EntityState{sneaker("rhys", "Rhys", 16000, rogueSneaks)}}}})
	return m
}

func sneakScreen(m *model.Model) string {
	return screen.Render(m, screen.View{Conn: screen.ConnOnline}, 140, 45, screen.ANSI())
}

func TestASneakingCharacterIsDrawnDim(t *testing.T) {
	// Your own: from the snapshot (a login, a reconnect, a zone change), then ended
	// by a blow, then begun again by the event.
	m := sneakWorld(true, false)
	out := sneakScreen(m)
	if !strings.Contains(out, dimSelf) || strings.Contains(out, boldSelf) || !strings.Contains(out, "You: Sneak") {
		t.Fatalf("your own sneaking: dim %v, own effects line %v", strings.Contains(out, dimSelf), strings.Contains(out, "You: Sneak"))
	}
	if strings.Contains(out, dimP) {
		t.Fatal("Rhys is not sneaking and is drawn dim")
	}
	apply(m, event(2, func(e *pb.Event) {
		e.Body = &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "wolf", Target: "hale", Amount: 5}}
	}), effectEvent(3, "hale", false))
	if out = sneakScreen(m); !strings.Contains(out, boldSelf) || strings.Contains(out, dimSelf) || !strings.Contains(out, "You: none") {
		t.Fatal("the blow ended your stealth and you are still drawn dim")
	}
	apply(m, effectEvent(4, "hale", true))
	if out = sneakScreen(m); !strings.Contains(out, dimSelf) || !strings.Contains(out, "You: Sneak") {
		t.Fatal("Sneak begun again is not shown")
	}

	// Another's: from the snapshot, ended by a blow, begun again by the event.
	m = sneakWorld(false, true)
	if out = sneakScreen(m); !strings.Contains(out, dimP) || !strings.Contains(out, boldSelf) {
		t.Fatal("Rhys sneaking in the snapshot is not drawn dim")
	}
	apply(m, event(2, func(e *pb.Event) {
		e.Body = &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "wolf", Target: "rhys", Amount: 5}}
	}), effectEvent(3, "rhys", false))
	if strings.Contains(sneakScreen(m), dimP) {
		t.Fatal("the blow ended Rhys's stealth and he is still drawn dim")
	}
	apply(m, effectEvent(4, "rhys", true))
	if !strings.Contains(sneakScreen(m), dimP) {
		t.Fatal("Rhys sneaking again is not drawn dim")
	}

	// On arrival: a sneaker who comes into view is sneaking; one who leaves and
	// comes back plain is not.
	m = sneakWorld(false, false)
	apply(m, event(2, func(e *pb.Event) { e.Body = &pb.Event_EntityLeft{EntityLeft: &pb.EntityLeft{Id: "rhys"}} }),
		event(3, func(e *pb.Event) {
			e.Body = &pb.Event_EntityAppeared{EntityAppeared: &pb.EntityAppeared{Entity: sneaker("rhys", "Rhys", 16000, true)}}
		}))
	if !strings.Contains(sneakScreen(m), dimP) {
		t.Fatal("Rhys came into view sneaking and is not drawn dim")
	}
	apply(m, event(4, func(e *pb.Event) { e.Body = &pb.Event_EntityLeft{EntityLeft: &pb.EntityLeft{Id: "rhys"}} }),
		event(5, func(e *pb.Event) {
			e.Body = &pb.Event_EntityAppeared{EntityAppeared: &pb.EntityAppeared{Entity: sneaker("rhys", "Rhys", 16000, false)}}
		}))
	if strings.Contains(sneakScreen(m), dimP) {
		t.Fatal("Rhys came back into view plain and is still drawn dim")
	}
}
