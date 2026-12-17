package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/GeneStevens/seq/agentkit"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Delegation (D245; seq-design doc 39): who drives a character, the turn-based
// handoff and its return summary, and the account's unattended budget. The words
// that label a character are the server's (Welcome.control_words); the client
// only puts them where a name is shown.

// ControlTag is the label of a control state shown beside a name: the pack's tag
// ("[Agent]", "[Away]"), "" for a person. A server that sends a labelled state
// but no words gets the toolkit's default tag, so a character an agent or the
// server drives is never shown as if a person did.
func (m *Model) ControlTag(c pb.Control) string {
	if c == pb.Control_CONTROL_PERSON {
		return ""
	}
	for _, w := range m.Welcome.GetControlWords() {
		if w.GetControl() == c && w.GetTag() != "" {
			return w.GetTag()
		}
	}
	return agentkit.ControlDefaultTag(c)
}

// ControlNote is ControlTag as it follows a name: " [Agent]", or "" for a person.
func (m *Model) ControlNote(c pb.Control) string {
	if t := m.ControlTag(c); t != "" {
		return " " + t
	}
	return ""
}

// ControlSentence is the pack's whois sentence for a state ("Played by an
// agent. Nobody is at the keyboard."), "" for a person or when the server gave
// none.
func (m *Model) ControlSentence(c pb.Control) string {
	if c == pb.Control_CONTROL_PERSON {
		return ""
	}
	for _, w := range m.Welcome.GetControlWords() {
		if w.GetControl() == c {
			return w.GetWhois()
		}
	}
	return ""
}

// UnattendedWords is the account's unattended budget today (D245.5) in one line:
// "Unattended today: 1 h 10 m of 2 h at full rate", or, past the budget, "...
// used up: rewards at 25%". "" when the server has not said.
func UnattendedWords(u *pb.UnattendedMeter) string {
	if u == nil || u.GetBudgetMs() <= 0 {
		return ""
	}
	rate := "at full rate"
	if u.GetReduced() {
		rate = fmt.Sprintf("used up: rewards at %d%%", u.GetRatePct())
	}
	return fmt.Sprintf("Unattended today: %s of %s %s", HoursMinutes(u.GetUsedMs()), HoursMinutes(u.GetBudgetMs()), rate)
}

// HoursMinutes writes milliseconds as hours and minutes: "2 h 10 m", "3 h", "45 m".
func HoursMinutes(ms int64) string {
	m := (max(ms, 0) + 30_000) / 60_000
	switch {
	case m < 60:
		return fmt.Sprintf("%d m", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d m", m/60, m%60)
}

// Handoff is what the client has seen of turn-based handoffs (doc 39 §4): the
// latest change of each character in the instance, and what the return summary
// of the character's own last handoff is built from.
type Handoff struct {
	// Last is each character's latest handoff_changed, by entity id.
	Last map[string]*pb.HandoffChanged
	// feed is the character's own events from the start of its last handoff (the
	// "on"), party the party's lines since; open: its end has not been seen.
	feed  []*pb.Event
	party []*pb.ChatMessage
	open  bool
}

// Bounds of what a handoff keeps for its summary: a long one keeps its start.
const (
	handoffFeedCap  = 4096
	handoffPartyCap = 200
)

// noteHandoff keeps what the return summary needs: the handoff's changes, and,
// while the character's own is in force, its rounds, fights and rewards. When it
// ends the summary goes in the log.
func (m *Model) noteHandoff(e *pb.Event) {
	h := &m.Handoff
	if hc := e.GetHandoffChanged(); hc != nil {
		if h.Last == nil {
			h.Last = map[string]*pb.HandoffChanged{}
		}
		h.Last[hc.GetActor()] = hc
		if hc.GetActor() != m.Self.ID {
			return
		}
		switch hc.GetState() {
		case agentkit.HandoffOn:
			h.feed, h.party, h.open = []*pb.Event{e}, nil, true
		case agentkit.HandoffOff, agentkit.HandoffTakenBack:
			if h.open {
				h.feed, h.open = append(h.feed, e), false
				for _, l := range m.ReturnSummaryLines() {
					m.Notice(l)
				}
			}
		}
		return
	}
	if !h.open || len(h.feed) >= handoffFeedCap {
		return
	}
	switch b := e.GetBody().(type) {
	case *pb.Event_RoundResolved:
		h.feed = append(h.feed, e)
	case *pb.Event_Combat:
		if c := b.Combat; c.GetAttacker() == m.Self.ID || c.GetTarget() == m.Self.ID {
			h.feed = append(h.feed, e)
		}
	case *pb.Event_Reward:
		if b.Reward.GetRecipient() == m.Self.ID {
			h.feed = append(h.feed, e)
		}
	}
}

// notePartyLine keeps a party line said while the character's handoff is in force.
func (m *Model) notePartyLine(c *pb.ChatMessage) {
	if h := &m.Handoff; h.open && c.GetChannel() == "party" && len(h.party) < handoffPartyCap {
		h.party = append(h.party, c)
	}
}

// ReturnSummary is the summary of the character's last handoff (doc 39 §4), from
// what this client was told; nil when none came into force while it watched.
func (m *Model) ReturnSummary() *agentkit.HandoffSummary {
	if len(m.Handoff.feed) == 0 {
		return nil
	}
	return agentkit.ReturnSummary(m.Self.ID, m.Handoff.feed, m.Handoff.party)
}

// HandingOff says the character's turns are with its agent now, or will be from
// the next round: its own last handoff change is on, pending or asked. With no
// change seen (a client that connected since) the character's control state
// says it.
func (m *Model) HandingOff() bool {
	h := m.Handoff.Last[m.Self.ID]
	if h == nil {
		return m.Self.Control == pb.Control_CONTROL_STAND_IN
	}
	switch h.GetState() {
	case agentkit.HandoffOn, agentkit.HandoffPending, agentkit.HandoffAsked:
		return true
	}
	return false
}

// ReturnSummaryLines are the return summary in words, nil when there is none.
func (m *Model) ReturnSummaryLines() []string {
	sum := m.ReturnSummary()
	if sum == nil {
		return nil
	}
	var out []string
	switch sum.Ended {
	case "":
		out = append(out, fmt.Sprintf("Your agent is taking your turns since round %d. Any plan of your own, or /handoff off, takes them back.", sum.From))
	case agentkit.HandoffTakenBack:
		out = append(out, fmt.Sprintf("Return summary: your agent took your turns from round %d until your own plan took them back.", sum.From))
	default:
		out = append(out, fmt.Sprintf("Return summary: your agent took your turns from round %d until /handoff off.", sum.From))
	}
	out = append(out, fmt.Sprintf("  Rounds it played: %d. Kills %d, deaths %d, damage taken %d.", sum.Rounds, sum.Kills, sum.Deaths, sum.DamageTaken),
		fmt.Sprintf("  Earned: %d experience, %d crowns.", sum.XP, sum.Crowns))
	if len(sum.Loot) > 0 {
		names := make([]string, len(sum.Loot))
		for i, id := range sum.Loot {
			names[i] = m.ItemName(id)
		}
		out = append(out, "  Loot: "+strings.Join(names, ", ")+".")
	}
	if len(sum.PartyLines) > 0 {
		out = append(out, "  The party said:")
		for _, c := range sum.PartyLines {
			out = append(out, "    "+c.GetFrom()+": "+c.GetText())
		}
	}
	return out
}

// HandoffLines are the handoffs as /handoff with nothing after it says them: the
// asks of others waiting for an answer, the character's own ask, and its return
// summary. nil when there is nothing to say.
func (m *Model) HandoffLines() []string {
	var out []string
	ids := make([]string, 0, len(m.Handoff.Last))
	for id := range m.Handoff.Last {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		h := m.Handoff.Last[id]
		switch {
		case id != m.Self.ID && h.GetState() == agentkit.HandoffAsked:
			name := m.label(id)
			out = append(out, fmt.Sprintf("%s from round %d. /handoff no %s refuses; saying nothing agrees.", firstText(h.GetAsk(), name+" wants to hand their turns to their agent"), h.GetRound(), name))
		case id == m.Self.ID && h.GetState() == agentkit.HandoffAsked:
			out = append(out, fmt.Sprintf("Your party is asked: your agent takes your turns from round %d unless a member says no first.", h.GetRound()))
		case id == m.Self.ID && h.GetState() == agentkit.HandoffPending:
			out = append(out, fmt.Sprintf("Your party's setting approved it: your agent takes your turns from round %d.", h.GetRound()))
		case id == m.Self.ID && h.GetState() == agentkit.HandoffRefused:
			out = append(out, firstText(h.GetBy(), "A member")+" said no: you keep your turns.")
		}
	}
	return append(out, m.ReturnSummaryLines()...)
}

// describeDelegation is the log line of a handoff or a change of who drives a
// character, in the client's words where the server sent none.
func (m *Model) describeDelegation(e *pb.Event) (kind, text, reason string, ok bool) {
	switch b := e.GetBody().(type) {
	case *pb.Event_HandoffChanged:
		h := b.HandoffChanged
		me, name := h.GetActor() == m.Self.ID, m.label(h.GetActor())
		switch h.GetState() {
		case agentkit.HandoffAsked:
			if me {
				text = fmt.Sprintf("Your party is asked to let your agent take your turns from round %d.", h.GetRound())
			} else {
				text = fmt.Sprintf("%s from round %d (/handoff no %s refuses; saying nothing agrees).", firstText(h.GetAsk(), name+" wants to hand their turns to their agent"), h.GetRound(), name)
			}
		case agentkit.HandoffPending, agentkit.HandoffOn:
			text = fmt.Sprintf("%s's agent takes their turns from round %d.", name, h.GetRound())
			if me {
				text = fmt.Sprintf("Your agent takes your turns from round %d (/handoff off takes them back).", h.GetRound())
			}
		case agentkit.HandoffRefused:
			text = fmt.Sprintf("%s said no to %s's handoff.", firstText(h.GetBy(), "A member"), name)
			if me {
				text = firstText(h.GetBy(), "A member") + " said no: you keep your turns."
			}
		case agentkit.HandoffOff, agentkit.HandoffTakenBack:
			text = name + " has their turns back."
			if me {
				text = "You have your turns back."
			}
		default:
			return "", "", "", false
		}
		return "handoff_changed", text, h.GetState(), true
	case *pb.Event_ControlChanged:
		c := b.ControlChanged
		name, is := m.label(c.GetActor()), " is"
		if c.GetActor() == m.Self.ID {
			name, is = "You", " are"
		}
		if tag := m.ControlTag(c.GetControl()); tag != "" {
			return "control_changed", name + is + " now shown as " + tag + firstText(sentenceAfter(m.ControlSentence(c.GetControl())), "."), "", true
		}
		if c.GetActor() == m.Self.ID {
			return "control_changed", "You are playing yourself again.", "", true
		}
		return "control_changed", name + is + " played by a person again.", "", true
	}
	return "", "", "", false
}

// sentenceAfter is a sentence to follow a clause: ": " and the sentence, "" for none.
func sentenceAfter(s string) string {
	if s == "" {
		return ""
	}
	return ": " + s
}

// HandoffAsker is the character asking to hand its turns over that name names
// (its name in any case, or its id): what /handoff no NAME answers.
func (m *Model) HandoffAsker(name string) (string, bool) {
	for id, h := range m.Handoff.Last {
		if h.GetState() == agentkit.HandoffAsked && id != m.Self.ID && (id == name || Key(m.label(id)) == Key(name)) {
			return id, true
		}
	}
	return "", false
}
