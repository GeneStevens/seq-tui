package screen

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// The character sheet has the Rekindling count and the title it reaches; neither
// at count 0.
func TestSheetShowsTheRekindlingCount(t *testing.T) {
	for _, c := range []struct {
		rec  *pb.RekindleInfo
		want string
	}{
		{&pb.RekindleInfo{Count: 3, Title: "the Thrice-Kindled"}, "Rekindled 3 times: the Thrice-Kindled"},
		{&pb.RekindleInfo{Count: 1}, "Rekindled once"},
		{nil, ""},
		{&pb.RekindleInfo{Eligible: true}, ""},
	} {
		m := model.New()
		m.Self.Rekindle, m.Self.Sheet = c.rec, &pb.CharacterSheet{MaxHp: 100}
		out := strings.Join(statLines(m, 60, Plain()), "\n")
		if c.want == "" && strings.Contains(out, "Rekindled") {
			t.Errorf("%+v: a count at 0:\n%s", c.rec, out)
		}
		if c.want != "" && !strings.Contains(out, c.want) {
			t.Errorf("%+v: lacks %q:\n%s", c.rec, c.want, out)
		}
	}
}
