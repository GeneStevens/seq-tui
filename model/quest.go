package model

import (
	"fmt"
	"strings"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Quest chains (D62, D68) and the walk a fight stops (D66). The chain the
// character is on is the snapshot's; the quest events say in words what changed
// and the fresh snapshot after each one carries the new step.

// walkWindowMs is how recently the character's own move must have been told for
// it to count as walking when no snapshot says where it is going: a walk tells
// a move every tick (100 ms), so one that ended earlier is not stopped by a fight.
const walkWindowMs = 250

// Quest is the quest chain the character is on, nil when it is on none.
func (m *Model) Quest() *pb.QuestInfo { return m.Self.Quest }

// QuestProgress says where the chain stands: "First Steps, step 2 of 4".
func QuestProgress(q *pb.QuestInfo) string {
	if q.GetSteps() > 0 {
		return fmt.Sprintf("%s, step %d of %d", q.GetName(), q.GetStep(), q.GetSteps())
	}
	return q.GetName()
}

func (m *Model) describeQuest(e *pb.Event) (kind, text, reason string, ok bool) {
	q, is := e.GetBody().(*pb.Event_Quest)
	if !is {
		return "", "", "", false
	}
	b := q.Quest
	name := b.GetName()
	if name == "" {
		name = b.GetQuest()
	}
	paid := ""
	if HasReward(b.GetReward()) {
		paid = " (paid " + m.RewardWords(b.GetReward()) + ")"
	}
	switch b.GetReason() {
	case "offered":
		return "quest", fmt.Sprintf("Quest chain offered: %s. First: %s It is optional; /dismiss gives it up for good.", name, b.GetText()), "", true
	case "step":
		return "quest", fmt.Sprintf("%s: step %d done%s. Next: %s", name, b.GetStep(), paid, b.GetText()), "", true
	case QuestDone:
		// The server's own line (Event.text) says it with the level reached; these
		// are the words for a server that predates it.
		return "quest", fmt.Sprintf("Quest complete: %s%s.", name, paid), QuestDone, true
	case QuestCreditAway:
		return "quest", questWords(b.GetText(), TextCreditAway), QuestCreditAway, true
	case QuestNotice:
		// The pack's words, shown as they stand; with none there is nothing to say.
		if t := questWords(e.GetText(), b.GetText()); t != "" {
			return "quest", t, QuestNotice, true
		}
		return "", "", "", false
	case "dismissed":
		return "quest", fmt.Sprintf("%s dismissed; it will not be offered again.", name), "", true
	}
	return "quest", fmt.Sprintf("%s: %s", name, b.GetReason()), b.GetReason(), true
}

// The quest news the sidebar keeps in view (D244.2, SEQ-470): a quest complete,
// and the two losses the server now tells in words.
const (
	QuestDone       = "done"        // a QuestEvent: the chain is finished
	QuestCreditAway = "credit_away" // a QuestEvent: a kill did not count, the character was AFK
	QuestOfferHeld  = "offer_held"  // a giver's last line: its next chain waits on one the character holds
	// QuestNotice is a QuestEvent: a line about a chain the character holds, in
	// the pack's words (SEQ-495, D251): a fight broke a timed watch step
	// (quest.watch_broken), which the objective hints then carry until the watch
	// runs again, or a contract was taken before the chain's board step
	// (quest.contract_later). It changes nothing in the chain.
	QuestNotice = "notice"
)

// The server's default words for the two losses (seq core.DefaultTexts); a pack
// may word them its own way, and the server's words are always the ones shown.
const (
	TextCreditAway = "You were away, so that one didn't count toward your quest."
	TextOfferHeld  = "You've your hands full. Come back when that business is done."
)

// QuestNote is one piece of quest news: Kind is QuestDone, QuestCreditAway,
// QuestNotice or QuestOfferHeld, Text the words to show, Who the giver that said
// it (offer held). Objective: the objective hints carry the notice's words (a
// broken watch), so the note goes when they stop carrying them.
type QuestNote struct {
	Kind      string
	Text      string
	Who       string
	Objective bool
}

// questWords is the server's words, else the default.
func questWords(server, fallback string) string {
	if server != "" {
		return server
	}
	return fallback
}

// applyQuestEvent keeps the quest news a QuestEvent brings: the finish, with the
// level reached when the server says it, and a kill credit lost while away. A
// step done or a chain dismissed moves on, and the news goes.
func (m *Model) applyQuestEvent(e *pb.Event) {
	b := e.GetQuest()
	switch b.GetReason() {
	case QuestDone:
		_, text, _, _ := m.describeQuest(e)
		m.QuestNote = &QuestNote{Kind: QuestDone, Text: questWords(e.GetText(), text)}
	case QuestCreditAway:
		m.QuestNote = &QuestNote{Kind: QuestCreditAway, Text: questWords(e.GetText(), questWords(b.GetText(), TextCreditAway))}
	case QuestNotice:
		if t := questWords(e.GetText(), b.GetText()); t != "" {
			m.QuestNote = &QuestNote{Kind: QuestNotice, Text: t}
			m.noteHintsForNotice()
		}
	case "step", "dismissed":
		m.QuestNote = nil
	}
}

// noteHintsForNotice keeps a notice in step with the objective hints, after the
// notice or the hints change: a notice the objective says (the server labels a
// broken watch's objective with the notice's words, without the full stop) is
// marked as carried by it, and one it carried goes once it no longer says it.
// A notice the objective never carried (a contract taken early) stays until the
// quest moves on.
func (m *Model) noteHintsForNotice() {
	n := m.QuestNote
	if n == nil || n.Kind != QuestNotice {
		return
	}
	o := m.Objective()
	if says := o.GetLabel() != "" && o.GetLabel() == strings.TrimSuffix(strings.TrimSpace(n.Text), "."); says {
		n.Objective = true
	} else if n.Objective {
		m.QuestNote = nil
	}
}

// BrokenWatch is the server's words for a watch step a fight broke, while the
// objective hints still carry them, "" otherwise.
func (m *Model) BrokenWatch() string {
	if n := m.QuestNote; n != nil && n.Kind == QuestNotice && n.Objective {
		return n.Text
	}
	return ""
}

// noteOfferHeld keeps a giver's "hands full" line (the pack's quest.offer_held):
// the last line of a talk in which a chain the NPC gives stands not yet for a
// chain the character holds unfinished, or a last line in the server's default words.
func (m *Model) noteOfferHeld(d *pb.Dialogue) {
	lines := d.GetLines()
	if d.GetActor() != m.Self.ID || len(lines) == 0 {
		return
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	held := last == TextOfferHeld
	if q := m.Quest(); q != nil && q.GetId() != "" {
		for _, o := range d.GetStanding() {
			if o.GetKind() == OfferQuest && o.GetStanding() == StandNotYet && o.GetReason() == "quest:"+q.GetId() {
				held = true
			}
		}
	}
	if held && last != "" {
		m.QuestNote = &QuestNote{Kind: QuestOfferHeld, Text: last, Who: m.NPCName(d.GetNpc())}
	}
}

// walking reports whether the character is on its way somewhere as far as the
// server has said: a snapshot's destination, or its own moves told lately.
func (m *Model) walking() bool {
	return m.Self.HasDestination || (m.lastSelfMoveMs > 0 && m.GameTimeMs-m.lastSelfMoveMs <= walkWindowMs)
}

// Walking says the character is on its way somewhere as far as the server has
// said (a destination, or its own moves told lately): Esc ends the walk.
func (m *Model) Walking() bool { return m.walking() }

// noteWalkStop logs that a fight stopped the character's walk (D66), after the
// line of the event that did it: the server cancels the order and says nothing
// else, so the log says it in plain words.
func (m *Model) noteWalkStop(e *pb.Event) {
	if !m.walking() {
		return
	}
	var why string
	switch b := e.GetBody().(type) {
	case *pb.Event_EncounterOpened:
		o := b.EncounterOpened
		if o.GetOwner() != m.Self.ID && m.Group[o.GetOwner()] == nil {
			return
		}
		why = m.label(o.GetMob()) + " attacked"
		if o.GetOwner() == m.Self.ID {
			why = "you are fighting " + m.label(o.GetMob())
		}
	case *pb.Event_AutoAttackChanged:
		a := b.AutoAttackChanged
		if a.GetActor() != m.Self.ID || !a.GetOn() {
			return
		}
		why = "you began attacking"
	case *pb.Event_AbilityUsed:
		a := b.AbilityUsed
		if a.GetActor() != m.Self.ID || !m.hostile(a.GetTarget()) {
			return
		}
		why = "you used an ability on " + m.label(a.GetTarget())
	default:
		return
	}
	m.Self.HasDestination, m.Self.Destination, m.lastSelfMoveMs = false, nil, 0
	m.addLog(LogEntry{Kind: "walk_stopped", GameTimeMs: e.GetGameTimeMs(), Seq: m.evSeq,
		Text: "Your walk stopped: " + why + "; a fight stops a walk. Move again to go on."})
}

func (m *Model) addLog(e LogEntry) {
	if m.repeatsRefusal(e) {
		return
	}
	m.Log = append(m.Log, e)
	m.trimLog()
}

// noteQuestAtLogin logs the chain a character comes into the world on: its first
// snapshot carries it with no event to say so (the offer was made before).
func (m *Model) noteQuestAtLogin(gameMs int64) {
	q := m.Self.Quest
	if q == nil {
		return
	}
	text := fmt.Sprintf("On the quest chain %s, step %d of %d: %s", q.GetName(), q.GetStep(), q.GetSteps(), q.GetText())
	if q.GetStep() <= 1 {
		text = fmt.Sprintf("Quest chain offered: %s. First: %s", q.GetName(), q.GetText())
	}
	m.addLog(LogEntry{Kind: "quest", GameTimeMs: gameMs, Text: text + " It is optional; /dismiss gives it up for good."})
}

// hostile reports whether id is a mob in view.
func (m *Model) hostile(id string) bool {
	e := m.Entities[id]
	return e != nil && e.GetKind() == pb.EntityKind_ENTITY_KIND_MOB
}

// Name is what an entity is called, by its id: its name if the model has seen
// it, else the id.
func (m *Model) Name(id string) string { return m.label(id) }

// HasReward reports whether a reward pays anything.
func HasReward(r *pb.RewardInfo) bool {
	return r.GetXp() > 0 || r.GetCrowns() > 0 || r.GetItem() != ""
}

// questLedger reports whether e is the reward the server records a quest change
// by: it carries nothing the quest event does not say in words.
func questLedger(e *pb.Event) bool {
	w, ok := e.GetBody().(*pb.Event_Reward)
	return ok && w.Reward.GetKind() == "quest"
}
