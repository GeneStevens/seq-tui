package screen_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// questTown is hale beside Barnaby Tuck, a giver, on the chain "The Errand"
// (step 1 of 2); the NPC carries the server's quest marker mark, and the
// objective hints mark him hint ("" for none).
func questTown(mark, hint string) *model.Model {
	m := model.New()
	var hints []*pb.Hint
	if hint != "" {
		hints = []*pb.Hint{{Kind: hint, Id: "barnaby"}}
	}
	apply(m,
		&pb.ServerMessage{Body: &pb.ServerMessage_ZoneMap{ZoneMap: &pb.ZoneMap{Space: "z", Name: "Dale", ViewRadiusMm: 20000, Bounds: &pb.Rect{MaxX: 40000, MaxY: 40000}}}},
		&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1, GameTimeMs: 100,
			Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Level: 1, Hp: 10, MaxHp: 10, Pos: &pb.Pos{X: 10000, Y: 10000}},
				Quest: &pb.QuestInfo{Id: "errand", Name: "The Errand", Step: 1, Steps: 2, Text: "Tell the Binder the road is clear."},
				Hints: hints},
			Npcs: []*pb.NpcInfo{{Id: "barnaby", Name: "Barnaby Tuck", Title: "Baker", Role: "quest_giver", Pos: &pb.Pos{X: 14000, Y: 10000}, Mark: mark}}}}})
	m.Self.Sheet = &pb.CharacterSheet{MaxHp: 10}
	return m
}

// The label by the pointer and the card of a clicked NPC say the server's quest
// marker in words; with no marker they fall back to the hints' mark.
func TestHoverReadsTheServersQuestMarker(t *testing.T) {
	for _, c := range []struct{ mark, hint, label, card string }{
		{"turn_in", "", "Barnaby Tuck <Baker>: ready to hand in", "Ready for you to hand in"},
		{"offer", "", "Barnaby Tuck <Baker>: has a task", "Has a task for you"},
		{"later", "", "Barnaby Tuck <Baker>: not yet", "Has a task for you later (not yet)"},
		{"talk", "", "Barnaby Tuck <Baker>: has something to say", "Has something to say to you"},
		{"offer", model.MarkReady, "Barnaby Tuck <Baker>: has a task", "Has a task for you"}, // the server's marker wins
		{"", model.MarkOffer, "Barnaby Tuck <Baker>: has something new", "Has something new for you"},
		{"none", "", "Barnaby Tuck <Baker> ", ""},
	} {
		m := questTown(c.mark, c.hint)
		h := &screen.Hits{}
		v := screen.View{Conn: screen.ConnOnline, Hits: h}
		screen.Render(m, v, 100, 40, screen.Plain())
		at, ok := h.CellOf(&pb.Pos{X: 14000, Y: 10000})
		if !ok {
			t.Fatalf("%s: Barnaby is not on the map", c.mark)
		}
		v.Hover = &at
		out := screen.Render(m, v, 100, 40, screen.Plain())
		if !strings.Contains(out, " "+c.label) {
			t.Errorf("%s/%s: the hover lacks %q:\n%s", c.mark, c.hint, c.label, out)
		}
		card := strings.Join(screen.CardLines(m, "barnaby"), "\n")
		if c.card == "" && (strings.Contains(card, "for you") || strings.Contains(card, "Has ")) || !strings.Contains(card, c.card) {
			t.Errorf("%s/%s: the card lacks %q:\n%s", c.mark, c.hint, c.card, card)
		}
	}
}

// brokenWatch is the server's notice of a watch a fight paused (D251, seq SEQ-579).
const brokenWatch = "Your watch is paused at 12 of 180 seconds. It will continue when you're out of combat and back at the mill pond."

// "Quest complete", with the level the server says was reached, the two losses
// the server now speaks and its notices (a broken watch, a contract taken
// early) show in the log and stay in the sidebar until the quest moves on.
func TestQuestNewsInTheLogAndSidebar(t *testing.T) {
	quest := func(reason, text string) *pb.ServerMessage {
		seq := uint64(5)
		if reason == "step" {
			seq = 6
		}
		return event(seq, func(e *pb.Event) {
			e.Text = text
			e.Body = &pb.Event_Quest{Quest: &pb.QuestEvent{Quest: "errand", Name: "The Errand", Reason: reason, Step: 1}}
		})
	}
	held := event(5, func(e *pb.Event) {
		e.Body = &pb.Event_Dialogue{Dialogue: &pb.Dialogue{Actor: "hale", Npc: "barnaby", Lines: []string{"Fresh bread today.", "Finish the one you're on first."},
			Standing: []*pb.OfferStanding{{Kind: "quest", Id: "flour", Standing: "not_yet", Reason: "quest:errand"}}}}
	})
	for _, c := range []struct {
		name         string
		msg          *pb.ServerMessage
		log, sidebar string
	}{
		{"complete", quest("done", "Quest complete: The Errand: 40 XP. You reached level 2!"),
			"Quest complete: The Errand: 40 XP. You reached level 2!", "+ Quest complete: The Errand: 40 XP. You reached level 2!"},
		{"complete, older server", quest("done", ""), "Quest complete: The Errand.", "+ Quest complete: The Errand."},
		{"credit away", quest("credit_away", "You were away, so that one didn't count toward your quest."),
			"You were away, so that one didn't count toward your quest.", "! You were away, so that one didn't count toward your quest."},
		{"credit away, no words", quest("credit_away", ""), model.TextCreditAway, "! " + model.TextCreditAway},
		{"watch broken", quest("notice", brokenWatch), brokenWatch, "! " + brokenWatch},
		{"contract taken early", quest("notice", "The Errand still asks this of you first: Tell the Binder the road is clear."),
			"The Errand still asks this of you first: Tell the Binder the road is clear.", "! The Errand still asks this of you first: Tell the Binder the road is clear."},
		{"offer held", held, "Finish the one you're on first.", "! Barnaby Tuck: Finish the one you're on first."},
	} {
		m := questTown("", "")
		apply(m, c.msg)
		logs := screen.Render(m, screen.View{Conn: screen.ConnOnline}, 160, 50, screen.Plain())
		if !strings.Contains(strings.Join(strings.Fields(logs), " "), c.log) {
			t.Errorf("%s: the log lacks %q:\n%s", c.name, c.log, logs)
		}
		side := strings.Join(strings.Fields(screen.Render(m, screen.View{Char: true, Side: &screen.Sidebar{Tab: screen.TabStats}}, 160, 50, screen.Plain())), " ")
		if !strings.Contains(side, c.sidebar) {
			t.Errorf("%s: the sidebar lacks %q:\n%s", c.name, c.sidebar, side)
		}
		apply(m, quest("step", "")) // the quest moves on: the news goes
		if side := screen.Render(m, screen.View{Char: true, Side: &screen.Sidebar{Tab: screen.TabStats}}, 160, 50, screen.Plain()); strings.Contains(side, c.sidebar[2:20]) {
			t.Errorf("%s: the sidebar keeps the news after a step:\n%s", c.name, side)
		}
	}
	// A talk with no held chain keeps nothing.
	m := questTown("", "")
	apply(m, event(5, func(e *pb.Event) {
		e.Body = &pb.Event_Dialogue{Dialogue: &pb.Dialogue{Actor: "hale", Npc: "barnaby", Lines: []string{"Fresh bread today."}}}
	}))
	if m.QuestNote != nil {
		t.Errorf("a plain talk kept %+v", m.QuestNote)
	}
}

// A broken watch stays on the tracker while the objective hints carry the
// server's words, and goes when they change; the log keeps the line.
func TestABrokenWatchStaysOnTheTrackerWhileTheHintsSayIt(t *testing.T) {
	hints := func(seq uint64, label string) *pb.ServerMessage {
		return event(seq, func(e *pb.Event) {
			e.Body = &pb.Event_ObjectiveHints{ObjectiveHints: &pb.ObjectiveHints{Actor: "hale", Hints: []*pb.Hint{{Kind: "objective", Id: "mill-pond", Label: label}}}}
		})
	}
	side := func(m *model.Model) string {
		return strings.Join(strings.Fields(screen.Render(m, screen.View{Char: true, Side: &screen.Sidebar{Tab: screen.TabStats}}, 160, 50, screen.Plain())), " ")
	}
	m := questTown("", "")
	apply(m, event(5, func(e *pb.Event) {
		e.Text = brokenWatch
		e.Body = &pb.Event_Quest{Quest: &pb.QuestEvent{Quest: "errand", Name: "The Errand", Reason: "notice", Step: 1, Text: brokenWatch}}
	}), hints(6, strings.TrimSuffix(brokenWatch, ".")))
	if s := side(m); !strings.Contains(s, "! "+brokenWatch) {
		t.Errorf("the tracker lacks the broken watch:\n%s", s)
	}
	// On a watch step the quest box beside the map and the quest screen say it
	// under the step, in colour, with no styling turned into text ("?[33m"), and
	// not "Watching…": the watch is paused.
	m.Self.Quest = &pb.QuestInfo{Id: "errand", Name: "The Errand", Step: 1, Steps: 2, Kind: "watch", Need: 180, Text: "Watch the Mill Pond for 3 minutes."}
	for _, v := range []screen.View{{Conn: screen.ConnOnline}, {Conn: screen.ConnOnline, Quest: &screen.QuestUI{}}} {
		out := screen.Render(m, v, 160, 50, screen.ANSI())
		if strings.Contains(out, "?[") || !strings.Contains(out, "Your watch is paused at") || strings.Contains(out, "Watching…") {
			t.Errorf("quest screen %v: the broken watch under the step, in colour:\n%s", v.Quest != nil, out)
		}
	}
	apply(m, hints(7, "Take a contract")) // the watch runs again
	if s := side(m); strings.Contains(s, "watch is paused") {
		t.Errorf("the tracker keeps the broken watch after the hints changed:\n%s", s)
	}
	if logs := strings.Join(strings.Fields(screen.Render(m, screen.View{Conn: screen.ConnOnline}, 160, 50, screen.Plain())), " "); !strings.Contains(logs, brokenWatch) {
		t.Errorf("the log lost the line:\n%s", logs)
	}
}
