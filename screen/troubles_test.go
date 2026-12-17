package screen_test

import (
	"strings"
	"testing"

	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// A trouble's moments as the server tells them (seq D246.3): posted, started
// and ended to the zone as world events, the news line to the world as an
// announcement. The log says each, the banner the last, and the You panel keeps
// what is on, where and until when (the window end the server sent), until the
// server says it is over. A late joiner is told the start mid-window and shown
// it the same way. A server that sends no end is shown none.
func TestTroublesInTheLogBannerAndYouPanel(t *testing.T) {
	moment := func(seq uint64, kind, text string, endsInMs int64) *pb.ServerMessage {
		w := &pb.WorldEvent{Event: "outskirts-raided", Name: "Outskirts Raided", Kind: kind, Text: text}
		if endsInMs > 0 { // the window end as the wire carries it (fields 6 and 7, sint64)
			b, _ := proto.Marshal(w)
			gameMs := int64(seq) * 100
			b = protowire.AppendVarint(protowire.AppendTag(b, 6, protowire.VarintType), protowire.EncodeZigZag(gameMs+endsInMs))
			b = protowire.AppendVarint(protowire.AppendTag(b, 7, protowire.VarintType), protowire.EncodeZigZag(endsInMs))
			w = &pb.WorldEvent{}
			if err := proto.Unmarshal(b, w); err != nil {
				t.Fatal(err)
			}
		}
		return event(seq, func(e *pb.Event) { e.Body = &pb.Event_WorldEvent{WorldEvent: w} })
	}
	const half = 30 * 60_000 // the window has half an hour left: 16:04 + 30 min
	posted := moment(3, "trouble_posted", "The reeve posts a warning: raiders by the hour.", 2*half)
	started := moment(4, "trouble_started", "Raiders are at the farms. See the reeve.", half)
	noEnd := moment(4, "trouble_started", "Raiders are at the farms. See the reeve.", 0)
	news := &pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Kind: "news", Text: "Raiders harry the Outskirts again."}}}
	ended := moment(6, "trouble_ended", "The raiders are gone for now.", 0)
	travel := event(5, func(e *pb.Event) { e.Body = &pb.Event_SpaceChanged{SpaceChanged: &pb.SpaceChanged{Space: "elsewhere"}} })

	for _, c := range []struct {
		name   string
		msgs   []*pb.ServerMessage
		has    []string // in the log, the banner or the You panel
		hasNot []string
	}{
		{"posted", []*pb.ServerMessage{posted},
			[]string{"Trouble coming, Outskirts Raided: The reeve posts", "TROUBLE SOON Outskirts Raided", "Soon: Outskirts Raided, Dale, posted", "16:04"}, []string{"Now:"}},
		{"started with its end, and the news line", []*pb.ServerMessage{posted, started, news},
			[]string{"Trouble on, Outskirts Raided, until 16:34: Raiders are at the farms.", "News: Raiders harry the Outskirts again.",
				"TROUBLE Outskirts Raided: Raiders", "Now: Outskirts Raided, Dale, until 16:34"}, []string{"Soon:", "EVENT OVER", "called over", "since"}},
		{"a late joiner, told the start mid-window", []*pb.ServerMessage{started},
			[]string{"Trouble on, Outskirts Raided, until 16:34: Raiders are at the farms.", "Now: Outskirts Raided, Dale, until 16:34"}, []string{"Soon:"}},
		{"a server that sends no end", []*pb.ServerMessage{noEnd},
			[]string{"Trouble, Outskirts Raided, has begun: Raiders", "Now: Outskirts Raided, Dale, since 16:04,", "until it is called over"}, nil},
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
