// Package model is the state the screen shows. It is a pure Go type built only
// from protocol messages (seq-design doc 07 §1): the snapshot, events, intent
// results, the zone map. It computes no game rule; where it changes a number it
// does what the event says (a hit of N takes N from the target's hit points).
package model

import (
	"slices"
	"sort"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
	"google.golang.org/protobuf/proto"
)

// Default bounds of the event log, the intent list and the error list.
const (
	DefaultLogCap     = 1000
	DefaultIntentsCap = 32
	errorsCap         = 16
	faultsCap         = 16
)

// IntentState is where an intent stands.
type IntentState int

const (
	IntentPending IntentState = iota
	IntentAccepted
	IntentDenied
)

func (s IntentState) String() string {
	return [...]string{"pending", "accepted", "denied"}[s]
}

// IntentStatus is one recent intent and the server's answer to it.
type IntentStatus struct {
	ID     string
	Seq    uint64 // the client's submission sequence (D33)
	Kind   string // "move", "target", ...; "?" for a result to an intent not recorded as sent
	State  IntentState
	Reason string // set exactly when denied
	// Text is the server's plain words for the refusal (D76).
	Text string
	// Unknown: the server answered from its high-water mark (D41): the
	// intent was applied, but the original result was forgotten, so it may
	// have been denied when it was judged.
	Unknown bool
}

// Self is the character's own state.
type Self struct {
	ID, Name      string
	Level         int64
	HP, MaxHP     int64
	Dead          bool
	Released      bool  // a dead character released; it respawns after RespawnInMs
	RespawnInMs   int64 // game time from the released event
	XP            int64
	Pos           *pb.Pos
	Target        string
	AutoAttack    bool
	AutoRetaliate bool // the auto-retaliate setting (D85), on by default
	HideHeadgear  bool // the show_headgear setting (D237) is off: its head look is left out of how it is drawn; false, the default, shows it
	AFK           bool // the server's flag that nobody is deciding for the character (D208)
	Hidden        bool // a game master hidden from the players (D211)
	// Control is who drives the character (D245.2): a person, or its own agent
	// taking its turns while the player is away (a handoff, doc 39 §4).
	Control        pb.Control
	HasDestination bool
	Destination    *pb.Pos
	Stats          *pb.Stats
	Inventory      []string

	// The economy (SEQ-040): crowns, what is worn (one entry for each gear
	// slot in the order of GearSlots, "" for an empty one; empty when nothing
	// is), the bank, the zone of the bind point ("" until the character binds)
	// and how many items the inventory holds.
	Crowns int64
	// Ground, SpeedPct and EffectiveSpeedMmS are what the server said of the
	// ground under the character and how fast it moves there (D55), as of the
	// last snapshot: moving does not refresh them.
	Ground            string
	SpeedPct          int64
	EffectiveSpeedMmS int64
	// Owed is the character's unpaid owed pay (D55, D56), paid at its next join.
	Owed []*pb.OwedPay
	// InCombat and Attackers are the combat state (D75): the character is a party
	// to an open encounter, and the ids of the mobs in encounters with it. Place
	// is the named place it stands in and Hints its objective hints (D76), kept
	// current by their events.
	InCombat  bool
	Attackers []string
	Place     string
	Hints     []*pb.Hint
	// Sheet and Facts are the character sheet and the comparison of every item in
	// view with what is worn (D78), by item id; BagSlots the bag slots used.
	Sheet    *pb.CharacterSheet
	Facts    map[string]*pb.ItemFact
	BagSlots int64
	// Quest is the quest chain the character is on (D62), nil when none.
	Quest     *pb.QuestInfo
	Contracts []*pb.ContractInfo // the contracts held, with their progress (SEQ-044)
	Companion *pb.CompanionState // the house companion (SEQ-049); nil before the quest is begun
	Equipped  []string
	Bank      []string
	BindZone  string
	// BindPos is where in BindZone the character is bound: the spot of the binder
	// it bound at. nil before it binds, and from a server that does not say.
	BindPos       *pb.Pos
	InventorySize int64
	// BankSize is the bank's slots, the bought ones included; BankTiers how many
	// tiers of extra slots were bought (SEQ-192).
	BankSize, BankTiers int64
	// Echo is the ability in the character's Echo slot (D235, SEQ-420), "" for none:
	// one past the class's eight slots, on a world whose Echo is on.
	Echo SlotState
	// Rekindle is the character's Rekindling record (D234): its count and title,
	// whether it may Rekindle now, whether its bank and purse are locked. nil when
	// its zone offers none or it has never met a gate.
	Rekindle *pb.RekindleInfo

	// Class, and the XP the level began at and ends at (XPNext 0: the cap).
	Class           string
	XPStart, XPNext int64
	// AtCap is set at the level cap (SEQ-094): no more XP, so no bar to the next level.
	AtCap bool
	// The combat model (SEQ-038): mana, the global cooldown, what the
	// character knows, what is in each slot and when each ability is ready,
	// the cast in progress and the effects on it. LastCastEnd is the last cast
	// that did not land, until another begins.
	Mana, MaxMana int64
	GCDUntilMs    int64
	GCDMs         int64
	Abilities     []*pb.AbilityInfo
	Slots         [Slots]SlotState
	ReadyAtMs     map[string]int64
	Cast          *Cast
	Effects       []Effect
	LastCastEnd   *CastEnd
}

// SlotState is what an ability slot holds.
type SlotState struct{ Ability string }

// Member is a group member, seen wherever it is.
type Member struct {
	Entity     *pb.EntityState
	Target     string
	AutoAttack bool
	XP         int64
	// Mana and MaxMana are the member's mana (D55; MaxMana 0: it has none) as the
	// last snapshot told it, moved by the resource events the server sends for it.
	Mana, MaxMana int64
}

// Model is what a client knows of the world.
type Model struct {
	Space string
	// Offer is the preview of a Rekindling the character holds (D234), nil for none;
	// RekindleLast the server's last line of a step of it; LockText the server's
	// words for a refused withdrawal from the bank a Rekindling locked.
	Offer        *RekindleOffer
	BoonPrev     *BoonOffer    // the preview of a boon an ember would buy (D235), nil for none
	EchoPrev     *EchoOffer    // the preview of an Echo a confirm would choose (D235), nil for none
	Roll         *pb.RollBoard // the Roll of the Hearth as last read at its board (SEQ-419), nil before one
	RollN        int           // how many Rolls have come: a read is answered when it moves
	RekindleLast string
	RekindleKind string
	LockText     string
	terrain      *Terrain    // the ground of Map (areas and patrols), built on first use
	terrainOf    *pb.ZoneMap // the map terrain was built from
	Tick         uint64
	GameTimeMs   int64
	// itemReady is the game time each consumable cooldown group is ready, regen
	// the resting bonus running: both kept from the use rewards (D115).
	itemReady  map[string]int64
	regen      *Regen
	Self       Self
	Group      map[string]*Member
	Entities   map[string]*pb.EntityState // in view, not the character or its group
	Drops      map[string]*pb.LootDropState
	Encounters map[string]*pb.EncounterState
	Map        *pb.ZoneMap // nil until it arrives, which is after the snapshot (D40)
	// Region is the whole dale (SEQ-522): every world zone the server runs, the
	// zone lines between them. nil until asked for and answered.
	Region *pb.RegionMap
	// Doors is what the server says of each door of Map: usable or not, and why
	// not in its plain words (SEQ-092), by door id. A door it has said nothing
	// of is taken as usable.
	Doors map[string]*pb.DoorState

	// Presets are the instance menu of the last zone map that listed one: the
	// world zone's, kept while the character is inside an instance.
	Presets []*pb.InstancePreset
	// Opened is the instance the character's group opened, until it ends;
	// Ended is the last one that ended. Round is the turn-based round, nil in
	// a real-time space.
	Opened *Opened
	Ended  *Ended
	// Closing is the countdown of an instance its leader closed, until it ends.
	// Replacing is the last answer to a dry-run open, and replacingN counts them.
	Closing    *Closing
	Replacing  *Replacing
	replacingN int
	Round      *Round
	// TargetEffects are the effects on the other entities in view, as the
	// events told (the snapshot lists only the character's own).
	TargetEffects map[string][]Effect
	// Instance is what the server says of the instance the character is in
	// (D49): its preset, party cap, time mode, difficulty and sleep limit. Nil
	// in a world zone.
	Instance *pb.InstanceInfo
	// Crowd is how many other characters are in view that the server does not
	// send (D279.4): SelfState.crowd, kept current by TickFrame.crowd.
	Crowd uint32

	// Status is the character's own optional status (D79): "away", "autopilot"
	// or "" for none. Refusal is the server's last refusal to open or enter an
	// expedition, until an instance opens or the character goes in.
	Status  string
	Refusal *Refusal
	// Unattended is the account's unattended budget today (D245.5), as the server
	// last sent it; nil before it has (or from a server that predates it).
	Unattended *pb.UnattendedMeter
	// Handoff is what the client has seen of turn-based handoffs (doc 39 §4).
	Handoff Handoff
	// LeftOnAssignment: the server accepted an offline assignment for the
	// character (doc 39 §6), and so ends the connection: a logout, never a drop
	// to reconnect from (a sign-in to the character would bring it home).
	LeftOnAssignment bool
	stirs            []string // the instance_stirred texts told since it opened
	own              []string // the lower-case names of the account's other characters this client plays

	// Items are the items the snapshots described (the server sends every item
	// the character carries, wears, banks, offers or sees on sale), NPCs the
	// vendors, trainers, binders and bankers in view, and Trade the character's
	// trade window: nil when it has none.
	Items map[string]*pb.ItemInfo
	// LinkFacts are the comparisons the server gave for linked items (D206), by
	// item id: what Fact answers for an item the character's own list lacks.
	LinkFacts map[string]*pb.ItemFact
	// NewsAt is the release-log entry /news showed last (D211): 0 the latest.
	NewsAt int
	// Lessons are the abilities the trainers in view teach, as they described
	// them (D52): the names and words of abilities the character does not know.
	Lessons map[string]*pb.AbilityInfo
	// abilityNames are the names the server gave abilities in its events
	// (ability_name): another's, a mob's, which the character's own list lacks.
	abilityNames map[string]string
	NPCs         []*pb.NpcInfo
	Trade        *pb.TradeState

	// Dialogues are what each NPC last said to the character, by NPC id, and
	// Talks counts them; WorldEvents are the last announcement of each timed
	// event of the zone; Seen is what the character has seen of each space
	// (its NPCs and where mobs first stood), remembered for the map.
	Dialogues map[string]*Dialogue
	// DirectionLists are the lists the guards gave, by NPC id (D203).
	DirectionLists map[string]*pb.DirectionsList
	Talks          int
	// QuestNote is the last thing the server said about the character's quests
	// that the sidebar keeps in view (D244.2): a quest complete, or a loss told
	// in words. nil for none.
	QuestNote   *QuestNote
	WorldEvents map[string]*WorldEventState
	Seen        map[string]*Place
	// Troubles are the zone's troubles the server posted or started and has not
	// announced over (D246.3), in the order told.
	Troubles []Trouble

	// Social is playing together (M9): chat, the party, who and friends.
	Social Social

	// Welcome is the latest welcome; Connections counts the welcomes seen
	// (a resume after a drop is a second connection).
	Welcome     *pb.Welcome
	Connections int

	// Heard counts every message applied, a pong included: the screen's
	// "last heard" clock, since a quiet zone sends no events.
	Heard uint64

	// Log is the bounded, ordered event log, oldest first.
	Log []LogEntry
	// LogN counts the lines the log has taken that the short view shows, from the
	// start of the session: the Events tab's unread count reads it.
	LogN   int
	logLen int
	// LogOrd numbers every line the log has taken, for the panel to hold its place by.
	LogOrd uint64
	// Intents are the most recent intents, oldest first.
	Intents []IntentStatus
	// Errors are the protocol errors received, most recent last.
	Errors []*pb.Error
	// Banner is the server announcement on show (D100); Cut the server's own
	// words for a connection it ended or a login it refused (suspend, ban, kick),
	// "" when there is none.
	Banner        *Banner
	Cut           string
	announcements int
	// Queue is the login queue's last word while the select waits in line to
	// enter a full world (D256), the server's own words, whose first number is
	// the place; "" when it does not wait. The snapshot ends the wait.
	Queue string

	// Duplicates counts events dropped as already applied; Faults lists gaps in
	// the stream numbers (the newest faultsCap are kept). A healthy session has
	// neither (D39).
	Duplicates int
	Faults     []string

	// Alert is the last mob that began attacking the character (D75), Alerts how
	// many have; LevelUp and HandIn are the last of each moment (D76).
	Alert   *Alert
	Alerts  int
	LevelUp *Moment
	HandIn  *Moment
	// levelTold: a level_up event came and the snapshot after it need not say so again.
	levelTold bool
	// evSeq is the stream number of the event being applied: the event's own, or
	// the one a tick frame gives it (an event in a frame carries none).
	evSeq uint64
	// inFrame: the events of a tick frame are being applied (see frame.go).
	inFrame bool
	// companionMana is the last mana a companion that went away had, by id.
	companionMana map[string][2]int64
	// tipped: the tip on "tradable once" was logged. run is the loot-all in progress.
	tipped bool
	// alphaSaid: the alpha notice was logged this session.
	alphaSaid bool
	run       *lootRun

	mobs mobTrack // what mobs did, for the lines about them (D70)
	// casts and castEnds are the casts of others in progress and how the last of
	// each ended, by caster, for the cast cue (castcue.go).
	casts    map[string]*OtherCast
	castEnds map[string]*CastEndInfo
	names    map[string]string // id to name, for every entity ever seen, so the log can name those that left
	// npcNames and contractNames are the names of the NPCs and contracts the
	// snapshots told, kept after they leave view.
	npcNames      map[string]string
	contractNames map[string]string
	// questGiver is the NPC whose board offered a quest step (D55), questOffered
	// the contract ids it offers now and questSteps/questOrder every quest step
	// seen, offered or held.
	questGiver string
	holders    []*pb.SlotHolder // who holds each slot of the instance (D82)
	// Joined is what the server told a replacement that took a place in a running
	// instance (D82), nil until it did.
	Joined *Joined

	lastSelfMoveMs int64 // the game time of the last move of the character told

	// SelfMoves counts the positions of the character told (each moved event,
	// each snapshot); SelfSpeedMmS is how fast its last two moves, a tick apart,
	// say it walks, ground and snares included (0 until it has walked two ticks).
	// A client that predicts its own walk reads both.
	SelfMoves    uint64
	SelfSpeedMmS int64
	watchReset   *watchNote // a watch step that went back (v2)
	questOffered map[string]bool
	questSteps   map[string]questSeen
	questOrder   []string
	// openFailed and refunds count the instance openings the server said failed
	// and the entry fees it refunded: a refund with no failed opening to answer
	// for was owed to a character that was away (D55).
	openFailed, refunds int
	// joining: a space_changed was seen and the snapshot of the space joined has
	// not come; the join may have paid what was owed (D55).
	joining  bool
	last     uint64 // the stream number of the last event applied, or of the snapshot
	selected bool   // a snapshot has arrived
	// levelPending: a reward raised the level and the snapshot that says what it
	// taught has not come yet.
	levelPending bool
	logCap       int
	intentCap    int
}

// New returns an empty model with the default bounds.
func New() *Model { return NewBounded(DefaultLogCap, DefaultIntentsCap) }

// NewBounded returns an empty model with the given event log and intent list bounds.
func NewBounded(logCap, intentCap int) *Model {
	logCap = max(logCap, 1)
	return &Model{Log: make([]LogEntry, 0, logSlack*logCap), logCap: logCap, intentCap: max(intentCap, 1), Group: map[string]*Member{}, names: map[string]string{},
		Items: map[string]*pb.ItemInfo{}, Lessons: map[string]*pb.AbilityInfo{}, Entities: map[string]*pb.EntityState{}, Drops: map[string]*pb.LootDropState{}, Encounters: map[string]*pb.EncounterState{}}
}

// Last is the character's stream number of the last event applied, or of the
// snapshot: what a resume names (D39).
func (m *Model) Last() uint64 { return m.last }

// Ready reports whether a snapshot has arrived.
func (m *Model) Ready() bool { return m.selected }

// IntentSent records an intent as sent, pending its result.
func (m *Model) IntentSent(id string, seq uint64, kind string) {
	m.addIntent(IntentStatus{ID: id, Seq: seq, Kind: kind})
}

// PendingIntents lists the ids of the intents with no result yet, oldest first.
func (m *Model) PendingIntents() []string {
	var ids []string
	for _, i := range m.Intents {
		if i.State == IntentPending {
			ids = append(ids, i.ID)
		}
	}
	return ids
}

// Intent returns the status of the intent with id.
func (m *Model) Intent(id string) (IntentStatus, bool) {
	for _, i := range m.Intents {
		if i.ID == id {
			return i, true
		}
	}
	return IntentStatus{}, false
}

func (m *Model) addIntent(s IntentStatus) {
	m.Intents = append(m.Intents, s)
	if over := len(m.Intents) - m.intentCap; over > 0 {
		m.Intents = slices.Clone(m.Intents[over:])
	}
}

// Apply folds one server message into the model.
func (m *Model) Apply(msg *pb.ServerMessage) {
	m.Heard++
	switch b := msg.GetBody().(type) {
	case *pb.ServerMessage_Welcome:
		m.Welcome = b.Welcome
		m.Connections++
		m.forgetTroubles()
	case *pb.ServerMessage_Snapshot:
		m.Queue = "" // let in: the wait is over
		m.applySnapshot(b.Snapshot)
	case *pb.ServerMessage_ZoneMap:
		if !m.selected || m.Space == "" || b.ZoneMap.GetSpace() == m.Space {
			m.Map = b.ZoneMap
			if len(b.ZoneMap.GetInstancePresets()) > 0 {
				m.Presets = b.ZoneMap.GetInstancePresets()
			}
		}
	case *pb.ServerMessage_DoorStates:
		m.applyDoors(b.DoorStates)
	case *pb.ServerMessage_TickFrame:
		m.applyFrame(b.TickFrame)
	case *pb.ServerMessage_Event:
		m.applyEvent(b.Event)
	case *pb.ServerMessage_IntentResult:
		m.applyResult(b.IntentResult)
	case *pb.ServerMessage_Error:
		m.Errors = append(m.Errors, b.Error)
		m.Errors = capTail(m.Errors, errorsCap)
		m.noteCut(b.Error)
	case *pb.ServerMessage_Announcement:
		m.announce(b.Announcement)
	case *pb.ServerMessage_Roll:
		m.applyRoll(b.Roll)
	case *pb.ServerMessage_Status:
		m.Status = b.Status.GetStatus()
	case *pb.ServerMessage_Unattended:
		m.Unattended = b.Unattended
	case *pb.ServerMessage_CrowdCount:
		m.Crowd = b.CrowdCount.GetCrowd() // a client without tick frames is told it so (D279.4)
	case *pb.ServerMessage_Chat, *pb.ServerMessage_ChatSettings, *pb.ServerMessage_Party, *pb.ServerMessage_PartyVitals, *pb.ServerMessage_Notice, *pb.ServerMessage_Who, *pb.ServerMessage_Friends:
		m.applySocial(msg)
	case *pb.ServerMessage_RegionMap:
		m.Region = b.RegionMap // asked for by Shift+M (SEQ-522)
	case *pb.ServerMessage_Pong:
		// nothing to show
	}
	m.watchFight()
}

func (m *Model) applyResult(r *pb.IntentResult) {
	m.noteBankLocked(r)
	if !r.GetAccepted() && !r.GetResultUnknown() {
		m.noteRefused(firstText(r.GetText(), Words(r.GetReason())))
	}
	if !r.GetAccepted() && refusalReason(r.GetReason()) {
		m.Refusal = &Refusal{Reason: r.GetReason(), Text: firstText(r.GetText(), refusalWords(r.GetReason(), ""))} // a door's refusal, in the server's words
	}
	for i := range m.Intents {
		if m.Intents[i].ID == r.GetIntentId() {
			m.Intents[i].State, m.Intents[i].Reason, m.Intents[i].Unknown = IntentAccepted, "", r.GetResultUnknown()
			if !r.GetAccepted() {
				m.Intents[i].State, m.Intents[i].Reason, m.Intents[i].Text = IntentDenied, r.GetReason(), r.GetText()
			}
			if r.GetAccepted() && m.Intents[i].Kind == IntentSetAssignment {
				m.LeftOnAssignment = true // the server logs the character out next: it is away, not dropped
			}
			return
		}
	}
	s := IntentStatus{ID: r.GetIntentId(), Kind: "?", State: IntentAccepted, Unknown: r.GetResultUnknown()}
	if !r.GetAccepted() {
		s.State, s.Reason, s.Text = IntentDenied, r.GetReason(), r.GetText()
	}
	m.addIntent(s)
}

func (m *Model) applySnapshot(s *pb.Snapshot) {
	if m.Map != nil && m.Map.GetSpace() != s.GetSpace() {
		m.Map = nil // the map of the space the character left
		m.Doors = nil
	}
	if m.Space != s.GetSpace() {
		m.Round = nil // a round belongs to its instance
		m.forgetTroubles()
	}
	self := s.GetSelf()
	e := self.GetEntity()
	old := m.Self
	joining := m.joining
	m.joining = false
	m.Space, m.Tick, m.GameTimeMs, m.Instance = s.GetSpace(), s.GetTick(), s.GetGameTimeMs(), s.GetInstance()
	m.Crowd = self.GetCrowd()
	if m.Instance != nil {
		m.Refusal = nil // it went in
	}
	m.holders = slices.Clone(m.Instance.GetHolders())
	if m.Instance == nil {
		m.Joined = nil
	}
	m.Self = Self{
		ID: e.GetId(), Name: e.GetName(), Level: e.GetLevel(), HP: e.GetHp(), MaxHP: e.GetMaxHp(), Dead: e.GetDead(),
		XP: self.GetXp(), Pos: clonePos(e.GetPos()), Target: self.GetTarget(), AutoAttack: self.GetAutoAttack(), AutoRetaliate: self.GetAutoRetaliate(), HideHeadgear: self.GetHideHeadgear(), AFK: e.GetAfk(), Hidden: e.GetHidden(), Control: e.GetControl(),
		HasDestination: self.GetHasDestination(), Destination: clonePos(self.GetDestination()),
		Stats: self.GetStats(), Inventory: slices.Clone(self.GetInventory()),
		Ground: self.GetGround(), SpeedPct: self.GetSpeedPct(), EffectiveSpeedMmS: self.GetEffectiveSpeedMmS(),
		Crowns: self.GetCrowns(), Equipped: slices.Clone(self.GetEquipped()), Bank: slices.Clone(self.GetBank()),
		BindZone: self.GetBindZone(), BindPos: clonePosOrNil(self.GetBindPos()), InventorySize: self.GetInventorySize(), Contracts: slices.Clone(self.GetContracts()), Companion: cloneCompanion(self.GetCompanion()),
		Owed: slices.Clone(self.GetOwed()), Quest: self.GetQuest(),
		InCombat: self.GetInCombat(), Attackers: slices.Clone(self.GetAttackers()), Place: self.GetPlace(), Hints: slices.Clone(self.GetHints()),
		Sheet: self.GetSheet(), Facts: factsByItem(self.GetFacts()), BagSlots: self.GetBagSlots(),
		BankSize: self.GetBankSize(), BankTiers: self.GetBankTiers(), Rekindle: cloneRekindle(self.GetRekindle()),
	}
	m.Self.setKit(self, s.GetGameTimeMs())
	m.noteHintsForNotice() // the snapshot's hints may stop carrying a broken watch
	if old.ID == m.Self.ID {
		m.noteQuestChange(old.Quest, m.Self.Quest)
		m.noteQuestItemsGone(old.Inventory, s.GetGameTimeMs())
	}
	m.SelfMoves++
	m.Entities = map[string]*pb.EntityState{}
	m.remember(e)
	// Everything in view carries its effects (D50): a fresh snapshot, a login in
	// the middle of a fight, tells what lies on each of them.
	m.TargetEffects = map[string][]Effect{}
	for _, it := range s.GetItems() {
		m.Items[it.GetId()] = it
	}
	m.NPCs, m.Trade = s.GetNpcs(), s.GetTrade()
	m.noteContracts(s.GetSelf().GetContracts(), s.GetNpcs())
	for _, n := range m.NPCs {
		m.noteNPC(n)
	}
	m.Drops, m.Encounters = map[string]*pb.LootDropState{}, map[string]*pb.EncounterState{}
	m.setGroup(s.GetGroup(), s.GetGameTimeMs())
	for _, en := range s.GetEntities() {
		m.remember(en)
		m.noteEffects(en, s.GetGameTimeMs())
		m.Entities[en.GetId()] = cloneEntity(en)
	}
	m.pruneCasts()
	for _, d := range s.GetDrops() {
		m.Drops[d.GetId()] = d
	}
	for _, en := range s.GetEncounters() {
		m.Encounters[en.GetId()] = en
	}
	m.last = s.GetSeq()
	if old.ID != m.Self.ID {
		m.owedAtLogin()
		m.noteQuestAtLogin(s.GetGameTimeMs())
	}
	m.selected = true
	if old.ID == m.Self.ID && (m.levelPending || m.Self.Level > old.Level) && len(old.Abilities) > 0 {
		m.levelUp(old)
	}
	if joining && old.ID == m.Self.ID {
		m.joinPay(old)
	}
	if !m.alphaSaid {
		m.alphaSaid = true
		m.addLog(LogEntry{GameTimeMs: s.GetGameTimeMs(), Kind: "notice", Text: alphaLog})
	}
	m.noteTradeTip(s.GetGameTimeMs())
	m.levelPending, m.levelTold = false, false
}

func (m *Model) applyEvent(e *pb.Event) { m.applyEventAt(e, e.GetSeq()) }

// applyEventAt applies e as event n of the stream.
func (m *Model) applyEventAt(e *pb.Event, n uint64) {
	m.evSeq = n
	if _, ok := e.GetBody().(*pb.Event_SpaceChanged); ok {
		// A crossing is announced outside the numbering of either stream
		// (seq 0), before the new space's snapshot (D40).
		m.apply(e)
		return
	}
	switch {
	case n <= m.last:
		m.Duplicates++ // a resume repeats nothing (D39); if it does, once is enough
		return
	case n != m.last+1:
		m.Faults = append(m.Faults, "event "+itoa(n)+" after "+itoa(m.last))
		m.Faults = capTail(m.Faults, faultsCap)
	}
	m.last = n
	m.apply(e)
}

func (m *Model) apply(e *pb.Event) {
	m.GameTimeMs = max(m.GameTimeMs, e.GetGameTimeMs())
	m.noteDescribed(e)
	m.noteUse(e) // before the log line, which names the item with its tier
	// The server says the open round again after a snapshot: once in the log is
	// enough. What a figure holds and an NPC's step (a patrolling guard's, several
	// a second in a town) are routine, kept for the map and the panels and told in
	// no log, not even the full one.
	if !m.repeatsRound(e) && !questLedger(e) && e.GetEntityHeld() == nil && e.GetNpcMoved() == nil {
		m.logEvent(e)
	}
	m.noteWalkStop(e)
	m.noteCasts(e)
	m.noteHandoff(e)
	switch b := e.GetBody().(type) {
	case *pb.Event_SpaceChanged:
		// The snapshot of the new space follows and replaces this view.
		m.Space, m.Map, m.Round, m.Instance = b.SpaceChanged.GetSpace(), nil, nil, nil
		m.Handoff.Last = nil // the asks were the instance's
		m.joining = true
		m.forgetTroubles() // the zone left tells its troubles' ends only to those in it
	case *pb.Event_EntityAppeared:
		en := b.EntityAppeared.GetEntity()
		m.remember(en)
		m.arrivalEffects(en, e.GetGameTimeMs())
		switch {
		case en.GetId() == m.Self.ID:
		case m.Group[en.GetId()] != nil:
			m.Group[en.GetId()].Entity = cloneEntity(en)
		case m.inFrame && en.GetOwner() == m.Self.ID && m.Self.ID != "":
			m.companionJoins(en)
		default:
			m.Entities[en.GetId()] = cloneEntity(en)
		}
	case *pb.Event_EntityMoved:
		mv := b.EntityMoved
		if en := m.entity(mv.GetId()); en != nil {
			en.Pos = clonePos(mv.GetPos())
		} else if mv.GetId() == m.Self.ID {
			m.noteSelfSpeed(mv.GetPos(), e.GetGameTimeMs())
			m.Self.Pos = clonePos(mv.GetPos())
			m.lastSelfMoveMs = e.GetGameTimeMs()
			m.SelfMoves++
			if m.Self.HasDestination && m.Self.Destination.GetX() == mv.GetPos().GetX() && m.Self.Destination.GetY() == mv.GetPos().GetY() {
				m.Self.HasDestination = false
			}
		}
	case *pb.Event_EntityHeld:
		// What a figure holds or wears changed (D197): kept for its Target panel and
		// look; it is routine, and goes to no log.
		if en := m.entity(b.EntityHeld.GetId()); en != nil {
			en.Held, en.VisibleGear = cloneHeld(b.EntityHeld.GetHeld()), cloneGear(b.EntityHeld.GetVisibleGear())
		}
	case *pb.Event_EntityLeft:
		id := b.EntityLeft.GetId()
		delete(m.Entities, id)
		if g := m.Group[id]; m.inFrame && g != nil && g.Entity.GetOwner() == m.Self.ID && m.Self.ID != "" {
			m.companionLeaves(id, g)
		}
	case *pb.Event_NpcAppeared:
		m.npcAppeared(b.NpcAppeared.GetNpc())
	case *pb.Event_NpcMoved:
		m.npcMoved(b.NpcMoved.GetId(), b.NpcMoved.GetPos())
	case *pb.Event_NpcLeft:
		m.npcLeft(b.NpcLeft.GetId())
	case *pb.Event_Combat:
		m.combat(b.Combat)
	case *pb.Event_EncounterOpened:
		o := b.EncounterOpened
		m.Encounters[o.GetId()] = &pb.EncounterState{Id: o.GetId(), Mob: o.GetMob(), Owner: o.GetOwner()}
	case *pb.Event_EncounterClosed:
		delete(m.Encounters, b.EncounterClosed.GetId())
	case *pb.Event_InstanceOpenFailed:
		m.openFailed++
		m.noteRefusal(e)
	case *pb.Event_Denied:
		m.noteRefusal(e)
	case *pb.Event_InstanceStirred:
		m.noteStirred(e)
	case *pb.Event_InstanceSlots:
		m.noteSlots(e)
	case *pb.Event_InstanceJoined:
		m.noteJoined(e)
	case *pb.Event_Reward:
		w := b.Reward
		if w.GetKind() == "refund" && m.refunds < m.openFailed {
			m.refunds++ // it answers a failed opening; with none unanswered it was owed
		}
		if w.GetKind() == "loot" || w.GetKind() == "crowns" {
			delete(m.Drops, w.GetSource()) // a loot reward names the drop it took (sim: Target is the drop)
		}
		if w.GetRecipient() == m.Self.ID {
			switch w.GetKind() {
			case "xp":
				m.Self.XP += w.GetAmount()
				if w.GetLevel() > m.Self.Level {
					m.Self.Level, m.levelPending = w.GetLevel(), true // the fresh snapshot follows
				}
			case "loot":
				m.Self.Inventory = append(m.Self.Inventory, w.GetItem())
				m.noteTradeTip(e.GetGameTimeMs())
			case "crowns":
				m.Self.Crowns += w.GetAmount()
			}
			// The other economic rewards (buy, sell, train, bind, fee, refund,
			// equip, bank, trade) are followed by a fresh snapshot with the new
			// state; the log line says what happened until it arrives.
		} else if g := m.Group[w.GetRecipient()]; g != nil && w.GetKind() == "xp" {
			g.XP += w.GetAmount()
		}
	case *pb.Event_TargetChanged:
		t := b.TargetChanged
		if t.GetActor() == m.Self.ID {
			m.Self.Target = t.GetTarget()
		} else if g := m.Group[t.GetActor()]; g != nil {
			g.Target = t.GetTarget()
		} else if en := m.Entities[t.GetActor()]; en != nil {
			en.Target = t.GetTarget() // a mob picks its mark (D213)
		}
	case *pb.Event_TargetCleared:
		t := b.TargetCleared
		if t.GetActor() == m.Self.ID {
			m.Self.Target = ""
		} else if g := m.Group[t.GetActor()]; g != nil {
			g.Target = ""
		} else if en := m.Entities[t.GetActor()]; en != nil {
			en.Target = ""
		}
	case *pb.Event_AutoAttackChanged:
		a := b.AutoAttackChanged
		if a.GetActor() == m.Self.ID {
			m.Self.AutoAttack = a.GetOn()
		} else if g := m.Group[a.GetActor()]; g != nil {
			g.AutoAttack = a.GetOn()
		}
	case *pb.Event_AutoRetaliateChanged:
		if a := b.AutoRetaliateChanged; a.GetActor() == m.Self.ID {
			m.Self.AutoRetaliate = a.GetOn()
		}
	case *pb.Event_ShowHeadgearChanged:
		if a := b.ShowHeadgearChanged; a.GetActor() == m.Self.ID {
			m.Self.HideHeadgear = !a.GetOn()
		}
	case *pb.Event_AfkChanged:
		a := b.AfkChanged
		if a.GetActor() == m.Self.ID {
			m.Self.AFK = a.GetOn()
		} else if en := m.entity(a.GetActor()); en != nil {
			en.Afk = a.GetOn()
		}
	case *pb.Event_ControlChanged:
		a := b.ControlChanged
		if a.GetActor() == m.Self.ID {
			m.Self.Control = a.GetControl()
		} else if en := m.entity(a.GetActor()); en != nil {
			en.Control = a.GetControl()
		}
	case *pb.Event_HiddenChanged:
		a := b.HiddenChanged
		if a.GetActor() == m.Self.ID {
			m.Self.Hidden = a.GetOn()
		} else if en := m.entity(a.GetActor()); en != nil {
			en.Hidden = a.GetOn()
		}
	case *pb.Event_LootDropped:
		d := b.LootDropped
		m.Drops[d.GetDrop()] = &pb.LootDropState{Id: d.GetDrop(), Item: d.GetItem(), Pos: d.GetPos(), CanLoot: d.GetCanLoot(), Crowns: d.GetCrowns()}
	case *pb.Event_LootGone:
		delete(m.Drops, b.LootGone.GetDrop()) // expired or taken (D41): gone now, not at the next snapshot
	case *pb.Event_Released:
		if r := b.Released; r.GetActor() == m.Self.ID {
			m.Self.Released, m.Self.RespawnInMs = true, r.GetRespawnInMs()
		}
	case *pb.Event_Respawned:
		// The character itself is sent a fresh snapshot after this event; the
		// rest are told here.
		r := b.Respawned
		if r.GetActor() == m.Self.ID {
			m.Self.Dead, m.Self.Released, m.Self.HP, m.Self.Pos = false, false, r.GetHp(), clonePos(r.GetPos())
			m.Self.Mana = m.Self.MaxMana // a respawn restores the mana as well as the hit points
		} else if en := m.entity(r.GetActor()); en != nil {
			en.Dead, en.Hp, en.Pos = false, r.GetHp(), clonePos(r.GetPos())
		}
	case *pb.Event_Traveled:
		// Travel, not a respawn: nothing about life or health changes. The
		// character itself is sent a fresh snapshot after this event.
		t := b.Traveled
		if t.GetActor() == m.Self.ID {
			m.Self.Pos = clonePos(t.GetPos())
		} else if en := m.entity(t.GetActor()); en != nil {
			en.Pos = clonePos(t.GetPos())
		}
	case *pb.Event_MobReset:
		if en := m.Entities[b.MobReset.GetId()]; en != nil {
			en.Hp, en.Dead = b.MobReset.GetHp(), false
		}
	case *pb.Event_Dialogue:
		m.applyDialogue(b.Dialogue)
		m.noteOfferHeld(b.Dialogue)
	case *pb.Event_Quest:
		m.applyQuestEvent(e)
	case *pb.Event_Directions:
		m.applyDirections(b.Directions)
	case *pb.Event_Rekindle:
		m.applyRekindle(b.Rekindle)
	case *pb.Event_WorldEvent:
		m.applyWorldEvent(b.WorldEvent, e.GetGameTimeMs())
	case *pb.Event_InstanceOpened, *pb.Event_InstanceEnded, *pb.Event_InstanceClosing, *pb.Event_InstanceCurrent, *pb.Event_RoundStarted, *pb.Event_RoundResolved:
		m.applyInstanceEvent(e)
	case *pb.Event_CharacterSheet, *pb.Event_ItemFacts:
		m.applySheetEvent(e)
	case *pb.Event_CombatState, *pb.Event_AttackBegan, *pb.Event_PlaceChanged, *pb.Event_ObjectiveHints, *pb.Event_LevelUp, *pb.Event_HandIn:
		m.applyLegibleEvent(e)
	default:
		m.applyCombatEvent(e)
	}
}

func (m *Model) remember(e *pb.EntityState) {
	if e.GetName() != "" {
		m.names[e.GetId()] = e.GetName()
	}
}

// entity finds a non-self entity in view or in the group.
func (m *Model) entity(id string) *pb.EntityState {
	if en := m.Entities[id]; en != nil {
		return en
	}
	if g := m.Group[id]; g != nil {
		return g.Entity
	}
	return nil
}

func (m *Model) combat(c *pb.Combat) {
	hp := func(f func(hp, max int64) int64) {
		if c.GetTarget() == m.Self.ID {
			m.Self.HP = f(m.Self.HP, m.Self.MaxHP)
		} else if en := m.entity(c.GetTarget()); en != nil {
			en.Hp = f(en.Hp, en.MaxHp)
		}
	}
	switch c.GetKind() {
	case pb.CombatKind_COMBAT_KIND_HIT:
		hp(func(h, _ int64) int64 { return max(h-c.GetAmount(), 0) })
	case pb.CombatKind_COMBAT_KIND_DEATH:
		hp(func(int64, int64) int64 { return 0 })
		if c.GetTarget() == m.Self.ID {
			m.Self.Dead = true
		} else if en := m.entity(c.GetTarget()); en != nil {
			en.Dead = true
		}
		delete(m.TargetEffects, c.GetTarget())
		// Nothing else is inferred from a death: the server says when the
		// target is cleared (target_cleared, then auto_attack_changed off).
	case pb.CombatKind_COMBAT_KIND_HEAL:
		hp(func(h, mx int64) int64 { return min(h+c.GetAmount(), mx) })
	}
}

// EntityIDs lists the ids of the entities in view, sorted.
func (m *Model) EntityIDs() []string { return sortedKeys(m.Entities) }

// DropIDs lists the ids of the drops, sorted.
func (m *Model) DropIDs() []string { return sortedKeys(m.Drops) }

// EncounterIDs lists the ids of the open encounters, sorted.
func (m *Model) EncounterIDs() []string { return sortedKeys(m.Encounters) }

// GroupIDs lists the ids of the group members, sorted.
func (m *Model) GroupIDs() []string { return sortedKeys(m.Group) }

func sortedKeys[V any](mp map[string]V) []string {
	ids := make([]string, 0, len(mp))
	for id := range mp {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func clonePos(p *pb.Pos) *pb.Pos { return &pb.Pos{X: p.GetX(), Y: p.GetY(), Z: p.GetZ()} }

// clonePosOrNil is clonePos for a place that may be unset: nil stays nil.
func clonePosOrNil(p *pb.Pos) *pb.Pos {
	if p == nil {
		return nil
	}
	return clonePos(p)
}

func cloneEntity(e *pb.EntityState) *pb.EntityState {
	return &pb.EntityState{Id: e.GetId(), Kind: e.GetKind(), Name: e.GetName(), Pos: clonePos(e.GetPos()),
		Hp: e.GetHp(), MaxHp: e.GetMaxHp(), Level: e.GetLevel(), Dead: e.GetDead(), Rare: e.GetRare(), Owner: e.GetOwner(), Target: e.GetTarget(), Con: e.GetCon(),
		Class: e.GetClass(), Appearance: e.GetAppearance(), Held: cloneHeld(e.GetHeld()), VisibleGear: cloneGear(e.GetVisibleGear()), Afk: e.GetAfk(), Hidden: e.GetHidden(), Title: e.GetTitle(), Control: e.GetControl(),
		BodyType: e.GetBodyType(), HairStyle: e.GetHairStyle(), HairColour: e.GetHairColour()}
}

// cloneHeld and cloneGear copy what a figure holds and wears. A nil stays nil: an
// older server sends no look, and "plain clothes" is said only of an empty block
// that is present.
func cloneHeld(h *pb.HeldForms) *pb.HeldForms {
	if h == nil {
		return nil
	}
	return proto.Clone(h).(*pb.HeldForms)
}

func cloneGear(g *pb.VisibleGear) *pb.VisibleGear {
	if g == nil {
		return nil
	}
	return proto.Clone(g).(*pb.VisibleGear)
}

func cloneCompanion(c *pb.CompanionState) *pb.CompanionState {
	if c == nil {
		return nil
	}
	return &pb.CompanionState{Stage: c.GetStage(), Unlocked: c.GetUnlocked(), Role: c.GetRole(), Stance: c.GetStance(),
		Summoned: c.GetSummoned(), Present: c.GetPresent(), Id: c.GetId(), Order: c.GetOrder()}
}
