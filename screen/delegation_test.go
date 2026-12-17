package screen_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Delegation (D245; seq-design doc 39): who drives a character is shown in the
// server's words wherever the terminal names one, an automatic reply is set
// apart, and the turn-based handoff ends in a return summary.

var controlWords = []*pb.ControlWords{
	{Control: pb.Control_CONTROL_ON_ITS_OWN, Tag: "[Agent]", Whois: "Played by an agent. Nobody is at the keyboard."},
	{Control: pb.Control_CONTROL_ASSIGNMENT, Tag: "[Away]", Whois: "Away on an assignment. Nobody is at the keyboard."},
}

func delegationWorld() *model.Model {
	m := model.New() // hale is you; bram is in view, driven by an agent
	char := func(id, name string, x int64, c pb.Control) *pb.EntityState {
		return &pb.EntityState{Id: id, Name: name, Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Pos: &pb.Pos{X: x, Y: 10000}, Hp: 100, MaxHp: 100, Control: c}
	}
	apply(m,
		&pb.ServerMessage{Body: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{ControlWords: controlWords}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_ZoneMap{ZoneMap: &pb.ZoneMap{Space: "z", Name: "Dale", ViewRadiusMm: 20000, Bounds: &pb.Rect{MaxX: 40000, MaxY: 40000}}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1, GameTimeMs: 1000,
			Self:     &pb.SelfState{Entity: char("hale", "Hale", 10000, pb.Control_CONTROL_PERSON)},
			Entities: []*pb.EntityState{char("bram", "Bram", 11000, pb.Control_CONTROL_ON_ITS_OWN), char("cora", "Cora", 12000, pb.Control_CONTROL_PERSON)}}}})
	return m
}

func TestControlTagsWhereNamesAreShown(t *testing.T) {
	m := delegationWorld()
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_Party{Party: &pb.PartyState{Id: "p", Leader: "Hale", Members: []*pb.PartyMemberInfo{
		{Name: "Hale", Online: true, Leader: true}, {Name: "Dora", Online: true, Zone: "Fen", Level: 4, Hp: 10, MaxHp: 10, Control: pb.Control_CONTROL_ON_ITS_OWN}}}}})
	out := screen.Render(m, screen.View{Conn: screen.ConnOnline}, 140, 45, screen.Plain())
	if strings.Count(out, "[Agent]") != 2 { // bram in Nearby, dora in the Party panel; cora and you are people
		t.Errorf("nearby and party should tag bram and dora alone:\n%s", out)
	}
	if l := screen.LookLines(m, "bram", 60)[0]; !strings.Contains(l, "Bram") || !strings.Contains(l, "[Agent]") {
		t.Errorf("look: %q", l)
	}
	if l := screen.LookLines(m, "cora", 60)[0]; strings.Contains(l, "[") {
		t.Errorf("a person is not labelled: %q", l)
	}
	ui := &screen.SocialUI{Tab: screen.TabWho, Who: []*pb.WhoEntry{{Name: "Brannoc", ClassId: "warrior", Level: 9, Zone: "Downs", Control: pb.Control_CONTROL_ASSIGNMENT}}}
	if out := screen.Render(m, screen.View{Conn: screen.ConnOnline, Social: ui}, 140, 45, screen.Plain()); !strings.Contains(out, "Downs [Away]") {
		t.Errorf("who should tag an assignment [Away]:\n%s", out)
	}
	card := &screen.CharCard{Name: "Bram", State: screen.CardFound, Online: true, Zone: "Dale", Level: 5, Tag: m.ControlTag(pb.Control_CONTROL_ON_ITS_OWN), Control: "Played by an agent. Nobody is at the keyboard."}
	if info := strings.Join(card.Info(), "\n"); !strings.Contains(info, "Bram [Agent]") || !strings.Contains(info, "Nobody is at the keyboard.") {
		t.Errorf("whois card:\n%s", info)
	}
	// A person takes bram over: the tag goes at once.
	apply(m, event(2, func(e *pb.Event) {
		e.Body = &pb.Event_ControlChanged{ControlChanged: &pb.ControlChanged{Actor: "bram", Control: pb.Control_CONTROL_PERSON}}
	}))
	if l := screen.LookLines(m, "bram", 60)[0]; strings.Contains(l, "[Agent]") {
		t.Errorf("taken over, still tagged: %q", l)
	}
}

func TestAutomaticReplyIsSetApart(t *testing.T) {
	m := delegationWorld()
	apply(m, &pb.ServerMessage{Body: &pb.ServerMessage_Chat{Chat: &pb.ChatMessage{Channel: "tell", From: "Bram", To: "Hale", Auto: true,
		Text: "Automatic reply: Bram is being played by an agent. No one is at the keyboard right now."}}})
	l := m.Social.Chat[len(m.Social.Chat)-1]
	if !l.Auto || screen.IsMail(l) || m.Social.LastTell == "Bram" {
		t.Errorf("an automatic reply is no tell to answer: auto %v, mail %v, last tell %q", l.Auto, screen.IsMail(l), m.Social.LastTell)
	}
	out := screen.Render(m, screen.View{Conn: screen.ConnOnline, Panel: screen.PanelChat}, 140, 45, screen.Plain())
	if !strings.Contains(out, "[tell] [auto] Bram:") {
		t.Errorf("the line should be tagged automatic:\n%s", out)
	}
}

func TestHandoffShowsAndEndsInAReturnSummary(t *testing.T) {
	m := delegationWorld()
	handoff := func(seq uint64, state string, round uint64) *pb.ServerMessage {
		return event(seq, func(e *pb.Event) {
			e.Body = &pb.Event_HandoffChanged{HandoffChanged: &pb.HandoffChanged{Actor: "hale", State: state, Round: round, AtMs: int64(seq) * 1000}}
		})
	}
	apply(m, handoff(2, "on", 3),
		event(3, func(e *pb.Event) {
			e.Body = &pb.Event_ControlChanged{ControlChanged: &pb.ControlChanged{Actor: "hale", Control: pb.Control_CONTROL_STAND_IN}}
		}),
		event(4, func(e *pb.Event) {
			e.Body = &pb.Event_RoundResolved{RoundResolved: &pb.RoundResolved{Round: 3, Plays: []*pb.RoundPlay{{Character: "hale", Source: "stand_in"}}}}
		}),
		event(5, func(e *pb.Event) {
			e.Body = &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_DEATH, Attacker: "hale", Target: "rat"}}
		}),
		event(6, func(e *pb.Event) {
			e.Body = &pb.Event_Reward{Reward: &pb.Reward{Recipient: "hale", Kind: "xp", Amount: 40}}
		}),
		&pb.ServerMessage{Body: &pb.ServerMessage_Chat{Chat: &pb.ChatMessage{Channel: "party", From: "Dora", Text: "nice", AtMs: 5500}}})
	out := screen.Render(m, screen.View{Conn: screen.ConnOnline}, 140, 45, screen.Plain())
	if !strings.Contains(out, "Your agent plays you (/handoff off)") {
		t.Errorf("the You panel should say the agent has your turns:\n%s", out)
	}
	apply(m, handoff(7, "taken_back", 4))
	var log []string
	for _, e := range m.Log {
		log = append(log, e.Text)
	}
	text := strings.Join(log, "\n")
	for _, want := range []string{"Return summary: your agent took your turns from round 3", "Rounds it played: 1. Kills 1, deaths 0", "Earned: 40 experience", "Dora: nice"} {
		if !strings.Contains(text, want) {
			t.Errorf("the log lacks %q:\n%s", want, text)
		}
	}
	if out := screen.Render(m, screen.View{Conn: screen.ConnOnline}, 140, 45, screen.Plain()); strings.Contains(out, "Your agent plays") {
		t.Errorf("taken back, the You panel still says the agent has your turns")
	}
}
