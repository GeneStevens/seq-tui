package screen_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// What the server tells and the terminal now shows, in Gene's signed words
// (2026-12-23): each from a server that says it, and nothing from one that
// does not.

func told(self *pb.SelfState, npcs ...*pb.NpcInfo) *model.Model {
	m := model.New()
	if self.Entity == nil {
		self.Entity = &pb.EntityState{Id: "hale", Name: "Hale", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Pos: &pb.Pos{X: 10000, Y: 10000}, Hp: 50, MaxHp: 50}
	}
	apply(m,
		&pb.ServerMessage{Body: &pb.ServerMessage_ZoneMap{ZoneMap: &pb.ZoneMap{Space: "town", Name: "Thornwick", ViewRadiusMm: 20000, Bounds: &pb.Rect{MaxX: 40000, MaxY: 40000}}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "town", Seq: 1, GameTimeMs: 1000, Self: self, Npcs: npcs}}})
	return m
}

func TestTheClassMenuSaysWhatAClassStartsWith(t *testing.T) {
	m := model.New()
	m.Welcome = &pb.Welcome{Classes: []*pb.ClassInfo{
		{Id: "warrior", Name: "Warrior", StartItems: []*pb.StartItemInfo{{Slot: "main_hand", Name: "Rusty Sword"}, {Slot: "chest", Name: "Padded Vest"}}},
		{Id: "wizard", Name: "Wizard"}, // none, or a server that predates them
	}}
	for _, c := range []struct {
		class int
		want  string
	}{{0, "Starts with: Rusty Sword, Padded Vest"}, {1, ""}} {
		for _, sz := range [][2]int{{80, 24}, {140, 45}} {
			out := screen.Render(m, screen.View{Create: &screen.Create{Class: c.class}}, sz[0], sz[1], screen.Plain())
			if got := strings.Contains(out, "Starts with: "); got != (c.want != "") || (c.want != "" && !strings.Contains(out, c.want)) {
				t.Errorf("class %d at %dx%d: want %q:\n%s", c.class, sz[0], sz[1], c.want, out)
			}
		}
	}
}

func TestTheSlotScreenSaysWhatAnAbilityDoesInNumbers(t *testing.T) {
	for _, c := range []struct {
		effects []*pb.AbilityEffect
		want    string // after the ability's own numbers; "" for nothing more
	}{
		{[]*pb.AbilityEffect{{Kind: "damage", Min: 12, Max: 18, ForYou: true}, {Kind: "stun", DurationMs: 2000}}, "; Hits for 12-18, stuns 2 s"},
		{[]*pb.AbilityEffect{{Kind: "stun", DurationMs: 1500}}, "; Stuns 1.5 s"},
		{[]*pb.AbilityEffect{{Kind: "heal", Min: 10, Max: 14}, {Kind: "root", DurationMs: 4000}}, ""}, // no signed word: left out
		{nil, ""}, // a server that predates them
	} {
		m := told(&pb.SelfState{Abilities: []*pb.AbilityInfo{{Id: "bash", Name: "Bash", CooldownMs: 6000, Target: "enemy", Effects: c.effects}},
			Slots: []*pb.AbilitySlot{{Slot: 1, Ability: "bash"}}})
		out := screen.Render(m, screen.View{Slots: &screen.Slots{}}, 140, 45, screen.Plain())
		line := "Bash             instant, cd 6s, enemy" + c.want
		if !strings.Contains(out, line+" ") || strings.Count(out, "instant, cd 6s, enemy"+c.want) != 2 {
			t.Errorf("effects %v: want %q on the slot's line and the known ability's:\n%s", c.effects, line, out)
		}
		if c.want == "" && strings.Contains(out, "enemy;") {
			t.Errorf("effects %v: words where the form has none:\n%s", c.effects, out)
		}
	}
}

func TestTheBindPointIsAnHThatIsNotTheBindersOwn(t *testing.T) {
	binders := []*pb.NpcInfo{
		{Id: "b1", Name: "Hearthkeeper", Role: "binder", Pos: &pb.Pos{X: 14000, Y: 10000}}, // where Hale bound
		{Id: "b2", Name: "Innkeep", Role: "binder", Pos: &pb.Pos{X: 6000, Y: 10000}},
	}
	bound := told(&pb.SelfState{BindZone: "Thornwick", BindPos: &pb.Pos{X: 14000, Y: 10000}}, binders...)
	older := told(&pb.SelfState{BindZone: "Thornwick"}, binders...) // a server that does not say where
	elsewhere := told(&pb.SelfState{BindZone: "Mossy Downs", BindPos: &pb.Pos{X: 14000, Y: 10000}}, binders...)
	const (
		bindANSI   = "\x1b[34m\x1b[1mH\x1b[0m\x1b[0m" // blue and bold, never gold
		binderANSI = "\x1b[36mH\x1b[0m"
		bindMono   = "\x1b[1mH\x1b[0m" // without colour: bold, the binder's plain
	)
	for _, c := range []struct {
		name  string
		m     *model.Model
		bound bool
	}{{"bound here", bound, true}, {"older server", older, false}, {"bound in another zone", elsewhere, false}} {
		for _, v := range []screen.View{{}, {Overview: true}} {
			v.Conn = screen.ConnOnline
			out := screen.Render(c.m, v, 140, 45, screen.ANSI())
			mono := screen.Render(c.m, v, 140, 45, screen.Mono())
			if strings.Contains(out, bindANSI) != c.bound || !strings.Contains(out, binderANSI) || strings.Contains(mono, bindMono) != c.bound {
				t.Errorf("%s (overview %v): bind point drawn %v, want %v; the other binder drawn %v",
					c.name, v.Overview, strings.Contains(out, bindANSI), c.bound, strings.Contains(out, binderANSI))
			}
			if v.Overview && strings.Contains(out, "where you are bound") != c.bound {
				t.Errorf("%s: the legend lists the bind point %v, want %v", c.name, !c.bound, c.bound)
			}
		}
	}
	help := screen.HelpText(bound, screen.View{}, 120)
	for _, want := range []string{"H where you are bound", "A sneaking figure is drawn dim.", "Shift+M", "the whole dale, every zone and the way to it"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help does not say %q", want)
		}
	}
}

func TestTheWholeDaleNamesEveryZoneItsZoneLinesAndTheWayToIt(t *testing.T) {
	zone := func(id, name string, lo, hi int64) *pb.RegionZone {
		return &pb.RegionZone{Id: id, Map: &pb.ZoneMap{Space: id, Name: name}, LevelMin: lo, LevelMax: hi}
	}
	end := func(zone, name string) *pb.ZoneLineEnd {
		return &pb.ZoneLineEnd{Zone: zone, Door: zone + "-door", Name: name}
	}
	m := told(&pb.SelfState{})
	v := screen.View{Overview: true, Dale: true, Conn: screen.ConnOnline}
	if out := screen.Render(m, v, 80, 24, screen.Plain()); !strings.Contains(out, screen.DaleTitle) || !strings.Contains(out, "asking the server…") {
		t.Fatalf("before the answer:\n%s", out)
	}
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_RegionMap{RegionMap: &pb.RegionMap{RequestId: "dale",
		Zones: []*pb.RegionZone{zone("downs", "Mossy Downs", 1, 4), zone("town", "Thornwick", 0, 0), zone("warren", "The Warren", 3, 6)},
		Links: []*pb.ZoneLinePair{{A: end("downs", "West Gate"), B: end("town", "East Gate")}, {A: end("downs", "Warren Mouth"), B: end("warren", "Way Up")}}}}})
	for _, sz := range [][2]int{{80, 24}, {140, 45}} {
		out := screen.Render(m, v, sz[0], sz[1], screen.Plain())
		for _, want := range []string{
			" @ Thornwick ", "Mossy Downs  Lv 1-4", "The Warren  Lv 3-6", // every zone, you in yours
			"D East Gate → Mossy Downs", "D West Gate → Thornwick", "D Warren Mouth → The Warren", "D Way Up → Mossy Downs", // the zone lines
			"@ → D East Gate ", "@ → D East Gate → D Warren Mouth", // the way to each
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%dx%d: no %q:\n%s", sz[0], sz[1], want, out)
			}
		}
	}
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_RegionMap{RegionMap: &pb.RegionMap{Refused: "unavailable"}}})
	if out := screen.Render(m, v, 80, 24, screen.Plain()); !strings.Contains(out, "unavailable") {
		t.Errorf("the refusal is not shown:\n%s", out)
	}
}
