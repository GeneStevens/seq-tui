package model

import (
	"fmt"
	"strings"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// reasons are the server's reason codes in plain words. A code not listed is
// shown as it is: the server owns the vocabulary and may add to it.
var reasons = map[string]string{
	// instances and doors
	"no_such_preset":         "the zone offers no instance by that name",
	"party_too_large":        "your group is larger than this instance allows",
	"turn_based_unavailable": "turn-based instances are not available on this server",
	"not_world_zone":         "an instance can only be opened from a world zone, not from inside another instance",
	"dead":                   "you are dead",
	"instance_exists":        "your group already has an instance open",
	"no_copy_charge":         "you have no charge for an instance of your own",
	"instance_unavailable":   "the server could not make the instance just now",
	"not_in_party":           "that instance belongs to another group",
	"party_full":             "the instance is full",
	"no_instance":            "no instance is open at this entrance; open one first (I)",
	"instance_closing":       "the instance is closing",
	"not_in_instance":        "you hold no place in an instance",
	"not_leader":             "only your group's leader can close the instance",
	"no_such_door":           "there is no such door here",
	"out_of_reach":           "you are too far from the door; walk to it first",
	"door_unavailable":       "the door leads nowhere right now",
	"space_unavailable":      "the place behind the door is not available right now",
	"ferry_down":             "the ferry can't cross right now",
	// turn-based play
	"plan_required":      "this instance is turn-based: build a plan and submit it with Enter",
	"round_closed":       "that round has already run; plan for the next round",
	"not_turn_based":     "this is not a turn-based place; plans are for turn-based instances",
	"bad_plan":           "the server refused the plan as malformed",
	"stand_in_forbidden": "only your own agent may send a stand-in plan",
	"plan_replaced":      "a later plan replaced this one",
	// abilities, slots and casting
	"bad_slot":          "there is no such slot; slots are 1 to 8",
	"empty_slot":        "that slot holds no ability; B sets the slots",
	"unknown_ability":   "you do not know that ability",
	"in_combat":         "slots can only be set out of combat",
	"stunned":           "you are stunned",
	"casting":           "you are already casting",
	"global_cooldown":   "the global cooldown is still running",
	"on_cooldown":       "that ability is still on cooldown",
	"no_mana":           "not enough mana",
	"unknown_target":    "that target is not in view",
	"not_hostile":       "that ability needs an enemy",
	"not_ally":          "that ability needs a friendly target",
	"no_line_of_sight":  "something is in the way",
	"requirement":       "the ability's requirement is not met (behind the target, hidden, or out of combat)",
	"evading":           "the mob is resetting",
	"admission_refused": "the fight cannot take another character",
	// character creation
	"bad_name":            "a name is 3 to 16 letters",
	"name_taken":          "someone already has that name",
	"unknown_class":       "there is no such class",
	"unknown_style":       "this server does not offer that hair style",
	"unknown_colour":      "this server does not offer that hair colour",
	"too_many_characters": "an account has at most 8 characters",
	// items, NPCs and trade (SEQ-040)
	"inventory_full":   "your inventory is full",
	"bank_full":        "the bank is full",
	"no_such_item":     "you do not have that item",
	"no_such_npc":      "there is no such trader here",
	"not_for_sale":     "that is not for sale here",
	"cannot_afford":    "you cannot afford that",
	"no_value":         "that item has no value to a vendor",
	"not_your_class":   "that trainer teaches another class",
	"nothing_to_teach": "there is nothing more to learn here",
	"level_too_low":    "you are not high enough level for that",
	"already_known":    "you already know that",
	"already_bound":    "your bind point is already there",
	"bound":            "that item is bound and cannot be traded",
	"no_trade":         "you have no trade window open",
	"under_attack":     "a mob is attacking you",
	"in_trade":         "finish or cancel your trade first",
	"not_in_trade":     "that character is not in a trade with you",
	"trade_full":       "the trade window cannot hold more",
	"trade_self":       "you cannot trade with yourself",
	"not_equippable":   "that cannot be worn",
	"nothing_worn":     "nothing is worn there",
	"rooted":           "you are rooted",
	"unavailable":      "that is not available right now",
	// contracts and talk (SEQ-044)
	"contract_held":     "you already hold that contract, or turned it in since the board changed",
	"contract_limit":    "you hold as many contracts as you can; give one up first",
	"no_such_contract":  "that contract is not on offer, or you do not hold it",
	"contract_not_done": "that contract is not finished yet",
	// the rest
	"encounter_owned":  "that mob is in someone else's fight",
	"out_of_range":     "the target is out of range",
	"no_target":        "you have no target",
	"target_dead":      "the target is dead",
	"not_dead":         "you are not dead",
	"already_released": "you have already released",
	"not_participant":  "that drop belongs to a fight you were not in",
	"already_looted":   "that drop was already taken",
	"rate_limited":     "too many commands too fast",
	"character_in_use": "that character is already in play on another connection",
	// the group rules (D79)
	"encounter_open": "an encounter is under way: a replacement can join between encounters",
	"slot_account":   "a second character of an account already in cannot take that slot",
	"no_slot":        "every slot is held: a replacement never adds one",
	// the Rekindling (D234): the server's own words come with a refusal; these
	// are only for one that came with none
	"no_rekindling": "nobody here can Rekindle you",
	"not_eligible":  "you cannot Rekindle yet: reach the level cap and defeat the gate's foe first",
	"in_instance":   "you cannot Rekindle on an expedition",
	"no_preview":    "ask about Rekindling first, then confirm",
	"stale_token":   "that Rekindling offer has lapsed: ask again",
	"bank_locked":   "your bank is locked since you Rekindled: you can deposit, but not withdraw",
	// delegation (D245; seq-design doc 39 §4, §6): the server sends these with no words
	"handoff_human_only": "only you, not your agent, can hand your turns over",
	"stand_ins_never":    "your party's leader has ruled out handing turns to an agent",
	"no_handoff_ask":     "nobody is asking to hand their turns over",
	"offline_kind":       "that is not a kind of assignment: hunt, trade, gather or errand",
	"offline_hours":      "an assignment is 1 to 12 hours",
	"offline_danger":     "the danger is cautious, steady or bold",
	"offline_stop":       "the level to stop at must be above your own",
	"offline_target":     "you hold no open gather contract, or finished no errand by hand, of that id",
	"offline_area":       "that area is not the contract's, or not an area of this world",
	"offline_no_rate":    "there is nothing in your level band to do there",
	"offline_where":      "an assignment is set in a town or at your bind point",
	"offline_open":       "this character is on an assignment already",
	"offline_in_world":   "that character is in the world: set its assignment from its own client",
	"account_limit":      "two characters of your account are in the world or at work already",
}

// Words is the reason code in plain words followed by the code itself, as
// "words (code)"; a code with no words is returned as it is.
func Words(code string) string {
	w, ok := reasons[code]
	if !ok {
		return code
	}
	return fmt.Sprintf("%s (%s)", w, code)
}

// endedWords says what each way an instance ends means.
func endedWords(reason string) string {
	switch reason {
	case "cleared":
		return "cleared: every mob dead and the loot taken"
	case "abandoned":
		return "abandoned: nobody was inside for too long"
	case "expired":
		return "expired: it outlived its time limit"
	case "closed":
		return "closed: its leader closed it"
	}
	return reason
}

// describeInstance is the log line of an instance or round event.
func (m *Model) describeInstance(e *pb.Event) (kind, text, reason string, ok bool) {
	switch b := e.GetBody().(type) {
	case *pb.Event_InstanceOpened:
		o := b.InstanceOpened
		name := o.GetPreset()
		door := ""
		if p := m.Preset(o.GetPreset()); p != nil {
			name, door = p.GetName(), p.GetEntrance()
		}
		text = fmt.Sprintf("instance opened: %s (up to %d in it)", name, o.GetPartyCap())
		if m.InParty() {
			text = fmt.Sprintf("instance opened for your party: %s (up to %d in it)", name, o.GetPartyCap())
		}
		if door != "" {
			text += "; enter at " + door + " with E"
		}
		return "instance_opened", text, "", true
	case *pb.Event_InstanceOpenFailed:
		o := b.InstanceOpenFailed
		text = "instance not opened: " + Words(o.GetReason())
		if o.GetInstance() != "" {
			text += ", " + o.GetInstance()
		}
		return "instance_open_failed", text, o.GetReason(), true
	case *pb.Event_InstanceEnded:
		o := b.InstanceEnded
		return "instance_ended", "instance ended, " + endedWords(o.GetReason()), o.GetReason(), true
	case *pb.Event_InstanceClosing:
		return "instance_closing", closeLine(b.InstanceClosing), "", true
	case *pb.Event_InstanceCurrent:
		return "instance_current", "", "", true
	case *pb.Event_RoundStarted:
		o := b.RoundStarted
		who := "none yet"
		if len(o.GetSubmitted()) > 0 {
			who = m.nameList(o.GetSubmitted())
		}
		in := fmt.Sprintf("plans in: %s", who)
		if n := o.GetParticipants(); n > 0 {
			in = fmt.Sprintf("%d of %d submitted: %s", len(o.GetSubmitted()), n, who)
		}
		return "round_started", fmt.Sprintf("round %d is open: game time waits for plans (%s)", o.GetRound(), in), "", true
	case *pb.Event_RoundResolved:
		o := b.RoundResolved
		by := map[string]string{"all_submitted": "everyone had a plan", "deadline": "the deadline passed", "instance_ended": "the instance ended"}[o.GetReason()]
		if by == "" {
			by = o.GetReason()
		}
		if n := o.GetParticipants(); n > 0 {
			by = fmt.Sprintf("%s; %d of %d submitted", by, len(o.GetSubmitted()), n)
		}
		return "round_resolved", fmt.Sprintf("round %d ran (%s): %s", o.GetRound(), by, m.playsWords(o)), o.GetReason(), true
	}
	return "", "", "", false
}

func (m *Model) nameList(ids []string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = m.label(id)
		if id == m.Self.ID {
			out[i] = "you"
		}
	}
	return strings.Join(out, ", ")
}

// playsWords says exactly what each character played in a round (D49): its own
// plan, its agent's stand-in, or the safe default (stop, defend, start nothing).
func (m *Model) playsWords(o *pb.RoundResolved) string {
	if len(o.GetPlays()) == 0 { // a server that does not say (before D49): what the submitted list implies
		for _, id := range o.GetSubmitted() {
			if id == m.Self.ID {
				return "you played your own plan"
			}
		}
		return "you had no plan of your own: a stand-in or the safe default ran"
	}
	out := make([]string, len(o.GetPlays()))
	for i, p := range o.GetPlays() {
		who, poss := m.label(p.GetCharacter()), "its"
		if p.GetCharacter() == m.Self.ID {
			who, poss = "you", "your"
		}
		switch p.GetSource() {
		case "own_plan":
			out[i] = fmt.Sprintf("%s played %s own plan", who, poss)
		case "stand_in":
			out[i] = fmt.Sprintf("%s played a stand-in plan", who)
		case "safe_default":
			out[i] = fmt.Sprintf("%s played the safe default (stop, defend, start nothing)", who)
		default:
			out[i] = fmt.Sprintf("%s played %s", who, p.GetSource())
		}
	}
	return strings.Join(out, "; ")
}

// closeLine is the log line of an instance its leader closed.
func closeLine(o *pb.InstanceClosing) string {
	name := o.GetName()
	if name == "" {
		name = "The instance"
	}
	return fmt.Sprintf("%s closes in %d s: everyone inside is taken to the entrance", name, o.GetSeconds())
}
