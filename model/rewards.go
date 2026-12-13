package model

import (
	"fmt"
	"slices"
	"strings"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/proto"
)

// The Rekindling's rewards (D235; SEQ-418 to SEQ-420): embers that buy boons, vows
// taken at a Rekindling, the Echo of a class earned, the Roll of the Hearth and
// the world's news lines. The server owns every number and rule; this file keeps
// what it said: the previews it made (until confirmed, replaced or lapsed), the
// Roll as last read and the changes to the character's record its events tell.
// Nothing here decides what an ember buys, when a vow breaks or who is on the Roll.

// NewsPrefix leads the log line of a news line of the world (SEQ-419).
const NewsPrefix = "News: "

// BoonOffer is the server's preview of what an ember would buy, held until it is
// confirmed, replaced, or lapses.
type BoonOffer struct {
	NPC  string
	Info *pb.BoonPreviewInfo
	Text string // the server's line for it
}

// Token is the preview's token, "" for none.
func (o *BoonOffer) Token() string {
	if o == nil {
		return ""
	}
	return o.Info.GetToken()
}

// Expired says the preview's token has lapsed by the game's clock.
func (o *BoonOffer) Expired(now int64) bool {
	return o != nil && o.Info.GetExpiresAtMs() > 0 && now >= o.Info.GetExpiresAtMs()
}

// EchoOffer is the server's preview of the Echo a confirm would choose.
type EchoOffer struct {
	NPC  string
	Info *pb.EchoPreviewInfo
	Text string
}

// Token is the preview's token, "" for none.
func (o *EchoOffer) Token() string {
	if o == nil {
		return ""
	}
	return o.Info.GetToken()
}

// Expired says the preview's token has lapsed by the game's clock.
func (o *EchoOffer) Expired(now int64) bool {
	return o != nil && o.Info.GetExpiresAtMs() > 0 && now >= o.Info.GetExpiresAtMs()
}

// Ref is the Echo previewed as "class:ability", "" for none.
func (o *EchoOffer) Ref() string {
	if o == nil || o.Info == nil {
		return ""
	}
	return EchoRef(o.Info.GetClassId(), o.Info.GetAbilityId())
}

// EchoRef is an Echo as the wire names it: "class:ability".
func EchoRef(class, ability string) string { return class + ":" + ability }

// HasRewards says the server has sent the character something of the rewards: its
// embers, boons, vows, Echo or a choice of one, or a setting that keeps it off the
// Roll. A world that sends none shows none of them.
func (m *Model) HasRewards() bool {
	k := m.Self.Rekindle
	return k.GetEmbers() > 0 || len(k.GetBoons()) > 0 || len(k.GetVows()) > 0 || k.GetEcho() != nil || len(k.GetEchoOffer()) > 0 || k.GetPrivate()
}

// Unspent is the embers earned and not yet spent.
func (m *Model) Unspent() uint32 {
	k := m.Self.Rekindle
	return k.GetEmbers() - min(k.GetSpent(), k.GetEmbers())
}

// BoonID resolves what the player typed for a boon (an id or a name, in any case)
// against the boons the character holds; a word that names none is returned as it
// was typed, so the server can refuse it in its own words.
func (m *Model) BoonID(word string) string {
	word = strings.TrimSpace(word)
	for _, b := range m.Self.Rekindle.GetBoons() {
		if strings.EqualFold(b.GetId(), word) || strings.EqualFold(b.GetName(), word) {
			return b.GetId()
		}
	}
	return word
}

// EchoChoices are the Echoes on offer to choose from: a Rekindling preview's when
// one is held, else the ones the record offers the character at the NPC.
func (m *Model) EchoChoices() []*pb.EchoOption {
	if o := m.Offer; o != nil && len(o.Info.GetEchoes()) > 0 {
		return o.Info.GetEchoes()
	}
	return m.Self.Rekindle.GetEchoOffer()
}

// EchoID resolves what the player typed for an Echo against the ones on offer:
// "class:ability" as it is, or an ability's id or name alone when it names one
// Echo. A word that names none is returned as typed, for the server to refuse.
func (m *Model) EchoID(word string) string {
	word = strings.TrimSpace(word)
	var found []string
	for _, o := range m.EchoChoices() {
		ref := EchoRef(o.GetClassId(), o.GetAbilityId())
		switch {
		case strings.EqualFold(ref, word):
			return ref
		case strings.EqualFold(o.GetAbilityId(), word), strings.EqualFold(o.GetName(), word):
			if !slices.Contains(found, ref) {
				found = append(found, ref)
			}
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return word
}

// VowID resolves what the player typed for a vow against the Rekindling preview's
// vows (case aside); a word that names none is sent as typed.
func (m *Model) VowID(word string) string {
	if o := m.Offer; o != nil {
		for _, v := range o.Info.GetVows() {
			if strings.EqualFold(v, word) {
				return v
			}
		}
	}
	return word
}

// EchoActive says the Echo may be used now: it is in its slot and the server has
// not called it silent. An Echo the record does not name is taken as active.
func (m *Model) EchoActive() bool {
	e := m.Self.Rekindle.GetEcho()
	return m.Self.Echo.Ability != "" && (e == nil || e.GetActive())
}

// applyRoll keeps the Roll of the Hearth a read at its board brought.
func (m *Model) applyRoll(r *pb.RollBoard) {
	m.Roll, m.RollN = proto.Clone(r).(*pb.RollBoard), m.RollN+1
}

// NearestRollBoard is the NPC the Roll should be asked of: the one it was last
// read at while it is in view, else the nearest whose id or role names a roll,
// else the nearest NPC at all (the server answers in its own words when it is not
// the board). nil when no NPC is known.
func (m *Model) NearestRollBoard() *pb.NpcInfo {
	if id := m.Roll.GetNpc(); id != "" {
		if n := m.NPC(id); n != nil {
			return n
		}
	}
	var best *pb.NpcInfo
	for _, n := range m.KnownNPCs() {
		named := strings.Contains(strings.ToLower(n.GetId()), "roll") || strings.Contains(strings.ToLower(n.GetRole()), "roll") ||
			slices.ContainsFunc(n.GetRoles(), func(r string) bool { return strings.Contains(strings.ToLower(r), "roll") })
		if named && (best == nil || d2(n.GetPos(), m.Self.Pos) < d2(best.GetPos(), m.Self.Pos)) {
			best = n
		}
	}
	if best == nil {
		best = m.NearestNPC()
	}
	return best
}

// rekindleRecord is the character's record, made for an event that changes it
// before a snapshot has brought one.
func (m *Model) rekindleRecord() *pb.RekindleInfo {
	if m.Self.Rekindle == nil {
		m.Self.Rekindle = &pb.RekindleInfo{}
	}
	return m.Self.Rekindle
}

// applyRewards follows an event of the rewards, told to the character alone. The
// next snapshot replaces the record, so each change is only what the event says.
func (m *Model) applyRewards(r *pb.RekindleEvent) {
	switch r.GetKind() {
	case "confirm":
		m.BoonPrev, m.EchoPrev = nil, nil
	case "boon_preview":
		m.BoonPrev = &BoonOffer{NPC: r.GetNpc(), Info: proto.Clone(r.GetBoonPreview()).(*pb.BoonPreviewInfo), Text: r.GetText()}
	case "boon_cancel", "boon_expired":
		m.BoonPrev = nil
	case "ember_spent":
		name := ""
		if o := m.BoonPrev; o != nil && o.Info.GetBoonId() == r.GetBoon() {
			name = o.Info.GetName()
		}
		m.BoonPrev = nil
		k := m.rekindleRecord()
		k.Spent++
		if k.EmberCapLeft > 0 {
			k.EmberCapLeft--
		}
		for _, b := range k.Boons {
			if b.GetId() == r.GetBoon() {
				b.Ranks = r.GetRanks()
				return
			}
		}
		k.Boons = append(k.Boons, &pb.BoonInfo{Id: r.GetBoon(), Name: firstText(name, r.GetBoon()), Ranks: r.GetRanks()})
	case "echo_preview":
		m.EchoPrev = &EchoOffer{NPC: r.GetNpc(), Info: proto.Clone(r.GetEchoPreview()).(*pb.EchoPreviewInfo), Text: r.GetText()}
	case "echo_cancel", "echo_expired":
		m.EchoPrev = nil
	case "echo_chosen":
		m.EchoPrev = nil
		k := m.rekindleRecord()
		name := r.GetEchoAbility()
		for _, o := range k.GetEchoOffer() {
			if o.GetClassId() == r.GetEchoClass() && o.GetAbilityId() == r.GetEchoAbility() {
				name = o.GetName()
			}
		}
		k.Echo = &pb.EchoInfo{ClassId: r.GetEchoClass(), AbilityId: r.GetEchoAbility(), Name: name, Slot: r.GetEchoSlot(), Active: true}
		k.EchoOffer = nil
		if r.GetEchoSlot() == EchoSlot {
			m.Self.Echo = SlotState{Ability: r.GetEchoAbility()}
		}
	case "public_rekindling":
		m.rekindleRecord().Private = !r.GetPublicRekindling()
	case "vow_taken", "vow_broken", "vow_kept":
		m.noteVow(r.GetKind(), r.GetVow())
	}
}

// noteVow marks a vow of the run taken, broken or kept.
func (m *Model) noteVow(kind, id string) {
	if id == "" {
		return
	}
	k := m.rekindleRecord()
	for _, v := range k.Vows {
		if v.GetId() == id {
			switch kind {
			case "vow_broken":
				v.Broken = true
			case "vow_kept":
				v.Kept = true
			}
			return
		}
	}
	k.Vows = append(k.Vows, &pb.VowInfo{Id: id, Broken: kind == "vow_broken", Kept: kind == "vow_kept"})
}

// VowState says a vow of the run in a word: "holding", "kept" or "broken".
func VowState(v *pb.VowInfo) string {
	switch {
	case v.GetKept():
		return "kept"
	case v.GetBroken():
		return "broken"
	}
	return "holding"
}

// BoonEffect is a boon's share of its stat in words: "+5% max hp".
func BoonEffect(b *pb.BoonInfo) string {
	return fmt.Sprintf("+%d%% %s", b.GetPct(), strings.ReplaceAll(b.GetStat(), "_", " "))
}
