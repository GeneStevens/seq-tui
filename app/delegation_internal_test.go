package app

import (
	"testing"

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
