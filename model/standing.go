package model

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Standing (D236): how the server says the character stands toward each thing an
// NPC offers. The model keeps what the server said and computes no rule: a
// train, quest or service offer is listed when the server calls it welcome, a
// not_yet one is told in the server's reason when it is tried, an elsewhere or
// outgrown one is not listed. When the server sends no standing (one that
// predates it, or an NPC that offers nothing), nothing here changes anything.

// Offer kinds and standings, as the server names them.
const (
	OfferTrain   = "train"
	OfferQuest   = "quest"
	OfferService = "service"

	StandWelcome = "welcome"
	StandNotYet  = "not_yet"
)

// Service offer ids.
const (
	ServiceBind     = "bind"
	ServiceRekindle = "rekindle"
)

// standingRank orders standings, best first, as the server ranks a kind's offers.
var standingRank = []string{StandWelcome, StandNotYet, "outgrown", "elsewhere"}

// StandingsOf is how the character stands toward what the NPC offers: the NPC's
// own list as the last snapshot told it, else the one its last talk came with.
// Nil when the server told none.
func (m *Model) StandingsOf(npc string) []*pb.OfferStanding {
	if n := m.NPC(npc); n != nil && len(n.GetStanding()) > 0 {
		return n.GetStanding()
	}
	if d := m.Said(npc); d != nil {
		return d.Standing
	}
	return nil
}

// OfferStandingOf is the standing of the NPC's offer of that kind and id, nil
// when the server told none for it. An empty id matches any offer of the kind;
// of several, the best standing speaks (the server's own order).
func (m *Model) OfferStandingOf(npc, kind, id string) *pb.OfferStanding {
	var best *pb.OfferStanding
	for _, o := range m.StandingsOf(npc) {
		if o.GetKind() != kind || (id != "" && o.GetId() != id) {
			continue
		}
		if best == nil || rankOf(o.GetStanding()) < rankOf(best.GetStanding()) {
			best = o
		}
	}
	return best
}

func rankOf(standing string) int {
	if i := slices.Index(standingRank, standing); i >= 0 {
		return i
	}
	return len(standingRank)
}

// optionOffer is the offer a dialogue option's action stands for: the train,
// bind and Rekindling actions. Every other action (buying, banking, a board, the
// ferry, directions) is not one of these offers: kind is "".
func optionOffer(action string) (kind, id string) {
	switch action {
	case "train":
		return OfferTrain, ""
	case "bind":
		return OfferService, ServiceBind
	case "rekindle_preview":
		return OfferService, ServiceRekindle
	}
	return "", ""
}

// Listed says whether a talk lists the dialogue option: any option the server
// has no standing for, and any whose offer is welcome. A train, bind or
// Rekindling option whose offer stands not_yet, elsewhere or outgrown is left
// out; a not_yet one is told by NotYetWhy when the command is tried.
func (m *Model) Listed(npc string, o *pb.DialogueOption) bool {
	kind, id := optionOffer(o.GetAction())
	if kind == "" {
		return true
	}
	s := m.OfferStandingOf(npc, kind, id)
	return s == nil || s.GetStanding() == StandWelcome
}

// TalkOptions are the actions the NPC's last talk lists for the character, in
// the server's order, less the ones whose offer is not welcome.
func (m *Model) TalkOptions(npc string) []*pb.DialogueOption {
	d := m.Said(npc)
	if d == nil {
		return nil
	}
	if len(m.StandingsOf(npc)) == 0 {
		return d.Options
	}
	var out []*pb.DialogueOption
	for _, o := range d.Options {
		if m.Listed(npc, o) {
			out = append(out, o)
		}
	}
	return out
}

// NotYetWhy is the NPC's reason, in plain words, for an offer the server says
// stands not_yet: "Gorran Stoutarm won't teach you yet: you need level 6." Empty
// when the offer stands any other way or the server told none: the command is
// then sent, and the server answers it in its own words.
func (m *Model) NotYetWhy(npc, kind, id string) string {
	o := m.OfferStandingOf(npc, kind, id)
	if o == nil || o.GetStanding() != StandNotYet {
		return ""
	}
	return fmt.Sprintf("%s won't %s yet: %s.", m.NPCName(npc), m.offerVerb(npc, o), ReasonWords(o.GetReason()))
}

// offerVerb is what the NPC would do for the offer, to follow "won't".
func (m *Model) offerVerb(npc string, o *pb.OfferStanding) string {
	switch o.GetKind() {
	case OfferTrain:
		return "teach you"
	case OfferQuest:
		for _, q := range m.npcOffers(npc) {
			if q.GetId() == o.GetId() && q.GetName() != "" {
				return "give you " + q.GetName()
			}
		}
		return "give you that quest"
	case OfferService:
		switch o.GetId() {
		case ServiceBind:
			return "bind you here"
		case ServiceRekindle:
			return "Rekindle you"
		}
	}
	return "do that for you"
}

func (m *Model) npcOffers(npc string) []*pb.QuestOfferInfo {
	if n := m.NPC(npc); n != nil {
		return n.GetQuestOffers()
	}
	return nil
}

// ReasonWords says a standing's machine reason in words a player reads:
// "level:6" is "you need level 6".
func ReasonWords(reason string) string {
	what, arg, _ := strings.Cut(reason, ":")
	switch what {
	case "level":
		if n, err := strconv.Atoi(arg); err == nil {
			return fmt.Sprintf("you need level %d", n)
		}
	case "quest":
		if arg != "" {
			return "finish the quest " + strings.ReplaceAll(arg, "-", " ") + " first"
		}
	case "condition":
		return "come back later"
	case "gate":
		return "you can't yet"
	}
	return "not yet"
}

// QuestListed says whether a talk lists the quest chain the NPC holds: one the
// server calls welcome, or one it told no standing for (the plain old way: the
// offer's own lock decides how it reads).
func (m *Model) QuestListed(npc string, o *pb.QuestOfferInfo) bool {
	s := m.OfferStandingOf(npc, OfferQuest, o.GetId())
	return s == nil || s.GetStanding() == StandWelcome
}

// QuestNotYetWhy is the reason, in a few words, one quest chain the NPC holds
// stands not_yet ("Grave Goods: not yet, you need level 6."), when it holds no
// chain that is welcome; else empty. It is what talking to them again tells when
// no chain is on offer yet.
func (m *Model) QuestNotYetWhy(npc string) string {
	if len(m.StandingsOf(npc)) == 0 {
		return ""
	}
	var wait *pb.OfferStanding
	for _, o := range m.StandingsOf(npc) {
		if o.GetKind() != OfferQuest {
			continue
		}
		if o.GetStanding() == StandWelcome {
			return ""
		}
		if o.GetStanding() == StandNotYet && wait == nil {
			wait = o
		}
	}
	if wait == nil {
		return ""
	}
	name := ""
	for _, q := range m.npcOffers(npc) {
		if q.GetId() == wait.GetId() {
			name = q.GetName()
		}
	}
	if name == "" {
		name = "a quest"
	}
	return fmt.Sprintf("%s: not yet, %s.", name, ReasonWords(wait.GetReason()))
}
