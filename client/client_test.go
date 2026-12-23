package client_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/GeneStevens/seq-tui/client"
	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/record"
	"github.com/GeneStevens/seq/agentkit"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// fake is the server end of one WebSocket connection the client made.
type fake struct {
	in   chan *pb.ClientMessage // what the client sent
	conn *websocket.Conn
	done chan struct{}
}

// server is a development-style gateway for tests: it hands each connection to
// the test as a fake.
type server struct {
	url   string
	conns chan *fake
}

func newServer(t *testing.T) *server {
	t.Helper()
	srv := &server{conns: make(chan *fake, 8)}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		f := &fake{in: make(chan *pb.ClientMessage, 64), conn: c, done: make(chan struct{})}
		srv.conns <- f
		defer close(f.done)
		for {
			_, b, err := c.Read(context.Background())
			if err != nil {
				return
			}
			var m pb.ClientMessage
			if proto.Unmarshal(b, &m) == nil {
				f.in <- &m
			}
		}
	}))
	t.Cleanup(ts.Close)
	srv.url = "wss" + strings.TrimPrefix(ts.URL, "https")
	return srv
}

func (s *server) accept(t *testing.T) *fake {
	t.Helper()
	// The wait is for the connection itself: a client that cannot connect
	// fails its own call, which ends the test.
	return <-s.conns
}

func (f *fake) Close() { _ = f.conn.CloseNow() }

func (f *fake) say(b any) {
	var m *pb.ServerMessage
	switch v := b.(type) {
	case *pb.Welcome:
		m = &pb.ServerMessage{Body: &pb.ServerMessage_Welcome{Welcome: v}}
	case *pb.Snapshot:
		m = &pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: v}}
	case *pb.Event:
		m = &pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: v}}
	case *pb.IntentResult:
		m = &pb.ServerMessage{Body: &pb.ServerMessage_IntentResult{IntentResult: v}}
	case *pb.Error:
		m = &pb.ServerMessage{Body: &pb.ServerMessage_Error{Error: v}}
	case *pb.Pong:
		m = &pb.ServerMessage{Body: &pb.ServerMessage_Pong{Pong: v}}
	case *pb.RegionMap:
		m = &pb.ServerMessage{Body: &pb.ServerMessage_RegionMap{RegionMap: v}}
	}
	b2, _ := proto.Marshal(m)
	_ = f.conn.Write(context.Background(), websocket.MessageBinary, b2)
}

func (f *fake) next(t *testing.T) *pb.ClientMessage {
	t.Helper()
	select {
	case m := <-f.in:
		return m
	case <-f.done: // the connection ended: what it sent before is still in f.in
		select {
		case m := <-f.in:
			return m
		default:
		}
		t.Error("the client sent nothing before the connection ended")
		return &pb.ClientMessage{}
	}
}

func snap(seq uint64) *pb.Snapshot {
	return &pb.Snapshot{Seq: seq, Space: "outskirts", Self: &pb.SelfState{Entity: &pb.EntityState{Id: "char-aria", Name: "Aria", Hp: 100, MaxHp: 120, Pos: &pb.Pos{}}}}
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return c
}

// login runs the hello/select exchange, which the server answers, and returns
// the server's end of the connection.
func login(t *testing.T, srv *server, s *client.Session) *fake {
	t.Helper()
	fc := make(chan *fake, 1)
	go func() {
		f := srv.accept(t)
		fc <- f
		h := f.next(t).GetHello()
		if h.GetCredential() != "seq_st_human" || h.GetProtocolVersion() != client.ProtocolVersion || h.GetClient() != "seq-tui" {
			t.Errorf("hello %v", h)
		}
		f.say(&pb.Welcome{ProtocolVersion: client.ProtocolVersion})
		sel := f.next(t).GetSelect()
		if sel.GetCharacter() != "me-1" || sel.GetSession() != "sess" {
			t.Errorf("select %v", sel)
		}
		f.say(snap(10))
	}()
	if err := s.Login(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return <-fc
}

// untilModel waits on the session's own notice of a change (Changed) until pred
// holds of its model: no clock, no polling. A wait that cannot end is the test
// binary's to stop.
func untilModel(s *client.Session, pred func(*model.Model) bool) {
	for {
		changed := s.Changed() // before reading, so no change is missed
		ok := false
		s.View(func(m *model.Model) { ok = pred(m) })
		if ok {
			return
		}
		<-changed
	}
}

// untilClosed waits until the session's connection is down: a drop is a change
// the session announces too.
func untilClosed(s *client.Session) {
	for {
		changed := s.Changed()
		if closed, _ := s.Closed(); closed {
			return
		}
		<-changed
	}
}

func newSession(srv *server, rec *record.Writer) *client.Session {
	return client.NewSession(client.Config{URL: srv.url, TLS: &tls.Config{InsecureSkipVerify: true}, Credential: "seq_st_human", Character: "me-1", Session: "sess", Record: rec})
}

// The whole dale is asked for on a short connection of its own (the toolkit
// has no call for it): hello with the credential and no character, the one
// question, and the answer folded into the model. The play connection is not
// touched, and the side connection's welcome is not taken for a new connection.
func TestTheWholeDaleIsAskedForOnASideConnection(t *testing.T) {
	srv := newServer(t)
	s := newSession(srv, nil)
	play := login(t, srv, s)
	var before int
	s.View(func(m *model.Model) { before = m.Connections })
	go func() {
		f := srv.accept(t)
		if h := f.next(t).GetHello(); h.GetCredential() != "seq_st_human" || h.GetProtocolVersion() != client.ProtocolVersion || h.GetClient() != "seq-tui" {
			t.Errorf("hello %v", h)
		}
		f.say(&pb.Welcome{ProtocolVersion: client.ProtocolVersion})
		req := f.next(t).GetRegionMap()
		if req == nil {
			t.Error("no region_map asked")
		}
		f.say(&pb.RegionMap{RequestId: req.GetRequestId(), Zones: []*pb.RegionZone{{Id: "town", Map: &pb.ZoneMap{Name: "Thornwick"}}}})
	}()
	if err := s.RegionMap(ctx(t)); err != nil {
		t.Fatal(err)
	}
	s.View(func(m *model.Model) {
		if len(m.Region.GetZones()) != 1 || m.Connections != before {
			t.Errorf("region %v, connections %d (was %d)", m.Region, m.Connections, before)
		}
	})
	select {
	case m := <-play.in:
		t.Errorf("the play connection was sent %v", m)
	default:
	}
}

func TestLoginAndEveryIntent(t *testing.T) {
	srv := newServer(t)
	s := newSession(srv, nil)
	f := login(t, srv, s)
	s.View(func(m *model.Model) {
		if !m.Ready() || m.Self.Name != "Aria" || m.Last() != 10 {
			t.Errorf("model after login: %+v", m.Self)
		}
	})
	c := ctx(t)
	type cmd struct {
		kind string
		send func() (string, error)
		ok   func(*pb.Intent) bool
	}
	cmds := []cmd{
		{"move", func() (string, error) { return s.Move(c, 5000, 6000) }, func(i *pb.Intent) bool { return i.GetMove().GetDestination().GetY() == 6000 }},
		{"stop", func() (string, error) { return s.Stop(c) }, func(i *pb.Intent) bool { return i.GetStop() != nil }},
		{"target", func() (string, error) { return s.Target(c, "mob-1") }, func(i *pb.Intent) bool { return i.GetTarget().GetTarget() == "mob-1" }},
		{"attack", func() (string, error) { return s.Attack(c, true) }, func(i *pb.Intent) bool { return i.GetAttack().GetOn() }},
		{"loot", func() (string, error) { return s.Loot(c, "drop-1") }, func(i *pb.Intent) bool { return i.GetLoot().GetDrop() == "drop-1" }},
		{"use_door", func() (string, error) { return s.UseDoor(c, "line-east") }, func(i *pb.Intent) bool { return i.GetUseDoor().GetDoor() == "line-east" }},
		{"release", func() (string, error) { return s.Release(c) }, func(i *pb.Intent) bool { return i.GetRelease() != nil }},
		{"instance_open", func() (string, error) { return s.OpenInstance(c, "quick-turns") }, func(i *pb.Intent) bool { return i.GetInstanceOpen().GetPreset() == "quick-turns" }},
		{"plan", func() (string, error) {
			return s.SubmitPlan(c, agentkit.StepMove(1000, 2000), agentkit.StepTarget("mob-1"), agentkit.StepAttack(true), agentkit.StepLoot("drop-1"), agentkit.StepUseDoor("gate-north"), agentkit.StepStop())
		}, func(i *pb.Intent) bool {
			ts := i.GetTurnSubmit()
			st := ts.GetSteps()
			return len(st) == 6 && !ts.GetStandIn() && st[0].GetMove().GetDestination().GetX() == 1000 && st[1].GetTarget().GetTarget() == "mob-1" &&
				st[2].GetAttack().GetOn() && st[3].GetLoot().GetDrop() == "drop-1" && st[4].GetUseDoor().GetDoor() == "gate-north" && st[5].GetStop() != nil
		}},
	}
	for n, k := range cmds {
		id, err := k.send()
		if err != nil {
			t.Fatal(err)
		}
		got := f.next(t).GetIntent()
		if got.GetIntentId() != id || got.GetSeq() != uint64(n+1) || !k.ok(got) {
			t.Errorf("%s: sent %v for id %s", k.kind, got, id)
		}
		reason := ""
		if k.kind == "use_door" {
			reason = "door_unavailable"
		}
		f.say(&pb.IntentResult{IntentId: id, Accepted: reason == "", Reason: reason})
		st, err := s.Result(c, id)
		if err != nil {
			t.Fatal(err)
		}
		if st.Kind != k.kind || (reason == "") != (st.State == model.IntentAccepted) || st.Reason != reason {
			t.Errorf("%s: status %+v", k.kind, st)
		}
	}
	if err := s.Logout(c); err != nil {
		t.Fatal(err)
	}
	if f.next(t).GetLogout() == nil || !s.LoggedOut() {
		t.Error("logout not sent")
	}
}

// A command sent with Directing is one for another character of the account
// (D56): the intent names it, and the answer comes back to this session.
func TestDirectedIntentsNameTheirCharacter(t *testing.T) {
	srv := newServer(t)
	s := newSession(srv, nil)
	f := login(t, srv, s)
	c := ctx(t)
	for _, k := range []struct {
		send func(context.Context) (string, error)
		ok   func(*pb.Intent) bool
	}{
		{func(c context.Context) (string, error) { return s.Move(c, 5000, 6000) }, func(i *pb.Intent) bool { return i.GetMove().GetDestination().GetY() == 6000 }},
		{func(c context.Context) (string, error) { return s.UseAbility(c, 2, "mob-1") }, func(i *pb.Intent) bool { return i.GetUseAbility().GetSlot() == 2 }},
		{func(c context.Context) (string, error) { return s.SubmitPlan(c, agentkit.StepStop()) }, func(i *pb.Intent) bool { return len(i.GetTurnSubmit().GetSteps()) == 1 }},
	} {
		id, err := k.send(client.Directing(c, "me-2"))
		if err != nil {
			t.Fatal(err)
		}
		if got := f.next(t).GetIntent(); got.GetIntentId() != id || got.GetCharacter() != "me-2" || !k.ok(got) {
			t.Errorf("directed intent %v for id %s", got, id)
		}
		f.say(&pb.IntentResult{IntentId: id, Accepted: true})
		if st, err := s.Result(c, id); err != nil || st.State != model.IntentAccepted {
			t.Errorf("the answer to a directed intent: %+v %v", st, err)
		}
	}
	id, err := s.Stop(c) // an ordinary command is the session's own character's
	if err != nil {
		t.Fatal(err)
	}
	if got := f.next(t).GetIntent(); got.GetIntentId() != id || got.GetCharacter() != "" {
		t.Errorf("an ordinary intent names %q", got.GetCharacter())
	}
}

func TestSelectRefused(t *testing.T) {
	srv := newServer(t)
	s := newSession(srv, nil)
	go func() {
		f := srv.accept(t)
		f.next(t)
		f.say(&pb.Welcome{ProtocolVersion: client.ProtocolVersion})
		f.next(t)
		f.say(&pb.Error{Code: pb.ErrorCode_ERROR_CODE_SELECT_REFUSED, Message: "not your character"})
	}()
	err := s.Login(ctx(t))
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("not your character")) {
		t.Fatalf("err %v", err)
	}
}

func TestDropResumeAndResend(t *testing.T) {
	srv := newServer(t)
	var buf bytes.Buffer
	s := newSession(srv, record.NewWriter(&buf))
	f1 := login(t, srv, s)
	c := ctx(t)
	f1.say(&pb.Event{Seq: 11, Body: &pb.Event_RulesTick{RulesTick: &pb.RulesTick{}}})
	id, err := s.Move(c, 1, 2) // in flight when the connection drops
	if err != nil {
		t.Fatal(err)
	}
	f1.next(t)
	f1.Close()
	untilClosed(s)
	go func() {
		f2 := srv.accept(t)
		f2.next(t) // hello
		f2.say(&pb.Welcome{ProtocolVersion: client.ProtocolVersion})
		r := f2.next(t).GetResume()
		if r.GetSession() != "sess" || r.GetLastSeq() != 11 {
			t.Errorf("resume %v: it must name the session and the last event applied", r)
		}
		f2.next(t) // the toolkit's ping, which makes sure a replay is back
		f2.say(&pb.Pong{Nonce: 1})
		again := f2.next(t).GetIntent()
		if again.GetIntentId() != id || again.GetMove().GetDestination().GetX() != 1 {
			t.Errorf("resent %v, want %s unchanged", again, id)
		}
		f2.say(&pb.Event{Seq: 12, Body: &pb.Event_RulesTick{RulesTick: &pb.RulesTick{}}})
		f2.say(&pb.IntentResult{IntentId: id, Accepted: true})
	}()
	if err := s.Reconnect(c); err != nil {
		t.Fatal(err)
	}
	if st, err := s.Result(c, id); err != nil || st.State != model.IntentAccepted {
		t.Fatalf("result %+v %v", st, err)
	}
	s.View(func(m *model.Model) {
		if m.Last() != 12 || m.Connections != 2 || len(m.Faults) != 0 || m.Duplicates != 0 {
			t.Errorf("last %d connections %d faults %v dups %d", m.Last(), m.Connections, m.Faults, m.Duplicates)
		}
	})
	// the session was recorded, across both connections, and replays to the same model
	s.Close() // the recording is written off the session lock; a clean exit has it all
	msgs, err := record.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	rm := model.New()
	for _, m := range msgs {
		rm.Apply(m)
	}
	if rm.Last() != 12 || rm.Connections != 2 || len(msgs) != 7 {
		t.Errorf("replay: last %d connections %d messages %d", rm.Last(), rm.Connections, len(msgs))
	}
}
