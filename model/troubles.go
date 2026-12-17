package model

import (
	"fmt"
	"slices"
	"strings"
	"time"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/encoding/protowire"
)

// Troubles (seq D246.3, SEQ-480): a zone's recurring situations, run by the
// server in windows of its own schedule. The server tells everyone in the zone
// each moment of a window as a WorldEvent of kind trouble_posted,
// trouble_started or trouble_ended, with the trouble's id, name and words; a
// start's news line comes to the whole world as an Announcement of kind news,
// which the log already shows. The client keeps what it was told and computes
// no schedule. Since SEQ-482 each moment carries its window's end (ends_at_ms,
// game time, and ends_in_ms, from the event's game time), and a character whose
// stream begins mid-window is told each trouble on as its trouble_started, so a
// late joiner is shown it like anyone in the zone at the start.

// The kinds of a trouble's WorldEvent.
const (
	TroublePosted  = "trouble_posted"
	TroubleStarted = "trouble_started"
	TroubleEnded   = "trouble_ended"
)

// IsTroubleKind says whether a WorldEvent's kind is a trouble's.
func IsTroubleKind(kind string) bool { return strings.HasPrefix(kind, "trouble_") }

// Trouble is a window of a trouble the server posted or started in the
// character's zone and has not yet announced over. On is false while it is
// only posted (coming). Place is the zone it was told in; Since the local time
// the client was told; Until the local time its window ends, as the server said
// (zero from a server that does not say). EndsAtMs is that end in game time,
// which tells one window of a trouble from the next: a trouble whose next
// window is posted while one is on has a line for each.
type Trouble struct {
	ID       string
	Name     string
	Place    string
	Text     string
	On       bool
	Since    time.Time
	Until    time.Time
	EndsAtMs int64
}

// applyTrouble keeps a trouble's moment, window by window: posted or started,
// the window is kept (in the order told); ended, it goes. A start ends any other
// window of the trouble still on (one trouble is not on twice). A server that
// sends no window end has one line per trouble, each moment replacing the last.
func (m *Model) applyTrouble(w *pb.WorldEvent, at int64) {
	id, kind := w.GetEvent(), w.GetKind()
	end := troubleEndsAt(w, at)
	m.Troubles = slices.DeleteFunc(m.Troubles, func(t Trouble) bool {
		return t.ID == id && (end == 0 || t.EndsAtMs == 0 || t.EndsAtMs == end || (kind == TroubleStarted && t.On))
	})
	switch kind {
	case TroublePosted, TroubleStarted:
		since, _ := m.localAt(at)
		name := w.GetName()
		if name == "" {
			name = id
		}
		m.Troubles = append(m.Troubles, Trouble{ID: id, Name: name, Place: m.zoneName(), Text: w.GetText(), On: kind == TroubleStarted, Since: since, Until: m.troubleUntil(w, at), EndsAtMs: end})
	}
}

// troubleEndsAt is the game time a trouble's window ends: ends_at_ms, else the
// event's game time plus ends_in_ms; 0 when the server says neither.
func troubleEndsAt(w *pb.WorldEvent, at int64) int64 {
	endsAt, endsIn := TroubleEnd(w)
	if endsAt == 0 && endsIn > 0 && at > 0 {
		endsAt = at + endsIn
	}
	return endsAt
}

// troubleUntil is the local time a trouble's window ends: the local time of the
// event plus what the server says is left of the window. Zero when the server
// says nothing, or the client has no clock.
func (m *Model) troubleUntil(w *pb.WorldEvent, at int64) time.Time {
	endsAt, endsIn := TroubleEnd(w)
	if endsAt == 0 && endsIn == 0 {
		return time.Time{}
	}
	if endsIn == 0 && at > 0 {
		endsIn = max(endsAt-at, 0)
	}
	t, _ := m.localAt(at)
	if t.IsZero() {
		return t
	}
	return t.Add(time.Duration(endsIn) * time.Millisecond)
}

// TroubleEnd reads a trouble's window end from its WorldEvent (seq SEQ-482):
// ends_at_ms (field 6, game time) and ends_in_ms (field 7, from the event's
// game time), both sint64. The seq module this client pins may predate the
// fields, so they are read through their getters when the generated type has
// them, else from the message's unknown fields, where the binary decoder keeps
// them.
func TroubleEnd(w *pb.WorldEvent) (endsAtMs, endsInMs int64) {
	if g, ok := any(w).(interface {
		GetEndsAtMs() int64
		GetEndsInMs() int64
	}); ok {
		return g.GetEndsAtMs(), g.GetEndsInMs()
	}
	if w == nil {
		return 0, 0
	}
	b := []byte(w.ProtoReflect().GetUnknown())
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			break
		}
		b = b[n:]
		if typ == protowire.VarintType && (num == 6 || num == 7) {
			v, n := protowire.ConsumeVarint(b)
			if n < 0 {
				break
			}
			b = b[n:]
			if num == 6 {
				endsAtMs = protowire.DecodeZigZag(v)
			} else {
				endsInMs = protowire.DecodeZigZag(v)
			}
			continue
		}
		if n = protowire.ConsumeFieldValue(num, typ, b); n < 0 {
			break
		}
		b = b[n:]
	}
	return endsAtMs, endsInMs
}

// forgetTroubles drops the troubles told: the character left the zone, or the
// connection is new. The server tells a zone's troubles only to those in it
// and does not retell one that is on, so an end may be missed; a line that
// could be stale is not kept.
func (m *Model) forgetTroubles() { m.Troubles = nil }

// zoneName is the name of the character's zone: its map's, else the space id.
func (m *Model) zoneName() string {
	if m.Map != nil && m.Map.GetName() != "" && (m.Space == "" || m.Map.GetSpace() == m.Space) {
		return m.Map.GetName()
	}
	return m.Space
}

// TroubleWords is the short line of a trouble while it is on, or posted:
// "Now: Outskirts Raided, The Outskirts, until 16:34", from the window end the
// server sent, or "Soon: …, posted 15:54". A server that sends no end has the
// line say the end is its announcement: "Now: …, since 16:04, until it is
// called over". The time is never one of the client's working out.
func TroubleWords(t Trouble) string {
	at := ""
	if !t.Since.IsZero() {
		at = t.Since.Local().Format("15:04")
	}
	switch {
	case t.On && !t.Until.IsZero():
		return fmt.Sprintf("Now: %s, %s, until %s", t.Name, t.Place, t.Until.Local().Format("15:04"))
	case t.On && at != "":
		return fmt.Sprintf("Now: %s, %s, since %s, until it is called over", t.Name, t.Place, at)
	case t.On:
		return fmt.Sprintf("Now: %s, %s, until it is called over", t.Name, t.Place)
	case at != "":
		return fmt.Sprintf("Soon: %s, %s, posted %s", t.Name, t.Place, at)
	}
	return fmt.Sprintf("Soon: %s, %s", t.Name, t.Place)
}

// troubleLine is the log line of a trouble's moment. A start with its window's
// end says until when it is on, which reads true both at the start and to a
// late joiner told it mid-window: "Trouble on, …, until 16:34: …".
func troubleLine(name string, w *pb.WorldEvent, until time.Time) string {
	switch w.GetKind() {
	case TroublePosted:
		return fmt.Sprintf("Trouble coming, %s: %s", name, w.GetText())
	case TroubleStarted:
		if !until.IsZero() {
			return fmt.Sprintf("Trouble on, %s, until %s: %s", name, until.Local().Format("15:04"), w.GetText())
		}
		return fmt.Sprintf("Trouble, %s, has begun: %s", name, w.GetText())
	case TroubleEnded:
		return fmt.Sprintf("Trouble over, %s: %s", name, w.GetText())
	}
	return fmt.Sprintf("Trouble, %s: %s", name, w.GetText())
}
