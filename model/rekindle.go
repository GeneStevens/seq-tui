package model

import (
	"fmt"
	"slices"
	"strings"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/proto"
)

// The Rekindling (D234): a character at the level cap that has met the gate may
// start again at level 1, keeping itself, a count and a title. The server owns
// every rule; this file keeps what it said: the character's record (Self.Rekindle),
// the offer a preview made (until it is confirmed, replaced or lapses) and the
// words of the last step. Nothing here decides whether a Rekindling is allowed.

// RekindleOffer is the server's preview of a Rekindling, held until it is
// confirmed, replaced by another, or lapses.
type RekindleOffer struct {
	NPC  string                  // the NPC the preview was asked of
	Info *pb.RekindlePreviewInfo // the preview, with the token a confirm must carry
	Text string                  // the server's line for it
}

// Token is the preview's token, "" for none.
func (o *RekindleOffer) Token() string {
	if o == nil {
		return ""
	}
	return o.Info.GetToken()
}

// Expired says the preview's token has lapsed by the game's clock (the server's
// own ruling comes with a confirm, or an expired event).
func (o *RekindleOffer) Expired(now int64) bool {
	return o != nil && o.Info.GetExpiresAtMs() > 0 && now >= o.Info.GetExpiresAtMs()
}

// ClassID resolves what the player typed for a class (an id or a name, in any
// case) against the preview's classes. A word that names none is returned as it
// was typed, so the server can refuse it in its own words.
func (m *Model) ClassID(o *RekindleOffer, word string) string {
	word = strings.TrimSpace(word)
	if o == nil {
		return word
	}
	for _, id := range o.Info.GetClasses() {
		if strings.EqualFold(id, word) || strings.EqualFold(m.Class(id).GetName(), word) {
			return id
		}
	}
	return word
}

// RekindleWords is the server's last line of a Rekindling step, "" before one.
func (m *Model) RekindleWords() string { return m.RekindleLast }

// RekindleConfirmed is the server's line for the Rekindling just made, "" until its
// confirm event has come; ForgetRekindleLine is called before a confirm is sent.
func (m *Model) RekindleConfirmed() string {
	if m.RekindleKind == "confirm" {
		return m.RekindleLast
	}
	return ""
}

// ForgetRekindleLine drops the last line of a Rekindling step.
func (m *Model) ForgetRekindleLine() { m.RekindleLast, m.RekindleKind = "", "" }

// NearestBinder is the binder the character has seen nearest to it, nil for none.
func (m *Model) NearestBinder() *pb.NpcInfo {
	var best *pb.NpcInfo
	for _, n := range m.KnownNPCs() {
		if Service(n) == "binder" && (best == nil || d2(n.GetPos(), m.Self.Pos) < d2(best.GetPos(), m.Self.Pos)) {
			best = n
		}
	}
	return best
}

func cloneRekindle(r *pb.RekindleInfo) *pb.RekindleInfo {
	if r == nil {
		return nil
	}
	return proto.Clone(r).(*pb.RekindleInfo)
}

// applyRekindle follows a step of the character's Rekindling, told to it alone.
func (m *Model) applyRekindle(r *pb.RekindleEvent) {
	m.applyRewards(r)
	if r.GetText() != "" {
		m.RekindleLast, m.RekindleKind = r.GetText(), r.GetKind()
	}
	rec := func() *pb.RekindleInfo {
		if m.Self.Rekindle == nil {
			m.Self.Rekindle = &pb.RekindleInfo{}
		}
		return m.Self.Rekindle
	}
	switch r.GetKind() {
	case "preview":
		m.Offer = &RekindleOffer{NPC: r.GetNpc(), Info: proto.Clone(r.GetPreview()).(*pb.RekindlePreviewInfo), Text: r.GetText()}
	case "confirm":
		m.Offer = nil
		k := rec()
		k.Count, k.Title, k.Eligible, k.Locked = r.GetCount(), r.GetTitle(), false, true // a fresh snapshot follows with the purse
	case "cancel", "expired":
		m.Offer = nil
	case "eligible":
		rec().Eligible = true
	case "unlocked":
		rec().Locked = false
	}
}

// noteBankLocked keeps the server's words for a refused withdrawal from a locked
// bank, to show beside the lock.
func (m *Model) noteBankLocked(r *pb.IntentResult) {
	if !r.GetAccepted() && r.GetReason() == "bank_locked" && r.GetText() != "" {
		m.LockText = r.GetText()
	}
}

// BankLock says the bank and purse are locked by a Rekindling (deposits only),
// with the crowns the purse holds.
func (m *Model) BankLock() (locked bool, purse int64) {
	k := m.Self.Rekindle
	return k.GetLocked(), k.GetPurse()
}

// BankLockWords is why the bank is locked, in the server's words when it has said
// them (a refused withdrawal), else in the client's fallback for the reason.
func (m *Model) BankLockWords() string {
	return firstText(m.LockText, reasons["bank_locked"])
}

// RekindleCount is how many times the character has Rekindled, 0 for never.
func (m *Model) RekindleCount() uint32 { return m.Self.Rekindle.GetCount() }

// SelfTitle is the character's own Rekindling title, "" for none.
func (m *Model) SelfTitle() string { return m.Self.Rekindle.GetTitle() }

// Titled is a character's name with its Rekindling title beside it, "Aria <the
// Kindled>" as an NPC's title is (D76); the bare name for none.
func Titled(name, title string) string {
	title = strings.TrimSpace(title)
	if title == "" || strings.Contains(name, title) {
		return name
	}
	return name + " <" + title + ">"
}

// RekindleTimes says the count in words: "Rekindled once", "Rekindled 3 times";
// "" at 0, which has no title either.
func RekindleTimes(count uint32) string {
	switch count {
	case 0:
		return ""
	case 1:
		return "Rekindled once"
	}
	return fmt.Sprintf("Rekindled %d times", count)
}

// OfferClasses names the preview's classes for the player, as "Warrior (warrior)"
// or the id alone when the menu has no name for it.
func (m *Model) OfferClasses(o *RekindleOffer) []string {
	var out []string
	if o == nil {
		return nil
	}
	for _, id := range o.Info.GetClasses() {
		if n := m.Class(id).GetName(); n != "" && !strings.EqualFold(n, id) {
			out = append(out, fmt.Sprintf("%s (%s)", n, id))
		} else {
			out = append(out, id)
		}
	}
	return slices.Clip(out)
}
