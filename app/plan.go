// Package app is the Bubble Tea program: it turns keys into the client's
// commands and the model into the screen. It holds no game rule; where a key
// needs a choice (the next target, the nearest drop) it only picks among
// things the model shows, and the server decides whether the intent is allowed.
package app

import (
	"fmt"
	"sort"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	"github.com/GeneStevens/seq/agentkit"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// StepMm is how far one press of a move key aims: the destination sent is this
// far from where the character stands.
const StepMm = 3000

// Kind says what a key does.
type Kind int

const (
	None Kind = iota
	Move
	Target // set the target to ID ("" clears it)
	Attack // turn auto-attack On
	Loot
	UseDoor
	Release
	Logout
	Quit
	ToggleHelp
	ToggleVerbose
	Stop       // a plan step: stop where you are
	OpenMenu   // the instance menu
	PlanAdd    // add Step to the plan
	PlanUndo   // remove the last step
	PlanClear  // remove every step
	PlanSubmit // send the plan
	OpenInstance
	AskReplace    // ask what opening the preset ID (Note "open") would replace; Count numbers the ask
	AskCharges    // ask the account's charges for an instance of its own (a dry run; the menu shows them)
	LeaveInstance // give up the place in the instance
	CloseInstance // close the instance for everyone (leader)
	UseAbility    // use the ability in Slot (1 to 8); ID is a target, "" the current one
	SetSlot       // put the ability ID in Slot ("" empties it)
	OpenSlots     // the slot screen
	CreateCharacter
	PickCharacter // choose the character ID on the picker
	ChangeBody    // the owner's one free change of the character ID to Body
	OpenInventory // the inventory and gear screen
	OpenTraders   // the screen for the traders in view
	OpenTrade     // the trade window
	Equip         // wear the item ID
	Unequip       // take off the gear slot Gear
	Buy           // buy Count of the item ID from the trader NPC
	Sell          // sell the item ID to the trader NPC
	Train         // learn the ability ID from the trader NPC
	Bind          // set the bind point at the trader NPC
	BankDeposit   // bank the item ID at the trader NPC
	BankWithdraw  // take the item ID out of the bank at the trader NPC
	TradeOpen     // ask the character ID for a trade, or agree to its ask
	TradeAdd      // put the item ID in the offer
	TradeCrowns   // offer Amount crowns in all
	TradeRemove   // take the item ID back out of the offer
	TradeConfirm
	TradeCancel
	Talk            // talk to the NPC NPC
	OpenTradersAt   // the traders' window of the NPC NPC
	OpenBoard       // the contract board of the NPC NPC (Count 1: on the held contracts)
	OpenContracts   // the Contracts screen
	OpenOverview    // the whole-zone map
	OpenDale        // the large map's page of the whole dale (Shift+M), asked for the first time
	AskDale         // ask the server for the whole dale
	ContractAccept  // take the contract ID from the board NPC
	ContractTurnIn  // hand the contract ID in at the board NPC
	ContractAbandon // give the contract ID up
	OpenRole        // the screen for choosing the recruit's role at the quest giver NPC
	CompanionSummon
	CompanionDismiss
	CompanionStance  // set the companion's stance to ID
	CompanionRole    // the quest giver NPC makes the recruit's role ID
	CompanionOrder   // order the companion: ID is "attack" (Target), "move" (X, Y), "stop" or "clear"
	HelperNext       // the companion keys talk to the other helper
	DuoSummon        // bring the second character into play
	DuoDismiss       // log the second character out
	DuoStance        // set the second character's stance to ID
	DuoOrder         // order the second character, as CompanionOrder
	Focus            // switch the keys and the screen between the two characters (D56)
	OpenLine         // the command line for chat and the social commands
	OpenSessions     // the sessions view (D64)
	SessionsDo       // a request of the sessions view: ID is the verb, Note the session
	SocialDo         // a request about playing together: ID is the verb, Note its argument
	OpenQuest        // the quest chain screen (D62)
	QuestDismiss     // give the quest chain up for good
	SellJunk         // sell every junk item to the trader NPC (D78)
	ZoomMap          // zoom the map by Count steps (D77)
	ToggleLabels     // label everything on the map, in place of holding Alt (D77)
	CloseCard        // close the info card
	Look             // open the look card of figure ID: what it wears and holds (D197.10)
	SelectSide       // pick the sidebar tab Count (D78)
	ScrollSide       // scroll the sidebar by Count rows
	ScrollLog        // scroll the bottom panel back by Count rows (negative: forward); Note "pgup", "pgdown", "home" or "end" for a page, the oldest line and live
	MoveCursor       // move the large map's cursor a cell: Note is the key
	AutoRetaliate    // turn auto-retaliate On (D85)
	WalkKey          // a movement key went down: Note is the key (hold-to-walk)
	ToggleDrawer     // lift the chat over the map, or drop it (D101)
	PanelTab         // the bottom panel's next (Count 1) or previous (-1) tab
	SelectPanel      // the bottom panel's tab Count
	ReplyLine        // open the command line to answer the last tell
	OpenPerson       // open the card of the character Note (a click or Enter on a name in the chat)
	NameStep         // select the next (Count 1) or previous (-1) name in the chat; Count 0 leaves the selection
	PersonDo         // carry out action Count of the open character card
	PersonClose      // close the character card
	Approach         // walk up to the thing ID (a PickKind in Count) at X, Y, and act on it (D109)
	WalkTo           // walk to the thing last clicked, the target or the spot last clicked (D109)
	UseItem          // use the consumable ID (D115)
	BankExpand       // buy tier Count of bank slots at the banker NPC
	Travel           // buy passage on route ID at the ferry NPC
	OpenDirections   // open the guard NPC's list of directions, and ask for it (D203)
	ChooseDirection  // choose the entry ID of the list the guard NPC gave: it becomes the destination (Note is its name)
	SetDestination   // mark the spot X, Y of this zone as the destination
	ClearDestination // clear the destination
	ShowItems        // show the details of an item linked in the chat or in what a person said (D206)
	LinkItem         // link the item ID (named Note) into the chat line, opening it if it is shut (D206)
	ChangeHair       // the owner's free change of the hair of the character ID to HairStyle and HairColour (SW-056)
	DiscardItem      // throw away Count of the bag item ID (named Note), asked and answered yes (D284.5)
)

// Action is a key's meaning, with the choice it needs already made.
type Action struct {
	Kind Kind
	X, Y int64  // Move: the destination
	ID   string // Target, Loot, UseDoor: what it names
	// Target is the mob an order to attack names.
	Target string
	On     bool   // Attack, AutoRetaliate
	Slot   int    // UseAbility, SetSlot: 1 to 8
	NPC    string // Buy, Sell, Train, Bind, BankDeposit, BankWithdraw: the trader
	Gear   string // Unequip: the gear slot
	Body   string // CreateCharacter, ChangeBody: "female" or "male", "" for none
	// HairStyle and HairColour are the server's ids, "" for the default:
	// CreateCharacter, ChangeHair.
	HairStyle, HairColour string
	// Count is how many Buy buys; Amount is the crowns of TradeCrowns.
	Count  int
	Amount int64
	Note   string // None: why nothing happens, for the status line
	// Hint is what a Talk adds to its good answer: the reason, in words, a quest
	// the NPC holds is not yet on offer (D236).
	Hint string
	Step *Action // PlanAdd: the step to add

	// PlanSubmit: the plan as the toolkit takes it, and the round and edit it
	// is a copy of.
	Steps []agentkit.Step
	Round uint64
	Ver   int
	// For is the character the action is for when it is not the player's own (D56).
	For string
	// Quiet: a good answer is not put on the status line (an approach's steps).
	Quiet bool
	// Links are the items a chat line holds (D206): SocialDo "line" sends their ids.
	Links []screen.LineLink
}

// Plan decides what a key does against the model. It is pure.
func Plan(key string, m *model.Model) Action {
	sp := m.Self.Pos
	switch key {
	case "up", "w":
		return Action{Kind: Move, X: sp.GetX(), Y: sp.GetY() + StepMm}
	case "down", "s":
		return Action{Kind: Move, X: sp.GetX(), Y: sp.GetY() - StepMm}
	case "left", "a":
		return Action{Kind: Move, X: sp.GetX() - StepMm, Y: sp.GetY()}
	case "right", "d":
		return Action{Kind: Move, X: sp.GetX() + StepMm, Y: sp.GetY()}
	case "tab":
		if id := nextTarget(m); id != "" {
			return Action{Kind: Target, ID: id}
		}
		return Action{Note: "no target in view"}
	case "esc":
		if m.Walking() {
			return Action{Kind: Stop} // a click-walk (D77) is ended by Esc
		}
		if m.Self.Target != "" {
			return Action{Kind: Target}
		}
	case "f", "space", " ":
		return Action{Kind: Attack, On: !m.Self.AutoAttack}
	case "ctrl+r":
		return Action{Kind: AutoRetaliate, On: !m.Self.AutoRetaliate}
	case "l":
		return lootAllAction(m)
	case "L":
		return lookAction(m, nil)
	case "e", "enter":
		if id := nearestDoor(m); id != "" {
			return Action{Kind: UseDoor, ID: id}
		}
		return Action{Note: "no door on this map"}
	case "r":
		return releaseOrReply(m)
	case "g":
		return talkAction(m)
	case "k":
		return Action{Kind: OpenContracts}
	case "m":
		return Action{Kind: OpenOverview}
	case "M":
		return Action{Kind: OpenDale}
	case "W":
		return Action{Kind: WalkTo}
	case "H":
		return healAction(m)
	}
	if n := playSlotKey(m, key); n > 0 {
		return Action{Kind: UseAbility, Slot: n, Note: slotLabel(m, n)}
	}
	if n := partyKey(key); n >= 0 {
		return targetPartyAction(m, n)
	}
	return common(key)
}

// common are the keys that mean the same in real time and in a plan.
func common(key string) Action {
	switch key {
	case "o":
		return Action{Kind: Logout}
	case "q", "ctrl+c":
		return Action{Kind: Quit}
	case "?":
		return Action{Kind: ToggleHelp}
	case "ctrl+k":
		return Action{Kind: OpenQuest}
	case "v":
		return Action{Kind: ToggleVerbose}
	case "pgup", "pgdown", "home", "end":
		return Action{Kind: ScrollLog, Note: key} // the bottom panel's scrollback
	case "+", "=":
		return Action{Kind: ZoomMap, Count: 1}
	case "-", "_":
		return Action{Kind: ZoomMap, Count: -1}
	case "ctrl+a":
		return Action{Kind: ToggleLabels}
	case "i":
		return Action{Kind: OpenMenu}
	case "b":
		return Action{Kind: OpenSlots}
	case "c":
		return Action{Kind: OpenInventory}
	case "n":
		return Action{Kind: OpenTraders}
	case "t":
		return Action{Kind: OpenTrade}
	case "/":
		return Action{Kind: OpenLine}
	case "C":
		return Action{Kind: ToggleDrawer}
	case "N":
		return Action{Kind: NameStep, Count: 1} // select a name in the chat (D101 §9)
	case "[":
		return Action{Kind: PanelTab, Count: -1}
	case "]":
		return Action{Kind: PanelTab, Count: 1}
	case "ctrl+l":
		return Action{Kind: OpenSessions}
	case "X":
		return Action{Kind: ClearDestination}
	case "I":
		return Action{Kind: ShowItems}
	}
	return Action{}
}

// slotKey is the slot a number key names (1 to 8), 0 for any other key.
func slotKey(key string) int {
	if len(key) == 1 && key[0] >= '1' && key[0] <= '8' {
		return int(key[0] - '0')
	}
	return 0
}

// playSlotKey is the slot a number key uses in play: 1 to 8, and 9 for the Echo
// when the character has one (D235); the key does nothing for an Echo it lacks.
func playSlotKey(m *model.Model, key string) int {
	if key == "9" && m.Self.Echo.Ability != "" {
		return model.EchoSlot
	}
	return slotKey(key)
}

// slotAbility is the ability in a slot, the Echo's included, "" for none.
func slotAbility(m *model.Model, n int) string {
	switch {
	case n == model.EchoSlot:
		return m.Self.Echo.Ability
	case n >= 1 && n <= model.Slots:
		return m.Self.Slots[n-1].Ability
	}
	return ""
}

// slotLabel names a slot for the status line and the plan: "key 1 Flame Dart".
func slotLabel(m *model.Model, n int) string {
	if id := slotAbility(m, n); id != "" {
		return fmt.Sprintf("key %d %s", n, m.AbilityName(id))
	}
	return fmt.Sprintf("key %d", n)
}

func d2(a, b *pb.Pos) int64 {
	dx, dy := a.GetX()-b.GetX(), a.GetY()-b.GetY()
	return dx*dx + dy*dy
}

// nextTarget is the living mob after the current target, nearest first, and
// round again.
func nextTarget(m *model.Model) string { return nextTargetFrom(m, m.Self.Target) }

// nextTargetFrom is the living mob after cur, nearest first.
func nextTargetFrom(m *model.Model, cur string) string {
	var ids []string
	for _, id := range m.EntityIDs() {
		if e := m.Entities[id]; e.GetKind() == pb.EntityKind_ENTITY_KIND_MOB && !e.GetDead() {
			ids = append(ids, id)
		}
	}
	sort.SliceStable(ids, func(i, j int) bool {
		return d2(m.Entities[ids[i]].GetPos(), m.Self.Pos) < d2(m.Entities[ids[j]].GetPos(), m.Self.Pos)
	})
	for i, id := range ids {
		if id == cur {
			return ids[(i+1)%len(ids)]
		}
	}
	if len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// lootAllAction is the key L (D78): it takes every drop of the character's within
// reach with one loot intent that names none. The server decides what is within
// reach and what fits in the bags; the key only says so when nothing in view is
// the character's to take.
func lootAllAction(m *model.Model) Action {
	any, mine := false, false
	for _, id := range m.DropIDs() {
		any, mine = true, mine || m.Drops[id].GetCanLoot()
	}
	switch {
	case !any:
		return Action{Note: "nothing to loot in view"}
	case !mine:
		return Action{Note: "not lootable: the drops in view are not yours to take"}
	}
	return Action{Kind: Loot}
}

// lootAction loots the nearest drop this character may take from a point. A
// drop the server marks as not its to take (can_loot false: a Rare drop it is
// not entitled to) is not sent; the key says so.
func lootAction(m *model.Model, from *pb.Pos) Action {
	id := nearestDropTo(m, from)
	switch {
	case id == "":
		return Action{Note: "nothing to loot in view"}
	case !m.Drops[id].GetCanLoot():
		return Action{Note: "not lootable: the drops in view are not yours to take"}
	}
	return Action{Kind: Loot, ID: id}
}

// nearestDrop prefers a drop this character may take.
func nearestDrop(m *model.Model) string { return nearestDropTo(m, m.Self.Pos) }

func nearestDropTo(m *model.Model, from *pb.Pos) string {
	best, bestOK, bestD := "", false, int64(0)
	for _, id := range m.DropIDs() {
		d := m.Drops[id]
		ok, dd := d.GetCanLoot(), d2(d.GetPos(), from)
		if best == "" || (ok && !bestOK) || (ok == bestOK && dd < bestD) {
			best, bestOK, bestD = id, ok, dd
		}
	}
	return best
}

func nearestDoor(m *model.Model) string { return nearestDoorTo(m, m.Self.Pos) }

func nearestDoorTo(m *model.Model, from *pb.Pos) string {
	best, bestD := "", int64(0)
	for _, d := range m.Map.GetDoors() {
		if dd := d2(d.GetPos(), from); best == "" || dd < bestD {
			best, bestD = d.GetId(), dd
		}
	}
	return best
}

// releaseOrReply is R: it gives up a dead character's body (the server denies it
// otherwise), and for a living one answers the last tell (D101 §6).
func releaseOrReply(m *model.Model) Action {
	switch {
	case m.Self.Dead:
		return Action{Kind: Release}
	case m.Social.LastTell == "":
		return Action{Note: "nobody has told you anything to reply to"}
	}
	return Action{Kind: ReplyLine, ID: m.Social.LastTell}
}

// healAction is the H key: use a healing draught from the bags (D115).
func healAction(m *model.Model) Action {
	inst := m.HealingItem()
	if inst == "" {
		return Action{Note: "you carry nothing that heals"}
	}
	if why := m.UseRefusal(inst); why != "" {
		return Action{Note: why}
	}
	return Action{Kind: UseItem, ID: inst, Note: m.ItemName(inst)}
}

// nearestFigure is the mob or person nearest to at, and its id: the figure the
// look key (L) reads. at is the large map's cursor, else the character.
func nearestFigure(m *model.Model, at *pb.Pos) string {
	if at == nil {
		at = m.Self.Pos
	}
	best, bestD := "", int64(0)
	try := func(id string, e *pb.EntityState) {
		if e == nil || id == m.Self.ID {
			return
		}
		if d := d2(e.GetPos(), at); best == "" || d < bestD {
			best, bestD = id, d
		}
	}
	for _, id := range m.EntityIDs() {
		try(id, m.Entities[id])
	}
	for _, id := range m.GroupIDs() {
		try(id, m.Group[id].Entity)
	}
	return best
}

// lookAction is the key L (D197.10): the look card of the figure nearest at
// (the character, when at is nil).
func lookAction(m *model.Model, at *pb.Pos) Action {
	if id := nearestFigure(m, at); id != "" {
		return Action{Kind: Look, ID: id}
	}
	return Action{Note: "no one in view to look at"}
}
