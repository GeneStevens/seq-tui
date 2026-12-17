package app

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/proto"
)

func TestParseAssign(t *testing.T) {
	for _, c := range []struct {
		in   string
		want *pb.SetAssignment
		bad  bool
	}{
		{in: "hunt downs 6", want: &pb.SetAssignment{Kind: "hunt", Area: "downs", Hours: 6, Danger: "steady"}},
		{in: "Gather fen 3 bold for hides-1 bags level 9 budget", want: &pb.SetAssignment{Kind: "gather", Area: "fen", Hours: 3, Danger: "bold", Target: "hides-1", StopBagsFull: true, StopLevel: 9, StopBudget: true}},
		{in: "hunt downs", bad: true},
		{in: "hunt downs six", bad: true},
		{in: "hunt downs 6 reckless", bad: true},
		{in: "hunt downs 6 level", bad: true},
	} {
		got, why := parseAssign(c.in)
		if (why != "") != c.bad || (!c.bad && !proto.Equal(got, c.want)) {
			t.Errorf("%q: %v %q", c.in, got, why)
		}
	}
}

// A refused assignment as the server answers it: its reason code and its
// fallback text, "That didn't work". The client's words for the code are shown;
// the server's own words for a refusal stand, as does its fallback for a code
// the client has no words for.
func TestRefusedAssignmentSaysWhy(t *testing.T) {
	for _, c := range []struct{ reason, text, want string }{
		{"offline_no_rate", "That didn't work", "there is nothing in your level band to do there (offline_no_rate)"},
		{"offline_where", "That didn't work.", "an assignment is set in a town or at your bind point (offline_where)"},
		{"offline_where", "Set it in a town.", "Set it in a town."},
		{"some_new_reason", "That didn't work", "That didn't work"},
	} {
		m := model.New()
		m.IntentSent("i-1", 1, model.IntentSetAssignment)
		m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_IntentResult{IntentResult: &pb.IntentResult{IntentId: "i-1", Reason: c.reason, Text: c.text}}})
		st, _ := m.Intent("i-1")
		if got := deniedWords(st); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.reason, c.text, got, c.want)
		}
	}
}
