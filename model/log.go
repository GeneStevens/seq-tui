package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// CappedMark opens the part of an experience line that says the kill cap cut it
// (D86): "You gain 22 experience (capped: paid as a level 2 creature)".
const CappedMark = "(capped: paid as a level "

func itoa(n uint64) string { return strconv.FormatUint(n, 10) }

// LogEntry is one event in the log, with the reason the server gave for it
// (Pillar 8) kept as its own field.
type LogEntry struct {
	Seq        uint64 // the character's stream number; 0 for a space_changed
	GameTimeMs int64
	Kind       string // the event's kind, as the protocol names it
	Text       string // one readable line
	Reason     string // the server's reason, if the event carries one
	Actor      string // the entity id that acted (combat attacker, denied actor), if any
	Target     string // the entity id acted on, if any
	// Quiet marks routine lines (regeneration, movement, ticks, and the moments
	// the screen shows in their own place): the short view of the log hides them.
	Quiet bool
	// Capped marks an experience line the kill cap cut (D86): the server's text
	// ends in "(capped: paid as a level N creature)", and the screen mutes that
	// part, as information rather than a fault.
	Capped bool
	// Ord is the line's number in the order the log took it (LogOrd): a scrolled
	// back panel keeps its place by it as lines arrive and the oldest are cut.
	Ord uint64
	// At is the local wall-clock time the client received the line (D121), or, for
	// a line replayed at login, the time worked out from the game time (Approx).
	// The zero time says there is none.
	At     time.Time
	Approx bool
}

func (m *Model) logEvent(e *pb.Event) {
	m.mobNotes(e) // what a mob did, in words, ahead of the event's own line
	kind, text, reason := describe(e, m.label, m.abilityOf)
	mob := false // the line is the client's own: it says more than the server's words
	if k, t, r, ok := m.describeInstance(e); ok {
		kind, text, reason, mob = k, t, r, true // who played what in a round, who is in the party
	}
	if k, t, r, ok := describeCombat(e, m.label, m.abilityOf); ok {
		kind, text, reason = k, t, r
	}
	if k, t, r, ok := m.describeEconomy(e); ok {
		kind, text, reason = k, t, r
	}
	if k, t, r, ok := m.describeContracts(e); ok {
		kind, text, reason = k, t, r
		// A trouble's line names the trouble and until when it is on; the server's
		// text for it is only the trouble's words, which the line keeps.
		mob = mob || IsTroubleKind(e.GetWorldEvent().GetKind())
	}
	if k, t, r, ok := m.describeQuest(e); ok {
		kind, text, reason = k, t, r
	}
	if k, t, r, ok := m.describeGroup(e); ok {
		kind, text, reason, mob = k, t, r, true // the client's own words name the character
	}
	if k, t, r, ok := m.describeCompanion(e); ok {
		kind, text, reason = k, t, r
	}
	if k, t, r, ok := m.describeDelegation(e); ok {
		kind, text, reason = k, t, r
	}
	if k, t, r, ok := m.describeMobs(e); ok {
		kind, text, reason, mob = k, t, r, true
	}
	// The server's own words (D76) say what happened to this character with names
	// only; the lines above are the fallback for an event it left without, and
	// for what a mob did, which only the client works out (D70).
	if t := e.GetText(); t != "" && !mob {
		text = t
	}
	quiet := false
	switch b := e.GetBody().(type) {
	case *pb.Event_LootDropped:
		if d := b.LootDropped; e.GetText() != "" && d.GetItem() != "" {
			text += m.itemTag(d.GetItem()) // the tier and binding, which the server's words leave out
			if !d.GetCanLoot() {
				text += ": not yours to take"
			}
		}
	case *pb.Event_Combat:
		quiet = b.Combat.GetKind() == pb.CombatKind_COMBAT_KIND_HEAL && b.Combat.GetAttacker() == "" // regeneration
	case *pb.Event_CombatState:
		kind = "combat_state"
	case *pb.Event_AttackBegan:
		kind = "attack_began"
	case *pb.Event_PlaceChanged:
		kind, quiet = "place_changed", true
	case *pb.Event_InstanceCurrent:
		quiet = true // the answer to a dry run: the menu shows it
	case *pb.Event_ObjectiveHints:
		kind, quiet = "objective_hints", true
	case *pb.Event_LevelUp:
		kind = "level_up"
	case *pb.Event_Rekindle:
		kind = "rekindle" // the server's line; the offer itself is on the Rekindling screen
		if t := b.Rekindle.GetText(); t != "" && e.GetText() == "" {
			text = t // the line the event carries, when the event itself has none
		}
	case *pb.Event_Directions:
		kind, quiet = "directions", true // the Directions screen shows the list
	case *pb.Event_DestinationEnded:
		kind = "destination_ended" // the server's line: reached, cleared or lost (D203)
		if t := b.DestinationEnded.GetText(); t != "" && e.GetText() == "" {
			text = t
		}
	case *pb.Event_ControlChanged:
		quiet = b.ControlChanged.GetActor() != m.Self.ID // the tag beside the name says it; the log tells the character's own
	case *pb.Event_AfkChanged:
		quiet = e.GetText() == "" // the server's two lines are told to the character itself; another's change is noise in the short log
	case *pb.Event_HandIn:
		kind, quiet = "hand_in", true // the board panel shows it, and the hand-in's reward line is in the log
	}
	if kind == "npc_appeared" || kind == "npc_left" {
		quiet = true // guards and townsfolk coming and going: the short log keeps the mobs
	}
	if (kind == "unknown" && e.GetText() == "") || kind == "entity_moved" || kind == "rules_tick" || kind == "resource_changed" {
		quiet = true
	}
	var actor, target string
	switch b := e.GetBody().(type) {
	case *pb.Event_Combat:
		actor, target = b.Combat.GetAttacker(), b.Combat.GetTarget()
	case *pb.Event_Denied:
		actor, target = b.Denied.GetActor(), b.Denied.GetTarget()
	case *pb.Event_AbilityUsed:
		actor, target = b.AbilityUsed.GetActor(), b.AbilityUsed.GetTarget()
	case *pb.Event_CastCancelled:
		actor, target = b.CastCancelled.GetActor(), b.CastCancelled.GetTarget()
	case *pb.Event_CastInterrupted:
		actor, target = b.CastInterrupted.GetActor(), b.CastInterrupted.GetTarget()
	}
	if w := e.GetReward(); w != nil && (w.GetKind() == "loot" || w.GetKind() == "crowns") {
		name := m.ItemName(w.GetItem())
		if m.mergeLoot(e, name) {
			return // one line lists everything a loot-all took (D78)
		}
	}
	capped := false
	if w := e.GetReward(); w != nil && w.GetKind() == "xp" && w.GetPaidAsLevel() > 0 {
		capped = true
		if !strings.Contains(text, CappedMark) {
			text += fmt.Sprintf(" %s%d creature)", CappedMark, w.GetPaidAsLevel()) // the server's words are missing
		}
	}
	m.addLog(LogEntry{Seq: m.evSeq, GameTimeMs: e.GetGameTimeMs(), Kind: kind, Text: text, Reason: reason, Actor: actor, Target: target, Quiet: quiet, Capped: capped})
}

// label is what an entity is called in the log: its name if the model has seen
// it (even if it has since left view), else its id.
func (m *Model) label(id string) string {
	if n := m.names[id]; n != "" {
		return n
	}
	return id
}

func describe(e *pb.Event, label, ability func(string) string) (kind, text, reason string) {
	switch b := e.GetBody().(type) {
	case *pb.Event_EntityAppeared:
		en := b.EntityAppeared.GetEntity()
		return "entity_appeared", fmt.Sprintf("%s appeared", en.GetName()), ""
	case *pb.Event_EntityMoved:
		return "entity_moved", fmt.Sprintf("%s moved to (%d, %d)", label(b.EntityMoved.GetId()), b.EntityMoved.GetPos().GetX(), b.EntityMoved.GetPos().GetY()), ""
	case *pb.Event_EntityLeft:
		return "entity_left", label(b.EntityLeft.GetId()) + " left view", ""
	case *pb.Event_Combat:
		c := b.Combat
		switch c.GetKind() {
		case pb.CombatKind_COMBAT_KIND_HIT:
			// A critical hit says so in the server's own word, at the end of the same line (SEQ-439).
			crit := ""
			if c.GetCritical() {
				crit = " (critical)"
			}
			if c.GetAbility() != "" {
				return "combat_hit", fmt.Sprintf("%s's %s hit %s for %d%s", label(c.GetAttacker()), ability(c.GetAbility()), label(c.GetTarget()), c.GetAmount(), crit), ""
			}
			return "combat_hit", fmt.Sprintf("%s hit %s for %d%s", label(c.GetAttacker()), label(c.GetTarget()), c.GetAmount(), crit), ""
		case pb.CombatKind_COMBAT_KIND_MISS:
			return "combat_miss", fmt.Sprintf("%s missed %s", label(c.GetAttacker()), label(c.GetTarget())), ""
		case pb.CombatKind_COMBAT_KIND_DEATH:
			return "combat_death", fmt.Sprintf("%s killed %s", label(c.GetAttacker()), label(c.GetTarget())), ""
		case pb.CombatKind_COMBAT_KIND_HEAL:
			if c.GetAbility() != "" {
				return "combat_heal", fmt.Sprintf("%s's %s healed %s for %d", label(c.GetAttacker()), ability(c.GetAbility()), label(c.GetTarget()), c.GetAmount()), ""
			}
			return "combat_heal", fmt.Sprintf("%s healed %d", label(c.GetTarget()), c.GetAmount()), ""
		case pb.CombatKind_COMBAT_KIND_ABSORB:
			return "combat_absorb", fmt.Sprintf("a shield on %s took %d", label(c.GetTarget()), c.GetAmount()), ""
		}
		return "combat", "combat", ""
	case *pb.Event_EncounterOpened:
		o := b.EncounterOpened
		return "encounter_opened", fmt.Sprintf("%s began fighting %s", label(o.GetOwner()), label(o.GetMob())), ""
	case *pb.Event_EncounterClosed:
		o := b.EncounterClosed
		return "encounter_closed", fmt.Sprintf("the fight with %s is over: %s", label(o.GetMob()), reasonWords(o.GetReason())), o.GetReason()
	case *pb.Event_Denied:
		d := b.Denied
		return "denied", fmt.Sprintf("%s was refused %s on %s: %s", label(d.GetActor()), d.GetIntent(), label(d.GetTarget()), reasonWords(d.GetReason())), d.GetReason()
	case *pb.Event_Reward:
		w := b.Reward
		if w.GetKind() == "loot" {
			return "reward", fmt.Sprintf("%s received %s", label(w.GetRecipient()), w.GetItem()), ""
		}
		text = fmt.Sprintf("%s received %d %s from %s", label(w.GetRecipient()), w.GetAmount(), w.GetKind(), label(w.GetSource()))
		if w.GetLevel() > 0 {
			text += fmt.Sprintf(" and reached level %d", w.GetLevel())
		}
		return "reward", text, ""
	case *pb.Event_RulesTick:
		return "rules_tick", "rules tick", ""
	case *pb.Event_SpaceChanged:
		return "space_changed", "entered " + b.SpaceChanged.GetSpace(), ""
	case *pb.Event_TargetChanged:
		t := b.TargetChanged
		if t.GetTarget() == "" {
			return "target_changed", label(t.GetActor()) + " cleared the target", ""
		}
		return "target_changed", fmt.Sprintf("%s targeted %s", label(t.GetActor()), label(t.GetTarget())), ""
	case *pb.Event_TargetCleared:
		t := b.TargetCleared
		return "target_cleared", fmt.Sprintf("%s's target %s cleared: %s", label(t.GetActor()), label(t.GetTarget()), t.GetReason()), t.GetReason()
	case *pb.Event_AutoAttackChanged:
		a := b.AutoAttackChanged
		if a.GetOn() {
			return "auto_attack_changed", fmt.Sprintf("%s began attacking %s", label(a.GetActor()), label(a.GetTarget())), ""
		}
		return "auto_attack_changed", label(a.GetActor()) + " stopped attacking", ""
	case *pb.Event_AfkChanged:
		if b.AfkChanged.GetOn() {
			return "afk_changed", label(b.AfkChanged.GetActor()) + " is AFK", ""
		}
		return "afk_changed", label(b.AfkChanged.GetActor()) + " is no longer AFK", ""
	case *pb.Event_AutoRetaliateChanged:
		if b.AutoRetaliateChanged.GetOn() {
			return "auto_retaliate_changed", "Auto-retaliate on: you fight back when attacked", ""
		}
		return "auto_retaliate_changed", "Auto-retaliate off: you will not fight back on your own", ""
	case *pb.Event_ShowHeadgearChanged:
		if b.ShowHeadgearChanged.GetOn() {
			return "show_headgear_changed", "Headgear shown: others see what is on your head", ""
		}
		return "show_headgear_changed", "Headgear hidden: others no longer see what is on your head (it still counts)", ""
	case *pb.Event_LootDropped:
		d := b.LootDropped
		return "loot_dropped", fmt.Sprintf("%s dropped %s", label(d.GetMob()), d.GetItem()), ""
	case *pb.Event_LootGone:
		g := b.LootGone
		return "loot_gone", fmt.Sprintf("a drop is gone: %s", reasonWords(g.GetReason())), g.GetReason()
	case *pb.Event_Released:
		r := b.Released
		return "released", fmt.Sprintf("%s released; respawns in %d s", label(r.GetActor()), (r.GetRespawnInMs()+999)/1000), ""
	case *pb.Event_Respawned:
		r := b.Respawned
		return "respawned", fmt.Sprintf("%s respawned at (%d, %d) with %d hp", label(r.GetActor()), r.GetPos().GetX(), r.GetPos().GetY(), r.GetHp()), ""
	case *pb.Event_Traveled:
		t := b.Traveled
		if t.GetPlace() != "" {
			return "traveled", fmt.Sprintf("%s travelled to %s", label(t.GetActor()), t.GetPlace()), ""
		}
		return "traveled", label(t.GetActor()) + " travelled", ""
	case *pb.Event_MobReset:
		return "mob_reset", fmt.Sprintf("%s reset to %d hp", label(b.MobReset.GetId()), b.MobReset.GetHp()), ""
	}
	return "unknown", "an event this client does not know", "" // additive protocol: ignore what we do not know
}

// reasonWords is a reason code in plain words, else the code.
func reasonWords(code string) string {
	if w, ok := reasons[code]; ok {
		return w
	}
	return code
}

// Hidden says the line is routine and the Events panel leaves it out unless
// verbose is on.
func (e LogEntry) Hidden() bool {
	return e.Quiet || e.Kind == "entity_moved" || e.Kind == "rules_tick" || e.Kind == "resource_changed" || e.Kind == "unknown"
}

// trimLog bounds the log: the panel shows at most logCap lines and the routine
// ones at most logCap more, each oldest first. They are counted apart so a
// flood of routine lines (movement, regeneration, ticks) can never push out the
// lines that matter, a death say, however long the player waits. The order,
// which is the time, is kept, so verbose mode reads both merged.
//
// The bound is applied in batches: the log may grow to logSlack times the cap
// before one in-place pass cuts each kind back to logCap, so a steady stream of
// lines allocates nothing and copies nothing between passes (a pass is
// amortised over the logCap lines it takes to come round again). Between passes
// the log holds between logCap and logSlack*logCap lines of a kind; the screen
// shows the newest ones either way.
func (m *Model) trimLog() {
	for i := m.logLen; i < len(m.Log); i++ {
		m.LogOrd++
		m.Log[i].Ord = m.LogOrd
		if m.Log[i].At.IsZero() {
			m.Log[i].At, m.Log[i].Approx = m.localAt(m.Log[i].GameTimeMs)
		}
		if !m.Log[i].Hidden() {
			m.LogN++
		}
	}
	m.logLen = len(m.Log)
	defer func() { m.logLen = len(m.Log) }()
	if len(m.Log) < logSlack*m.logCap {
		return
	}
	quiet := 0
	for i := range m.Log {
		if m.Log[i].Hidden() {
			quiet++
		}
	}
	shown := len(m.Log) - quiet
	dropQuiet, dropShown := max(quiet-m.logCap, 0), max(shown-m.logCap, 0)
	if dropQuiet == 0 && dropShown == 0 {
		return
	}
	out := m.Log[:0]
	for _, e := range m.Log {
		switch {
		case e.Hidden() && dropQuiet > 0:
			dropQuiet--
		case !e.Hidden() && dropShown > 0:
			dropShown--
		default:
			out = append(out, e)
		}
	}
	clear(m.Log[len(out):]) // the cut tail must not keep its strings alive
	m.Log = out
}

// logSlack is how many caps' worth of lines the log may hold before a pass.
const logSlack = 3

// capTail keeps the newest n elements of s, in place.
func capTail[T any](s []T, n int) []T {
	if over := len(s) - n; over > 0 {
		s = append(s[:0], s[over:]...)
		clear(s[n:cap(s)][:over])
	}
	return s
}

// Notice puts a one-line message of the client's own in the log (a recording
// that stopped, say). Call it with the model locked.
func (m *Model) Notice(text string) {
	m.addLog(LogEntry{GameTimeMs: m.GameTimeMs, Kind: "notice", Text: text})
}
