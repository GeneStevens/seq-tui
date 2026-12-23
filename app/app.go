package app

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GeneStevens/seq-tui/client"
	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	"github.com/GeneStevens/seq-tui/sessionlog"
	"github.com/GeneStevens/seq/agentkit"
)

const (
	commandTimeout = 5 * time.Second
	redraw         = 250 * time.Millisecond
	retryEvery     = 2 * time.Second
	pingEvery      = 8 // redraws between pings: every two seconds
)

// App is the Bubble Tea model. The game state lives in the client's model; App
// holds only what the screen needs besides it.
type App struct {
	sess *client.Session

	w, h     int
	view     screen.View
	watch    <-chan struct{}
	lastTick time.Time
	lastN    uint64
	// paint is what the program keeps so that it draws once for what changed,
	// not once for each message it is sent (D89, T4): see Update and View.
	paint      paintState
	retrying   bool
	pings      int
	menu       *screen.Menu   // the instance menu, nil when closed
	askSeq     int            // numbers the menu's asks, so a late answer to an old one is dropped
	slots      *screen.Slots  // the slot screen, nil when closed
	create     *screen.Create // character creation, nil once a character is chosen
	picker     *screen.Picker // the character picker, nil once a character is chosen or made
	refreshing bool           // a refresh of the picker's list is out
	refreshed  time.Time      // when the picker's list was last asked for
	back       *screen.Picker // the picker the creation screen came from (Esc goes back)
	want       string         // a character made but not chosen: the next list chooses it
	inLine     string         // a character the server holds in the login queue as the program opens: Init waits on its select
	char       bool           // the character view is open (C)
	traders    *screen.Traders
	trade      *screen.TradeUI
	talk       *screen.Talk // the conversation, nil when closed
	board      *screen.Board
	cons       *screen.ContractsUI
	role       *screen.Role       // the choice of the recruit's role, nil when closed
	dirs       *screen.Dirs       // the guard's list of directions, nil when closed (D203)
	rekindle   *screen.Rekindle   // the Rekindling preview, nil when closed (D234)
	items      *screen.ItemUI     // a linked item's details, or the links to choose from, nil when closed (D206)
	duo        *client.Duo        // the second character on a stance, nil when there is none
	toDuo      bool               // the helper keys talk to it, not to the house companion
	focus      bool               // directing the second character: the keys and the screen are its (D56)
	focusCmd   bool               // a command went to it since the focus changed
	draftAlt   Draft              // the other character's plan while its focus is away
	overview   bool               // the whole-zone map
	dale       bool               // the large map's page of the whole dale (Shift+M), while overview
	daleAsked  bool               // the whole dale was asked for this session (it is sent only when asked)
	shownAt    time.Time          // when a card last asked the server to show someone (at most one a second)
	line       *screen.Line       // the command line, nil when closed
	soc        *screen.SocialUI   // the Social screen, nil when closed
	ses        *screen.SessionsUI // the sessions view, nil when closed
	quest      *screen.QuestUI    // the quest chain screen, nil when closed
	replay     *replay            // a recording drawn in place of the screen, nil when none
	mouse      mouseState         // the pointer, the zoom, the card and the sidebar (D77, D78)
	approach   *approach          // the thing an Option-click is closing in on (D109), nil when none
	log        *sessionlog.Log    // this session's own log, nil when recording is off
	stopTold   bool               // the recording's stop has been put in the event log
	logRoot    string             // the directory of the player's session logs
	bannerN    int                // the announcement the banner is for, and when it came
	bannerAt   time.Time
	inviteN    int // the invitation the prompt is for, and when it came
	inviteAt   time.Time
	gameAt     time.Time // when the model's game time last moved
	gameMs     int64
	draft      Draft // the plan being built in a turn-based instance
	Err        error // why the program ended, if it ended badly

	// Clock tells the time the screen's countdowns and "heard ago" read; nil is
	// the wall clock. A scenario sets it to its server's clock.
	Clock func() time.Time

	// Bell rings the terminal's bell when a mob begins attacking the character
	// (D75). It is off by default.
	Bell   bool
	alerts int // the alerts the bell has rung for

	// NoMouse stops the program asking the terminal for mouse reports (D77).
	NoMouse bool

	// LogLabel, if set, is what the sessions view says of where the logs live,
	// in place of the directory (a scenario's is a temporary one).
	LogLabel string

	chat     chatState  // chat on the screen: the drawer, the toast, the bubbles (D101)
	walk     *walkState // hold-to-walk: the keys down, the intents, the predicted mark
	keys     int        // key presses handled, and commands sent and answered: what a scenario waits on
	inflight int
	// travelNote is the ferry acknowledgement on the status line, held until the
	// walked-away close that the trip causes has passed over it.
	travelNote string
}

// New returns the program's model for a session that has logged in.
func New(sess *client.Session) *App {
	return &App{sess: sess, w: screen.MinWidth, h: screen.MinHeight, view: screen.View{Conn: screen.ConnOnline}, walk: newWalkState()}
}

// NewCreator returns the program's model for a session that is connected and
// has not chosen a character: it opens on the creation screen, and plays the
// character once it is made.
func NewCreator(sess *client.Session) *App {
	a := New(sess)
	a.create = &screen.Create{}
	return a
}

type (
	changedMsg struct{}
	redrawMsg  struct{}
	resultMsg  struct {
		note string
		bad  bool
		// planSent: the note is the receipt for the plan of this round and edit.
		planSent  bool
		planRound uint64
		planVer   int
		// talk: the talk was taken; open the conversation with this NPC.
		talk string
		// quiet: the answer to a request that shows nothing. after runs on the
		// program; clearInvite drops the invitation the prompt shows.
		quiet       bool
		after       func(*App)
		clearInvite bool
		// travel: the note acknowledges a ferry trip. A trader the trip leaves out
		// of reach closes without replacing it.
		travel bool
	}
	reconnected struct{ err error }
	// created answers a character creation: err is nil when the character was
	// made and chosen. id is the character made when only the choosing failed.
	created struct {
		err error
		id  string
	}
	// bodyChanged answers the owner's change of a character's body.
	bodyChanged struct{ err error }
	// hairChanged answers the owner's change of a character's hair (SW-056).
	hairChanged struct{ err error }
)

// now is the time the screen reads.
func (a *App) now() time.Time {
	if a.Clock != nil {
		return a.Clock()
	}
	return time.Now()
}

func (a *App) Init() tea.Cmd {
	a.watch = a.sess.Changed()
	a.sess.View(func(m *model.Model) { a.chat.seen, a.chat.init = m.Social.ChatN, true })
	a.observe()
	a.refreshed = a.now() // the picker's list is fresh as the program opens
	var wait tea.Cmd
	if a.inLine != "" {
		wait = a.pickCmd(a.inLine)
	}
	return tea.Batch(a.waitChange(), tea.Tick(redraw, func(time.Time) tea.Msg { return redrawMsg{} }), wait)
}

func (a *App) waitChange() tea.Cmd {
	ch := a.watch
	return func() tea.Msg { <-ch; return changedMsg{} }
}

// observe notes when the server's clock last moved: the "last tick" on the
// status line.
func (a *App) observe() {
	a.sess.View(func(m *model.Model) {
		if !a.view.HasTick || m.Heard != a.lastN {
			a.lastTick, a.lastN, a.view.HasTick = a.now(), m.Heard, true
		}
		a.noteLog(m)
		if m.GameTimeMs != a.gameMs {
			a.gameMs, a.gameAt = m.GameTimeMs, a.now()
		}
	})
}

// paintState says whether the screen must be drawn again, and what was last
// drawn. A message changes the screen unless it is the pointer coming to rest
// on the cell it was already on, so only that kind is let through without a
// repaint (a motion is sent for every cell the pointer crosses, and a terminal
// sends many for each).
type paintState struct {
	dirty     bool // something changed since the last View
	shown     tea.View
	haveShown bool
	// hitsStale: what the map's last drawing recorded of where things are is
	// older than the last message, or was made for another size.
	hitsStale bool
	hitsW     int
	hitsH     int
	draws     int // how many times the screen has been drawn, by View or for a click
}

// Update handles a message. Whatever it is, the next View draws the screen
// again, unless the message cannot have changed it.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	a.chat.marks.Merge(a.mouse.hits.Seen) // what the last drawing showed is read
	if a.restsOnTheSameCell(msg) {
		return a.update(msg)
	}
	a.paint.dirty = true
	if _, ok := msg.(tea.MouseMsg); ok {
		// A click is read against the screen the player sees, which is the last
		// one drawn: its geometry goes stale once the click is handled.
		defer func() { a.paint.hitsStale = true }()
		return a.update(msg)
	}
	a.paint.hitsStale = true
	return a.update(msg)
}

// restsOnTheSameCell says msg is a pointer motion that leaves the hovered cell
// and the Alt key as they were: nothing on the screen depends on it (T4).
func (a *App) restsOnTheSameCell(msg tea.Msg) bool {
	mv, ok := msg.(tea.MouseMotionMsg)
	if !ok || a.replay != nil {
		return ok
	}
	h := a.mouse.hover
	mo := mv.Mouse()
	return h != nil && h.X == mo.X && h.Y == mo.Y && a.mouse.alt == mo.Mod.Contains(tea.ModAlt)
}

func (a *App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
	case redrawMsg:
		cmds := []tea.Cmd{tea.Tick(redraw, func(time.Time) tea.Msg { return redrawMsg{} })}
		if a.pings++; a.pings%pingEvery == 0 {
			cmds = append(cmds, a.ping)
		}
		cmds = append(cmds, a.walkTick(), a.approachTick(), a.pickerTick())
		return a, tea.Batch(cmds...)
	case frameMsg:
		return a, a.walkFrame()
	case tea.KeyboardEnhancementsMsg:
		a.walk.w.Releases = msg.SupportsEventTypes()
	case tea.BlurMsg:
		return a, a.stopWalking()
	case tea.KeyReleaseMsg:
		a.keys++
		if MoveKey(msg.String()) {
			return a, a.walkRelease(msg.String())
		}
	case changedMsg:
		a.watch = a.sess.Changed() // before reading, so no change is missed
		a.observe()
		cmds := []tea.Cmd{a.waitChange()}
		cmds = append(cmds, a.walkTick())
		a.sess.View(a.watchInvite)
		a.sess.View(a.watchBanner)
		a.sess.View(a.watchChat)
		a.sess.View(func(m *model.Model) {
			m.SetClosingAt(a.now()) // a close's countdown runs on the clock the screen reads
			a.walkedAway(m)
			if a.ring(m) {
				cmds = append(cmds, tea.Raw("\a"))
			}
		})
		if closed, _ := a.sess.Closed(); closed {
			if a.sess.LoggedOut() {
				a.view.Conn = screen.ConnLoggedOut
				a.closeWalk()
				return a, tea.Quit
			}
			a.view.Conn = screen.ConnReconnecting
			a.sess.View(func(m *model.Model) { a.view.Cut = m.Cut })
			if !a.retrying {
				a.retrying = true
				cmds = append(cmds, a.reconnect(0))
			}
		}
		return a, tea.Batch(cmds...)
	case reconnected:
		if msg.err != nil {
			a.view.Conn, a.view.Notice, a.view.NoticeBad = screen.ConnReconnecting, "reconnect failed: "+msg.err.Error(), true
			a.sess.View(func(m *model.Model) {
				if a.view.Cut = m.Cut; m.Cut != "" {
					a.view.Notice = m.Cut // the server's words, not the toolkit's
				}
			})
			return a, a.reconnect(retryEvery)
		}
		a.retrying, a.view.Conn, a.view.Notice, a.view.NoticeBad = false, screen.ConnOnline, "reconnected", false
		a.view.Cut = ""
		a.sess.View(func(m *model.Model) { m.ClearCut() })
	case sessionsLoaded, logLoaded:
		a.sessionsMsg(msg)
	case Probe:
		msg.Fn(a)
		close(msg.Done)
	case picked:
		return a, a.pickedMsg(msg)
	case listed:
		a.listedMsg(msg)
	case created:
		a.inflight--
		switch {
		case msg.err == nil:
			a.create, a.back = nil, nil
			a.view.Notice, a.view.NoticeBad = "", false
		case msg.id != "":
			return a, a.madeNotChosen(msg)
		default:
			a.create.Busy, a.create.Err = false, createError(msg.err)
		}
	case bodyChanged:
		return a, a.bodyChangedMsg(msg)
	case hairChanged:
		return a, a.hairChangedMsg(msg)
	case resultMsg:
		a.inflight--
		if msg.quiet {
			return a, nil
		}
		a.view.Notice, a.view.NoticeBad = msg.note, msg.bad
		a.travelNote = ""
		if msg.travel {
			a.travelNote = msg.note
		}
		if msg.clearInvite {
			a.sess.View(func(m *model.Model) { m.ClearInvite() })
		}
		if msg.after != nil {
			msg.after(a)
		}
		if msg.talk != "" {
			a.talk, a.dirs = &screen.Talk{NPC: msg.talk}, nil
		}
		if msg.planSent && msg.planRound == a.draft.Round && msg.planVer == a.draft.Ver {
			a.draft.Sent = true
		}
	case tea.MouseMsg:
		a.keys++
		return a.onMouse(msg)
	case tea.KeyPressMsg:
		a.keys++
		a.mouse.alt = false // a key press: Alt held for the mouse is not known any more
		if a.line != nil && !a.view.Help {
			return a.lineKey(msg)
		}
		return a.key(msg.String())
	}
	return a, nil
}

// ping asks the server for a pong; a failure shows as a closed connection.
func (a *App) ping() tea.Msg {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	_ = a.sess.Ping(ctx)
	return nil
}

func (a *App) reconnect(after time.Duration) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(after)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return reconnected{a.sess.Reconnect(ctx)}
	}
}

// sync drops a plan that belongs to a round that is over: a new round has
// opened, or the character is no longer in a round.
func (a *App) sync(m *model.Model) {
	switch {
	case m.Round == nil:
		if a.draft.Round != 0 || len(a.draft.Steps) > 0 {
			a.draft = Draft{Ver: a.draft.Ver + 1}
		}
	case m.Round.Open && m.Round.Number != a.draft.Round:
		a.draft = Draft{Round: m.Round.Number, Ver: a.draft.Ver + 1}
	}
}

func (a *App) key(k string) (tea.Model, tea.Cmd) {
	var act Action
	a.checkFocus()
	a.sess.View(func(m *model.Model) { m.ClearBanner() }) // a key dismisses a server announcement
	a.focusSess().View(func(m *model.Model) {
		a.sync(m)
		switch {
		case a.view.Help:
			act = a.helpKey(k, m)
		case k == "?":
			act = Action{Kind: ToggleHelp} // the help opens over every view
		case a.replay != nil:
			act = a.replayKey(k)
		case a.items != nil:
			act = a.itemKey(k, m)
		case a.chat.card != nil:
			act = a.personKey(k, m)
		case a.ses != nil:
			act = a.sessionsKey(k)
		case a.picker != nil:
			act = a.pickerKey(k, m)
		case a.create != nil:
			act = a.createKey(k, m)
		case a.soc != nil:
			act = a.socialKey(k, m)
		case a.sideKey(k, &act):
		case a.talk != nil:
			act = a.talkKey(k, m)
		case a.board != nil:
			act = a.boardKey(k, m)
		case a.role != nil:
			act = a.roleKey(k, m)
		case a.dirs != nil:
			act = a.dirsKey(k, m)
		case a.rekindle != nil:
			act = a.rekindleKey(k)
		case a.quest != nil:
			act = a.questKey(k, m)
		case a.cons != nil:
			act = a.contractsKey(k, m)
		case a.overview:
			act = a.overviewKey(k, m)
		case a.slots != nil:
			act = a.slotKey(k, m)
			if act.Kind == SetSlot && m.TurnBased() {
				// Between rounds a slot changes by the plan (D50).
				step := act
				act = Action{Kind: PlanAdd, Step: &step}
			}
		case a.char:
			act = a.charKey(k, m)
		case a.traders != nil:
			act = a.tradersKey(k, m)
		case a.trade != nil:
			act = a.tradeKey(k, m)
		case a.menu != nil:
			act = a.menuKey(k, m)
		case a.nameKey(k, &act):
		case a.drawer() && a.drawerKey(k, &act):
		case k == "esc" && a.approach != nil:
			act = Action{Kind: Stop} // Esc ends an approach first
		case k == "esc" && a.mouse.card != "":
			act = Action{Kind: CloseCard}
		case k == "L":
			act = lookAction(m, a.mouse.cursor)
		case m.Social.Invite != nil && (k == "y" || k == "n"):
			act = Action{Kind: SocialDo, ID: map[bool]string{true: "accept", false: "decline"}[k == "y"], Note: m.Social.Invite.From}
		case partyKey(k) >= 0:
			act = inPlan(m, targetPartyAction(m, partyKey(k)))
		case k == "x":
			act = a.focusAction()
		case helperKey(k):
			act = a.helperAction(k, m)
		case m.TurnBased():
			act = TurnKey(k, m, &a.draft)
		case MoveKey(k):
			act = Action{Kind: WalkKey, Note: k}
		default:
			act = Plan(k, m)
		}
		if act.Kind == WalkTo {
			act = a.walkToAction(m)
		}
	})
	return a.do(act)
}

// do carries out what a key or a click meant: it changes the screen's state, or
// sends the intent, and the server decides whether it is allowed.
func (a *App) do(act Action) (tea.Model, tea.Cmd) {
	a.view.Notice, a.view.NoticeBad = "", false
	if ap := a.approach; ap != nil {
		switch act.Kind {
		case Move, WalkKey, Stop, Release, Logout, OpenInstance, UseDoor, Quit, Talk, Loot:
			a.approach = nil // a key or a click that goes elsewhere ends the approach
		case Target:
			if act.ID != ap.id {
				a.approach = nil
			}
		}
	}
	if act.Kind == Approach && a.focus {
		act = Action{Kind: Move, X: act.X, Y: act.Y} // the second character is walked, not followed
	}
	switch act.Kind {
	case Approach:
		var cmd tea.Cmd
		a.sess.View(func(m *model.Model) { cmd = a.startApproach(m, act) })
		return a, cmd
	case Quit:
		a.closeWalk()
		return a, tea.Quit
	case WalkKey:
		return a, a.walkKey(act.Note)
	case ZoomMap:
		a.zoomMap(act.Count)
	case ToggleLabels:
		a.mouse.labels = !a.mouse.labels
		a.view.Notice = map[bool]string{true: "labels on: everything on the map is named (Ctrl+A turns them off)", false: "labels off"}[a.mouse.labels]
	case CloseCard:
		a.mouse.card = ""
	case Look:
		a.mouse.card, a.mouse.look = act.ID, act.ID
	case MoveCursor:
		a.moveCursor(act.Note)
	case SelectSide:
		sb := a.activeSide()
		sb.Tab, sb.Discard = min(max(act.Count, 0), screen.Tabs-1), nil // a click on a tab drops a discard question
	case ScrollLog:
		a.scrollLog(act)
	case ScrollSide:
		sb := a.activeSide()
		sb.Scroll[sb.Tab] = max(sb.Scroll[sb.Tab]+act.Count, 0)
	case ToggleHelp:
		a.view.Help, a.view.HelpPage, a.view.HelpScroll = true, 0, 0
	case ToggleVerbose:
		a.view.Verbose = !a.view.Verbose
	case OpenMenu:
		a.menu = &screen.Menu{}
		offers := false
		a.sess.View(func(m *model.Model) { offers = m.CopyPreset() != nil })
		if offers { // the charges are the server's to say (D279.5)
			a.inflight++
			return a, a.send(Action{Kind: AskCharges})
		}
	case OpenSlots:
		a.slots = &screen.Slots{}
	case OpenInventory:
		a.char = true
		a.sess.View(func(m *model.Model) {
			// It opens on the bags when they hold anything: the way to wear a find.
			sb := &a.mouse.charTab
			*sb = screen.Sidebar{}
			if len(m.Self.Inventory) > 0 {
				sb.Tab = screen.TabBags
			}
		})
	case OpenTraders:
		a.char, a.traders = false, &screen.Traders{}
	case OpenTradersAt:
		a.talk = nil
		a.sess.View(func(m *model.Model) {
			a.traders = &screen.Traders{Sel: max(tradersAt(m, act.NPC), 0), Open: true, NPC: act.NPC}
		})
	case OpenBoard:
		a.talk, a.board = nil, &screen.Board{NPC: act.NPC, Pane: act.Count}
	case OpenContracts:
		a.cons = &screen.ContractsUI{}
	case OpenOverview:
		a.overview, a.dale, a.mouse.card = true, false, ""
	case OpenDale:
		a.overview, a.dale, a.mouse.card = true, true, ""
		if !a.daleAsked {
			// Sent only when asked, and the same until the zones change: once a session.
			a.daleAsked = true
			a.inflight++
			return a, a.send(Action{Kind: AskDale})
		}
	case OpenQuest:
		a.quest = &screen.QuestUI{}
	case OpenLine:
		a.line = &screen.Line{Text: "/"}
	case ShowItems:
		id := act.ID
		if id == "" {
			var note string
			a.refresh() // the links drawn in the chat, before the model is held
			a.sess.View(func(m *model.Model) { id, note = a.showItems(m) })
			if id == "" {
				a.view.Notice = note
				return a, nil
			}
		}
		a.inflight++
		return a, a.send(Action{Kind: SocialDo, ID: "itemdetails", Note: id})
	case LinkItem:
		a.sess.View(func(m *model.Model) { a.view.Notice, a.view.NoticeBad = a.linkItem(m, act.ID) })
	case ToggleDrawer, PanelTab, SelectPanel, ReplyLine, NameStep, OpenPerson, PersonDo, PersonClose:
		return a.chatDo(act)
	case OpenSessions:
		return a, a.openSessions()
	case SessionsDo:
		return a, a.sessionsDo(act)
	case SocialDo:
		a.inflight++
		return a, a.send(act)
	case OpenDirections:
		a.talk, a.dirs = nil, &screen.Dirs{NPC: act.NPC}
		a.inflight++
		return a, a.send(act)
	case OpenRole:
		a.talk, a.role = nil, &screen.Role{NPC: act.NPC}
		a.sess.View(func(m *model.Model) {
			a.role.Sel = max(slices.Index(agentkit.CompanionRoles, m.Companion().GetRole()), 0)
		})
	case Focus:
		cmd := a.stopWalking() // the Stop goes to the character that was walking
		a.setFocus(!a.focus)
		if a.focus {
			a.view.Notice = "directing " + a.duoName() + ": X back, Z its stance"
		} else {
			a.view.Notice = "you are back on your own character"
		}
		return a, cmd
	case DuoSummon, DuoDismiss, DuoStance, DuoOrder:
		cmd, note := a.duoDo(act)
		a.view.Notice = note
		return a, cmd
	case OpenTrade:
		a.char, a.trade = false, &screen.TradeUI{}
		a.sess.View(func(m *model.Model) { a.trade.Who = askerIndex(m) })
	case PlanAdd:
		if why := a.draft.Add(*act.Step); why != "" {
			a.view.Notice, a.view.NoticeBad = why, true
		} else if act.Step.Kind == SetSlot {
			a.view.Notice = "slot change added to the plan: Esc closes this, Enter submits the plan"
		}
	case PlanUndo:
		if !a.draft.Undo() {
			a.view.Notice = "the plan is empty"
		}
	case PlanClear:
		if !a.draft.Clear() {
			a.view.Notice = "the plan is empty"
		}
	case None:
		a.view.Notice = act.Note
	case PickCharacter:
		a.picker.Busy, a.picker.Err = true, ""
		a.inflight++
		return a, a.pickCmd(act.ID)
	case CreateCharacter:
		a.create.Busy, a.create.Err = true, ""
		a.inflight++
		return a, a.createCmd(act.Note, act.ID, act.Body, act.HairStyle, act.HairColour)
	case ChangeBody:
		a.picker.Busy, a.picker.Changing, a.picker.Err, a.picker.Confirm = true, true, "", false
		a.inflight++
		return a, a.changeBodyCmd(act.ID, act.Body)
	case ChangeHair:
		a.picker.Busy, a.picker.ChangingHair, a.picker.Err, a.picker.Hair = true, true, "", nil
		a.inflight++
		return a, a.changeHairCmd(act.ID, act.HairStyle, act.HairColour)
	case Logout:
		if a.focus {
			a.view.Notice = "X gives you back to yourself first: O logs yourself out"
			return a, nil
		}
		a.inflight++
		return a, a.send(act)
	default:
		if a.focus {
			act.For, a.focusCmd = a.duo.Character(), true
			a.duo.SetDirected(true)
		}
		if act.Kind == PlanSubmit {
			act.Round, act.Ver, act.Steps = a.draft.Round, a.draft.Ver, a.draft.Agent()
		}
		a.inflight++
		return a, a.send(act)
	}
	return a, nil
}

// menuKey handles a key while the instance menu is open.
func (a *App) menuKey(k string, m *model.Model) Action {
	n := len(m.Presets)
	switch k {
	case "up", "w", "k":
		a.menu.Sel, a.menu.Asking, a.menu.Confirm = max(a.menu.Sel-1, 0), false, ""
	case "down", "s", "j":
		a.menu.Sel, a.menu.Asking, a.menu.Confirm = min(a.menu.Sel+1, max(n-1, 0)), false, ""
	case "esc", "i", "q":
		if a.menu.Asking || a.menu.Confirm != "" {
			a.menu.Asking, a.menu.Confirm = false, "" // takes the open back; the menu stays
			return Action{}
		}
		a.menu = nil
	case "ctrl+c":
		return Action{Kind: Quit}
	case "l":
		if !m.HoldsPlace() {
			return Action{Note: "you hold no place in an instance"}
		}
		a.menu = nil
		return Action{Kind: LeaveInstance}
	case "c":
		switch {
		case m.CanClose():
			a.menu = nil
			return Action{Kind: CloseInstance}
		case m.HoldsPlace():
			return Action{Note: "only your group's leader can close the instance"}
		}
		return Action{Note: "you hold no place in an instance"}
	case "r":
		return a.returnToCopy(m)
	case "enter", "space", " ":
		copySel := a.menu.Sel < n && m.Presets[a.menu.Sel].GetKind() == model.CopyKind
		switch {
		case a.menu.Sel >= n:
			return Action{Note: "this zone offers no instances"}
		case copySel && a.menu.Confirm == "" && !a.menu.Asking && m.Replacing != nil && m.Replacing.CopyCharges <= 0:
			return Action{Note: m.Replacing.ChargeLine(a.now())} // nothing to spend: it opens nothing
		case a.menu.Confirm != "": // the line was read: open it
			id := m.Presets[a.menu.Sel].GetId()
			a.menu = nil
			return Action{Kind: OpenInstance, ID: id}
		case a.menu.Asking:
			return Action{}
		}
		a.menu.Asking = true
		a.askSeq++
		return Action{Kind: AskReplace, ID: m.Presets[a.menu.Sel].GetId(), Count: a.askSeq}
	default:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
			if i := int(k[0] - '1'); i < n {
				a.menu.Sel, a.menu.Asking, a.menu.Confirm = i, false, ""
			}
		}
	}
	return Action{}
}

// send sends the intent for act and waits for the server's answer, which
// becomes the notice on the status line.
func (a *App) send(act Action) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		if act.For != "" {
			ctx = client.Directing(ctx, act.For)
		}
		hadTarget := true
		if act.For == "" {
			a.sess.View(func(m *model.Model) { hadTarget = m.Self.Target != "" })
		}
		var (
			id    string
			err   error
			what  string
			extra string // what to add to an "ok": the second character's refusal of a door
		)
		switch act.Kind {
		case SocialDo:
			return a.socialSend(ctx, act)
		case AskDale:
			if err := a.sess.RegionMap(ctx); err != nil {
				return resultMsg{note: "the whole dale: " + err.Error(), bad: true, after: func(a *App) { a.daleAsked = false }}
			}
			return resultMsg{quiet: true}
		case Move:
			what = "move"
			id, err = a.sess.Move(ctx, act.X, act.Y)
		case Target:
			what = "target"
			id, err = a.sess.Target(ctx, act.ID)
		case Attack:
			what = "attack"
			id, err = a.sess.Attack(ctx, act.On)
		case AutoRetaliate:
			what = "auto-retaliate"
			id, err = a.sess.AutoRetaliate(ctx, act.On)
		case Loot:
			what = "loot"
			id, err = a.sess.Loot(ctx, act.ID)
		case UseDoor:
			what = "use door"
			id, err = a.sess.UseDoor(ctx, act.ID)
			if err == nil && a.duo != nil && act.For == "" {
				// The second character takes the same door; the server decides.
				space := ""
				a.sess.View(func(m *model.Model) { space = m.Space })
				if why := a.duo.UseDoor(ctx, act.ID, space); why != "" {
					extra = "; second character: " + why
				}
			}
		case Release:
			what = "release"
			id, err = a.sess.Release(ctx)
		case UseAbility:
			what = act.Note
			if what == "" {
				what = "ability"
			}
			id, err = a.sess.UseAbility(ctx, act.Slot, act.ID)
		case SetSlot:
			what = fmt.Sprintf("slot %d", act.Slot)
			id, err = a.sess.SetSlot(ctx, act.Slot, act.ID)
		case QuestDismiss:
			what = "dismiss quest"
			id, err = a.sess.QuestDismiss(ctx, "")
		case Stop:
			what = "stop"
			id, err = a.sess.Stop(ctx)
		case AskCharges:
			a.askReplace(ctx, "")
			return resultMsg{quiet: true} // the menu shows the charges the answer carries
		case AskReplace:
			// A dry run first: when the player holds an instance, the menu says what
			// opening this would do to it, and Enter then opens it. With none, it opens.
			if msg, ok := a.askOpen(ctx, act); ok {
				return msg
			}
			act.Kind = OpenInstance
			fallthrough
		case OpenInstance:
			what = "open instance"
			id, err = a.sess.OpenInstance(ctx, act.ID)
		case LeaveInstance:
			what = "leave instance"
			id, err = a.sess.LeaveInstance(ctx)
		case CloseInstance:
			what = "close instance"
			id, err = a.sess.CloseInstance(ctx)
		case PlanSubmit:
			what = "plan"
			id, err = a.sess.SubmitPlan(ctx, act.Steps...)
		case Talk, ContractAccept, ContractTurnIn, ContractAbandon, OpenDirections, ChooseDirection, SetDestination, ClearDestination:
			what, id, err = a.people(ctx, act)
		case CompanionSummon, CompanionDismiss, CompanionStance, CompanionRole, CompanionOrder:
			what, id, err = a.companion(ctx, act)
		case Equip, Unequip, UseItem, DiscardItem, BankExpand, Travel, Buy, Sell, SellJunk, Train, Bind, BankDeposit, BankWithdraw, TradeOpen, TradeAdd, TradeCrowns, TradeRemove, TradeConfirm, TradeCancel:
			what, id, err = a.economy(ctx, act)
		case Logout:
			if a.duo != nil && a.duo.Active() {
				_ = a.duo.Dismiss(ctx)
			}
			if err := a.sess.Logout(ctx); err != nil {
				return resultMsg{note: "logout failed: " + err.Error(), bad: true}
			}
			return resultMsg{note: "logging out…"}
		}
		// A refused ask for directions leaves the list for the guard's talk screen,
		// with the reason on it.
		back := ""
		if act.Kind == OpenDirections || act.Kind == ChooseDirection {
			back = act.NPC
		}
		if err != nil {
			return resultMsg{note: what + " not sent: " + err.Error(), bad: true, talk: back}
		}
		st, err := a.sess.Result(ctx, id)
		switch {
		case err != nil:
			return resultMsg{note: what + ": " + err.Error(), bad: true, talk: back}
		case st.State == model.IntentDenied:
			return resultMsg{note: deniedWords(st), bad: true, talk: back} // the server's line, with no internal prefix
		case st.Unknown && act.Kind == PlanSubmit:
			return resultMsg{note: "plan: already applied (result unknown)", planSent: true, planRound: act.Round, planVer: act.Ver}
		case st.Unknown:
			return resultMsg{note: what + ": already applied (result unknown)"}
		case act.Kind == PlanSubmit:
			return resultMsg{note: "plan accepted, counts even if you disconnect", planSent: true, planRound: act.Round, planVer: act.Ver}
		case act.Kind == OpenInstance:
			return resultMsg{note: "instance requested; the log says when it is open", after: func(a *App) { a.menu = nil }}
		case act.Kind == LeaveInstance:
			return resultMsg{note: "you gave up your place in the instance", after: func(a *App) { a.sess.View(func(m *model.Model) { m.GaveUpPlace() }) }}
		case act.Kind == CloseInstance:
			return resultMsg{note: "closing the instance: a 60 s countdown has started"}
		case act.Kind == Talk:
			note := what + " ok"
			if act.Hint != "" {
				note += ". " + act.Hint
			}
			return resultMsg{note: note, talk: act.NPC}
		case act.Kind == OpenDirections:
			return resultMsg{quiet: true} // the list is on the screen
		case act.Kind == ChooseDirection:
			return resultMsg{note: "destination marked: " + act.Note, talk: act.NPC} // the guard's answer is on the talk screen
		case act.Kind == SetDestination:
			return resultMsg{note: "destination marked; Shift+X clears it"}
		case act.Kind == QuestDismiss:
			return resultMsg{note: "quest chain dismissed for good; it will not be offered again"}
		case !hadTarget && act.For == "" && act.ID == "" && (act.Kind == Attack && act.On || act.Kind == UseAbility):
			// With no target the server picks what is attacking the character (D66).
			if name := a.sess.Picked(ctx); name != "" {
				return resultMsg{note: what + " ok: the server picked " + name + " as your target"}
			}
		}
		return resultMsg{note: what + " ok" + extra, travel: act.Kind == Travel}
	}
}

// render draws the screen at w x h; since is how long ago the server was last
// heard.
func (a *App) render(w, h int, since time.Duration, st screen.Styler) string {
	if a.replay != nil {
		return a.replayView(w, h, st)
	}
	v := a.view
	v.Since = since
	var out string
	v.Menu, v.Slots, v.Create, v.Picker, v.Now = a.menu, a.slots, a.create, a.picker, a.now()
	v.Char, v.Traders, v.Trade = a.char, a.traders, a.trade
	v.Talk, v.Board, v.Contracts, v.Overview, v.Role, v.Dirs, v.Item = a.talk, a.board, a.cons, a.overview, a.role, a.dirs, a.items
	v.Dale = a.overview && a.dale
	v.Line, v.Social, v.Sessions, v.Quest = a.line, a.soc, a.ses, a.quest
	v.Rekindle = a.rekindle
	a.chatView(&v)
	a.mouseView(&v)
	a.checkFocus()
	if a.focus {
		v.Directing = a.duoName()
	}
	if a.duo != nil && !a.focus {
		v.Duo = &screen.DuoView{ID: a.duo.Character(), Active: a.duo.Active(), Stance: a.duo.Stance(), Order: a.duo.Order().Kind, Directed: a.duo.Directed()}
		v.Duo.Plan, v.Duo.PlanRound = a.duo.Plan()
		if s := a.duo.Session(); s != nil {
			s.View(func(dm *model.Model) {
				v.Duo.Target = dm.Self.Target
				v.Duo.Mana.Cur, v.Duo.Mana.Max = dm.Self.Mana, dm.Self.MaxMana
			})
		}
	}
	a.focusSess().View(func(m *model.Model) {
		a.sync(m)
		defer a.drawAhead(m)()
		v.KeysToDuo = a.keysToDuo(m)
		if !a.gameAt.IsZero() && a.gameMs == m.GameTimeMs && a.Clock == nil && !m.TurnBased() { // between events the game time runs on
			v.GameNow = m.GameTimeMs + a.now().Sub(a.gameAt).Milliseconds()
		}
		if m.TurnBased() {
			v.Plan = screen.Plan{Steps: a.draft.Lines(m), Sent: a.draft.Sent, Dest: a.draft.Dest()}
			v.PlanSlots = a.draft.Slots()
		}
		out = screen.Render(m, v, w, h, st)
	})
	a.paint.hitsStale, a.paint.hitsW, a.paint.hitsH = false, w, h
	a.paint.draws++
	return out
}

func (a *App) View() tea.View {
	if !a.paint.dirty && a.paint.haveShown {
		return a.paint.shown // nothing has changed since it was drawn
	}
	a.paint.dirty = false
	// A scenario's clock is the server's and moves between messages; the program's
	// own draws (this one is made after every message) leave the walking mark
	// alone, and the scenario draws when it looks.
	a.walk.still = a.Clock != nil
	defer func() { a.walk.still = false }()
	tv := tea.NewView(a.render(a.w, a.h, a.now().Sub(a.lastTick), screen.Terminal(os.Getenv("NO_COLOR") != "")))
	tv.AltScreen = true
	if !a.NoMouse {
		tv.MouseMode = tea.MouseModeAllMotion // clicks, the wheel and hovering (D77)
	}
	tv.WindowTitle = "SEQ"
	// Key releases (the kitty keyboard protocol) end a walk the moment the key
	// comes up, where the terminal reports them; the focus tells a walk that its
	// keys are gone when the window loses it.
	tv.KeyboardEnhancements = tea.KeyboardEnhancements{ReportEventTypes: true}
	tv.ReportFocus = true
	a.paint.shown, a.paint.haveShown = tv, true
	return tv
}

// helpKey handles a key while the help is open: ? turns the page (and closes
// after the last), Left and Right turn it either way, Up and Down scroll.
func (a *App) helpKey(k string, m *model.Model) Action {
	v := &a.view
	last := screen.HelpPages() - 1
	maxScroll := screen.HelpMaxScroll(m, a.helpView(), a.w, a.h)
	switch k {
	case "?", "right", "pgdown", "n", "space", " ":
		if v.HelpPage >= last && k == "?" {
			v.Help = false
			break
		}
		v.HelpPage, v.HelpScroll = min(v.HelpPage+1, last), 0
	case "left", "pgup", "p", "backspace":
		v.HelpPage, v.HelpScroll = max(v.HelpPage-1, 0), 0
	case "up", "k":
		v.HelpScroll = max(v.HelpScroll-1, 0)
	case "down", "j":
		v.HelpScroll = min(v.HelpScroll+1, maxScroll)
	case "home":
		v.HelpScroll = 0
	case "end":
		v.HelpScroll = maxScroll
	case "esc", "q":
		v.Help = false
	case "ctrl+c":
		return Action{Kind: Quit}
	}
	return Action{}
}

// helpView is the view the help is drawn with, for the lines it will have.
func (a *App) helpView() screen.View {
	v := a.view
	if a.duo != nil {
		v.Duo = &screen.DuoView{}
	}
	if a.focus {
		v.Directing = a.duoName()
	}
	return v
}

// questKey handles a key on the quest chain screen. X asks the one question that
// dismisses the chain; Y answers it, anything else withdraws it.
func (a *App) questKey(k string, m *model.Model) Action {
	q := a.quest
	if q.Confirm {
		q.Confirm = false
		switch k {
		case "y":
			a.quest = nil
			return Action{Kind: QuestDismiss}
		case "ctrl+c":
			return Action{Kind: Quit}
		}
		return Action{}
	}
	switch k {
	case "esc", "q", "ctrl+k":
		a.quest = nil
	case "ctrl+c":
		return Action{Kind: Quit}
	case "x":
		if m.Quest() == nil {
			return Action{Note: "you are on no quest chain"}
		}
		q.Confirm = true
	}
	return Action{}
}

// ring says the terminal's bell is to ring (D75): the bell is on, and a mob has
// begun attacking the character since the last time it was asked.
func (a *App) ring(m *model.Model) bool {
	if m.Alerts == a.alerts {
		return false
	}
	a.alerts = m.Alerts
	return a.Bell
}

// deniedWords is why an intent was refused, in the server's own words (D76), else
// from the reason code. The server's fallback, "That didn't work", says nothing
// a code the client has words for does not (an assignment's offline_no_rate or
// offline_where): there the client's words are shown.
func deniedWords(st model.IntentStatus) string {
	if st.Text != "" && (strings.TrimSuffix(st.Text, ".") != "That didn't work" || model.Words(st.Reason) == st.Reason) {
		return st.Text
	}
	return model.Words(st.Reason)
}

// walkedAway closes the screen of a person the character has walked away from,
// and says so (D78): a trade, talk or board screen stays with the NPC it was
// opened on, and closes only when the character leaves its reach.
func (a *App) walkedAway(m *model.Model) {
	far := func(id string) bool {
		n := m.NPC(id)
		return n == nil || (n.GetReachMm() > 0 && n.GetPos() != nil && !m.InReach(n))
	}
	what, npc := "", ""
	switch {
	case a.traders != nil && a.traders.Open && far(a.traders.NPC):
		what, npc, a.traders = "trade", a.traders.NPC, nil
	case a.talk != nil && far(a.talk.NPC):
		what, npc, a.talk = "conversation", a.talk.NPC, nil
	case a.board != nil && far(a.board.NPC):
		what, npc, a.board = "board", a.board.NPC, nil
	default:
		return
	}
	if a.travelNote != "" && a.view.Notice == a.travelNote {
		a.travelNote = "" // the trip moved the character: the status line tells of the trip, not of the close
		return
	}
	a.view.Notice, a.view.NoticeBad = fmt.Sprintf("You walked away from %s, so the %s closed", m.NPCName(npc), what), false
}

// askOpen sends the dry run for opening act.ID and waits for the answer. It
// returns the message to show and true when the open must not go ahead now: the
// menu shows what it would replace (SW-011), or the ask was refused.
func (a *App) askOpen(ctx context.Context, act Action) (resultMsg, bool) {
	stop := func(a *App) { a.stopAsking(act.Count) }
	rep, bad := a.askReplace(ctx, act.ID)
	if bad != "" {
		return resultMsg{note: bad, bad: true, after: stop}, true
	}
	own := false
	a.sess.View(func(m *model.Model) { own = m.Preset(act.ID).GetKind() == model.CopyKind })
	line := rep.ReplaceLine("Opening this")
	if own { // an instance of your own always asks first (D279.5)
		if rep.CopyCharges <= 0 {
			return resultMsg{note: rep.ChargeLine(a.now()), after: stop}, true
		}
		line = rep.CopyConfirm()
	}
	if line == "" {
		return resultMsg{}, false
	}
	return resultMsg{after: func(a *App) {
		if a.menu != nil && a.menu.Asking && a.askSeq == act.Count {
			a.menu.Asking, a.menu.Confirm = false, line
		}
	}}, true
}

// returnToCopy walks the character to the door of its sleeping instance of its
// own (D279.5); E there goes back in.
func (a *App) returnToCopy(m *model.Model) Action {
	if !m.CopyAsleepHere() {
		return Action{Note: "you hold no instance of your own here to go back to"}
	}
	door := m.CopyPreset().GetEntrance()
	for _, d := range m.Map.GetDoors() {
		if d.GetId() == door && d.GetPos() != nil {
			a.menu = nil
			return Action{Kind: Move, X: d.GetPos().GetX(), Y: d.GetPos().GetY(), Note: "walk to " + d.GetName()}
		}
	}
	return Action{Note: "its door is not on this zone's map"}
}

// stopAsking ends the menu's wait for the ask numbered n.
func (a *App) stopAsking(n int) {
	if a.menu != nil && a.askSeq == n {
		a.menu.Asking = false
	}
}

// askReplace sends a dry-run open and returns the server's answer, or the words
// of why there is none.
func (a *App) askReplace(ctx context.Context, preset string) (*model.Replacing, string) {
	id, before, err := a.sess.AskReplace(ctx, preset)
	if err != nil {
		return nil, "instance not asked: " + err.Error()
	}
	st, err := a.sess.Result(ctx, id)
	switch {
	case err != nil:
		return nil, "instance: " + err.Error()
	case st.State == model.IntentDenied:
		return nil, deniedWords(st)
	}
	rep, err := a.sess.AwaitReplacing(ctx, before)
	if err != nil {
		return nil, "the server did not say what this would replace"
	}
	return rep, ""
}
