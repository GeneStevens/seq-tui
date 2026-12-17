package model

import (
	"fmt"
	"slices"
	"strings"
	"time"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Troubles (seq D246.3, SEQ-480): a zone's recurring situations, run by the
// server in windows of its own schedule. The server tells everyone in the zone
// each moment of a window as a WorldEvent of kind trouble_posted,
// trouble_started or trouble_ended, with the trouble's id, name and words; a
// start's news line comes to the whole world as an Announcement of kind news,
// which the log already shows. The client keeps what it was told and computes
// no schedule: it knows no window's end until the server announces it.

// The kinds of a trouble's WorldEvent.
const (
	TroublePosted  = "trouble_posted"
	TroubleStarted = "trouble_started"
	TroubleEnded   = "trouble_ended"
)

// IsTroubleKind says whether a WorldEvent's kind is a trouble's.
func IsTroubleKind(kind string) bool { return strings.HasPrefix(kind, "trouble_") }

// Trouble is a trouble the server posted or started in the character's zone and
// has not yet announced over. On is false while it is only posted (coming).
// Place is the zone it was told in; Since the local time the client was told.
type Trouble struct {
	ID    string
	Name  string
	Place string
	Text  string
	On    bool
	Since time.Time
}

// applyTrouble keeps a trouble's moment: posted or started, it is kept (in the
// order told); ended, it goes.
func (m *Model) applyTrouble(w *pb.WorldEvent, at int64) {
	id := w.GetEvent()
	m.Troubles = slices.DeleteFunc(m.Troubles, func(t Trouble) bool { return t.ID == id })
	switch w.GetKind() {
	case TroublePosted, TroubleStarted:
		since, _ := m.localAt(at)
		name := w.GetName()
		if name == "" {
			name = id
		}
		m.Troubles = append(m.Troubles, Trouble{ID: id, Name: name, Place: m.zoneName(), Text: w.GetText(), On: w.GetKind() == TroubleStarted, Since: since})
	}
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
// "Now: Outskirts Raided, The Outskirts, since 16:04, until it is called over",
// or "Soon: …, posted 15:54". The server sends no window's end, so the line
// says the end is the server's announcement, never a time of the client's.
func TroubleWords(t Trouble) string {
	at := ""
	if !t.Since.IsZero() {
		at = t.Since.Local().Format("15:04")
	}
	switch {
	case t.On && at != "":
		return fmt.Sprintf("Now: %s, %s, since %s, until it is called over", t.Name, t.Place, at)
	case t.On:
		return fmt.Sprintf("Now: %s, %s, until it is called over", t.Name, t.Place)
	case at != "":
		return fmt.Sprintf("Soon: %s, %s, posted %s", t.Name, t.Place, at)
	}
	return fmt.Sprintf("Soon: %s, %s", t.Name, t.Place)
}

// troubleLine is the log line of a trouble's moment.
func troubleLine(name string, w *pb.WorldEvent) string {
	switch w.GetKind() {
	case TroublePosted:
		return fmt.Sprintf("Trouble coming, %s: %s", name, w.GetText())
	case TroubleStarted:
		return fmt.Sprintf("Trouble, %s, has begun: %s", name, w.GetText())
	case TroubleEnded:
		return fmt.Sprintf("Trouble over, %s: %s", name, w.GetText())
	}
	return fmt.Sprintf("Trouble, %s: %s", name, w.GetText())
}
