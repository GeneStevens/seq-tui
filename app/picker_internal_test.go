package app

import (
	"errors"
	"strings"
	"testing"

	pb "github.com/GeneStevens/seq/protocol/seqv1"

	"github.com/GeneStevens/seq-tui/client"
	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
)

// A refusal for being in use asks for a fresh list at once; any other answer
// does not.
func TestPickedMsgRefreshesTheListOnlyAfterCharacterInUse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		refresh bool
	}{
		{"in use", errors.New(`select refused: code:ERROR_CODE_SELECT_REFUSED message:"character_in_use"`), true},
		{"other refusal", errors.New(`select refused: message:"not_permitted"`), false},
	} {
		a := &App{picker: &screen.Picker{Rows: []screen.PickerRow{{ID: "hale", Online: true}}, Busy: true}, inflight: 1}
		cmd := a.pickedMsg(picked{"hale", tc.err})
		if (cmd != nil) != tc.refresh || a.refreshing != tc.refresh {
			t.Errorf("%s: refresh cmd %v, refreshing %v, want %v", tc.name, cmd != nil, a.refreshing, tc.refresh)
		}
	}
}

// A fresh list replaces the rows, keeps the chosen character chosen, and a
// failed or empty answer changes nothing.
func TestListedMsgReplacesRowsAndKeepsTheChoice(t *testing.T) {
	entry := func(id string, online bool) *pb.CharacterEntry {
		return &pb.CharacterEntry{Character: id, Name: id, Online: online}
	}
	a := &App{picker: NewPicker(nil, []*pb.CharacterEntry{entry("hale", true), entry("brin", false)}).picker, refreshing: true, inflight: 1}
	a.picker.Sel = 1
	a.listedMsg(listed{chars: []*pb.CharacterEntry{entry("hale", false), entry("zed", false), entry("brin", false)}})
	if a.picker.Rows[0].Online || a.picker.Chosen().ID != "brin" || a.refreshing || a.inflight != 0 {
		t.Errorf("rows %+v, chosen %v, refreshing %v, inflight %d", a.picker.Rows, a.picker.Chosen(), a.refreshing, a.inflight)
	}
	a.inflight = 1
	a.listedMsg(listed{err: errors.New("down")})
	a.inflight = 1
	a.listedMsg(listed{})
	if len(a.picker.Rows) != 3 {
		t.Errorf("a failed or empty answer changed the rows: %+v", a.picker.Rows)
	}
}

// The in-line view (D256): a character the server holds in the login queue
// shows the server's words and place over the picker, follows the place as it
// changes, keeps Ctrl+C as quit (closing the connection gives the place up), and
// gives way to the world when the snapshot lets it in; a refusal instead leaves
// the picker with the reason.
func TestTheInLineViewFollowsThePlaceAndEnters(t *testing.T) {
	queue := func(text string) *pb.ServerMessage {
		return &pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Kind: "queue", Text: text}}}
	}
	words := func(n string) string {
		return "The world is full. You are " + n + " in line; you will enter as soon as a place is free."
	}
	chars := []*pb.CharacterEntry{{Character: "brann", Name: "Brann"}, {Character: "hale", Name: "Hale"}}
	sess := client.NewSession(client.Config{})
	a := NewInLine(sess, chars, "hale")
	if a.inLine != "hale" || !a.picker.Busy || a.picker.Chosen().ID != "hale" {
		t.Fatalf("not waiting on hale: %q %+v", a.inLine, a.picker)
	}
	for _, place := range []struct{ n, title string }{{"12th", "In line: 12"}, {"3rd", "In line: 3"}} {
		sess.Hear(queue(words(place.n)))
		s := screenNow(a)
		if !strings.Contains(s, words(place.n)) || !strings.Contains(s, place.title) || strings.Contains(s, "Who will you play?") {
			t.Fatalf("%s in line:\n%s", place.n, s)
		}
	}
	if act := func() (act Action) { sess.View(func(m *model.Model) { act = a.pickerKey("ctrl+c", m) }); return }(); act.Kind != Quit {
		t.Fatalf("Ctrl+C in line is %+v, not quit", act)
	}

	// Let in: the snapshot, then the select's answer.
	sess.Hear(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "Z", Seq: 1,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Hp: 5, MaxHp: 5}}}}})
	a.pickedMsg(picked{"hale", nil})
	if s := screenNow(a); a.picker != nil || strings.Contains(s, "In line") || strings.Contains(s, "in line;") {
		t.Fatalf("let in, still in line:\n%s", s)
	}

	// Refused after waiting: the picker is back with the reason.
	b := NewInLine(client.NewSession(client.Config{}), chars, "hale")
	b.sess.Hear(queue(words("1st")))
	b.pickedMsg(picked{"hale", errors.New(`select refused: message:"not_permitted"`)})
	if s := screenNow(b); b.picker == nil || b.picker.Busy || strings.Contains(s, "In line") || !strings.Contains(s, "Who will you play?") {
		t.Fatalf("refused after waiting:\n%s", s)
	}
}
