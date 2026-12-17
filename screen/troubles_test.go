package screen_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// A trouble's moments as the server tells them (seq D246.3): posted, started
// and ended to the zone as world events, the news line to the world as an
// announcement. The log says each, the banner the last, and the You panel keeps
// what is on, where and since when, until the server says it is over. A late
// joiner is told no start, so it is shown none.
func TestTroublesInTheLogBannerAndYouPanel(t *testing.T) {
	moment := func(seq uint64, kind, text string) *pb.ServerMessage {
		return event(seq, func(e *pb.Event) {
			e.Body = &pb.Event_WorldEvent{WorldEvent: &pb.WorldEvent{Event: "outskirts-raided", Name: "Outskirts Raided", Kind: kind, Text: text}}
		})
	}
	posted := moment(3, "trouble_posted", "The reeve posts a warning: raiders by the hour.")
	started := moment(4, "trouble_started", "Raiders are at the farms. See the reeve.")
	news := &pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Kind: "news", Text: "Raiders harry the Outskirts again."}}}
	ended := moment(6, "trouble_ended", "The raiders are gone for now.")
	travel := event(5, func(e *pb.Event) { e.Body = &pb.Event_SpaceChanged{SpaceChanged: &pb.SpaceChanged{Space: "elsewhere"}} })

	for _, c := range []struct {
		name   string
		msgs   []*pb.ServerMessage
		has    []string // in the log, the banner or the You panel
		hasNot []string
	}{
		{"posted", []*pb.ServerMessage{posted},
			[]string{"Trouble coming, Outskirts Raided: The reeve posts", "TROUBLE SOON Outskirts Raided", "Soon: Outskirts Raided, Dale, posted", "16:04"}, []string{"Now:"}},
		{"started, with the news line", []*pb.ServerMessage{posted, started, news},
			[]string{"Trouble, Outskirts Raided, has begun: Raiders are at the farms.", "News: Raiders harry the Outskirts again.",
				"TROUBLE Outskirts Raided: Raiders", "Now: Outskirts Raided, Dale, since 16:04,", "until it is called over"}, []string{"Soon:", "EVENT OVER"}},
		{"ended", []*pb.ServerMessage{posted, started, news, ended},
			[]string{"Trouble over, Outskirts Raided: The raiders are gone for now.", "TROUBLE OVER Outskirts Raided"}, []string{"Now:", "Soon:"}},
		{"a late joiner, told the end only", []*pb.ServerMessage{ended},
			[]string{"Trouble over, Outskirts Raided: The raiders are gone"}, []string{"Now:", "Soon:"}},
		{"leaving the zone", []*pb.ServerMessage{started, travel},
			nil, []string{"Now:"}},
		{"a new connection", []*pb.ServerMessage{started, {Body: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{}}}},
			nil, []string{"Now:"}},
	} {
		m := questTown("", "")
		apply(m, c.msgs...)
		out := strings.Join(strings.Fields(screen.Render(m, screen.View{Conn: screen.ConnOnline}, 160, 50, screen.Plain())), " ")
		for _, s := range c.has {
			if !strings.Contains(out, s) {
				t.Errorf("%s: the screen lacks %q:\n%s", c.name, s, out)
			}
		}
		for _, s := range c.hasNot {
			if strings.Contains(out, s) {
				t.Errorf("%s: the screen has %q:\n%s", c.name, s, out)
			}
		}
	}
}
