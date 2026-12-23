package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Shift+M opens the large map's page of the whole dale and asks the server for
// it once a session (it is sent only when asked); M opens it from the zone's
// page too, and M or Esc closes it.
func TestShiftMOpensTheWholeDaleAndAsksForItOnce(t *testing.T) {
	a, _, _ := chatApp()
	if _, cmd := a.key("M"); !a.overview || !a.dale || cmd == nil {
		t.Fatalf("Shift+M: overview %v dale %v asked %v", a.overview, a.dale, cmd != nil)
	}
	if !strings.Contains(a.Plain(140, 45), screen.DaleTitle) {
		t.Fatal("the page is not drawn")
	}
	if a.key("esc"); a.overview || a.dale {
		t.Fatal("Esc left the page open")
	}
	a.key("m")
	if _, cmd := a.key("M"); !a.dale || cmd != nil {
		t.Fatalf("M from the zone's page: dale %v, asked again %v", a.dale, cmd != nil)
	}
	if a.key("M"); a.overview {
		t.Fatal("M left the page open")
	}
}

// Show them here is offered only for a player the whois puts in your zone and
// who is not on your map; it asks the server at most once a second, and says the
// server's answer in its own words.
func TestShowThemHereIsOfferedOnlyForOneTheCrowdLeftOut(t *testing.T) {
	const line = "S Show them here (the crowd left them out)"
	for _, c := range []struct {
		card    screen.CharCard
		offered bool
	}{
		{screen.CharCard{Name: "Rhys", State: screen.CardFound, Zone: "Z", Online: true}, true},
		{screen.CharCard{Name: "Mira", State: screen.CardFound, Zone: "Z", Online: true}, false},     // on your map
		{screen.CharCard{Name: "Rhys", State: screen.CardFound, Zone: "Downs", Online: true}, false}, // another zone
		{screen.CharCard{Name: "Rhys", State: screen.CardFound, Online: true}, false},                // anonymous
		{screen.CharCard{Name: "Rhys", State: screen.CardFound, Zone: "Z"}, false},                   // offline
	} {
		a, m, _ := chatApp()
		card := c.card
		a.chat.card = &card
		a.paint.hitsStale = true
		out := a.Plain(140, 45)
		acts := len(a.mouse.hits.CardActs)
		got := a.personKey("s", m)
		if strings.Contains(out, line) != c.offered || (acts == screen.CardActions+1) != c.offered || (got.Kind == PersonDo) != c.offered {
			t.Errorf("%+v: offered %v (drawn %v, %d actions, key %+v)", c.card, c.offered, strings.Contains(out, line), acts, got)
		}
	}

	a, _, now := chatApp()
	ask := func() bool {
		a.chat.card = &screen.CharCard{Name: "Rhys", State: screen.CardFound, Zone: "Z", Online: true}
		_, cmd := a.personDo(screen.ActShow)
		return cmd != nil
	}
	if !ask() || ask() || a.view.Notice != "Rhys: limited" || !a.view.NoticeBad {
		t.Fatalf("a second ask within a second was sent, or not refused as limited: %q", a.view.Notice)
	}
	*now = now.Add(time.Second)
	if !ask() {
		t.Fatal("an ask a second later was not sent")
	}
	for _, c := range []struct {
		rep  *pb.ShowCharacterReply
		err  error
		note string
		bad  bool
	}{
		{&pb.ShowCharacterReply{Name: "Rhys", Shown: true}, nil, "Rhys: shown", false},
		{&pb.ShowCharacterReply{Name: "Rhys"}, nil, "Rhys: not shown", true},
		{&pb.ShowCharacterReply{Name: "Rhys", Limited: true}, nil, "Rhys: limited", true},
		{nil, errors.New("not connected"), "Rhys: not connected", true},
	} {
		if r := showNote("Rhys", c.rep, c.err); r.note != c.note || r.bad != c.bad {
			t.Errorf("%v %v: %q bad %v, want %q bad %v", c.rep, c.err, r.note, r.bad, c.note, c.bad)
		}
	}
}
