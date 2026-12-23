package screen

import (
	"fmt"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Playing together (M9, D58): the chat panel, the Party panel, the invitation
// prompt, the command line, and the Social screen with the chat scrollback, the
// who list and the friends list. The screen shows what the server said and
// decides nothing.

// Line is the command line, open while the player types a chat line or a
// command; nil when closed.
type Line struct {
	Text string
	// Channel is what plain text is sent as (say, party or tell, to Target) and
	// Prompt says so; text that starts with a slash is a command, whatever it is.
	Channel, Target string
	// Links are the items put in the text (D206), in the order they stand in it.
	// Each is written "[Name]" in the text; what is sent is the item's id and where.
	Links []LineLink
}

// LineLink is an item linked into the chat line: its id and the name written
// in brackets in the text.
type LineLink struct{ Item, Name string }

// The tabs of the Social screen.
const (
	TabChat = iota
	TabWho
	TabFriends
	tabs
)

var tabNames = [tabs]string{"Chat", "Who", "Friends"}

// SocialUI is the Social screen, nil when closed. Scroll is how many lines the
// chat is scrolled back; Sel the row chosen on the who and friends lists. Who is
// the last answer to a who request, and WhoFilter says what was asked.
type SocialUI struct {
	Tab, Scroll, Sel int
	Who              []*pb.WhoEntry
	WhoAsked         bool
	WhoFilter        string
	// WhoZone is the zone the answer counted (the query's, else the asker's
	// own) and WhoCount the server's count of it (WhoList.zone_count).
	WhoZone  string
	WhoCount uint32
	// WhoZoneAsked: the query named the zone, so a count of 0 is said too.
	WhoZoneAsked bool
}

// NextTab moves to the next tab.
func (s *SocialUI) NextTab() { s.Tab, s.Sel = (s.Tab+1)%tabs, 0 }

// PartyKeys is how many of the party's other members have a key: F2 to F6.
const PartyKeys = 5

// PartyKey is the key name of the n-th other member (0 is F2).
func PartyKey(n int) string { return fmt.Sprintf("F%d", n+2) }

// partyPanel is the Party panel: the party's other members with their key (F2
// to F6), health, mana, level and, in another zone, the zone. It is nil outside
// a party. owner says, line by line, whose line it is (Name "" for none), for a
// click on it to target them.
func partyPanel(m *model.Model, iw int, st Styler) *panel {
	slots := slotRows(m, iw, st)
	if !m.InParty() && len(slots) == 0 {
		return nil
	}
	rows := slots
	owner := make([]PartyHit, len(slots))
	add := func(own PartyHit, rs ...string) {
		for _, r := range rs {
			rows, owner = append(rows, r), append(owner, own)
		}
	}
	n := 0
	for _, mt := range m.Mates() {
		if mt.Me {
			continue
		}
		own := PartyHit{Name: mt.Name, ID: mt.ID}
		key := "   "
		if n < PartyKeys {
			key = PartyKey(n) + " "
		}
		n++
		mark := " "
		if mt.Leader {
			mark = "*"
		}
		head := fmt.Sprintf(" %s%s%s", key, mark, model.Titled(mt.Name, mt.Title)) + m.ControlNote(mt.Control) + statusTag(mt.Status)
		if mt.Level > 0 {
			head += fmt.Sprintf("  Lv %d", mt.Level)
		}
		if !mt.Online {
			add(own, st.Dim(fit(head+"  away", iw)))
			continue
		}
		if mt.Elsewhere {
			head += "  " + mt.Zone
		}
		head = fit(head, iw)
		if mt.Dead {
			add(own, head, st.Red(fit("   DEAD", iw)))
			continue
		}
		hp := fmt.Sprintf("   HP %d/%d ", mt.HP, mt.MaxHP)
		mp := ""
		if mt.MaxMana > 0 {
			mp = fmt.Sprintf(" MP %d/%d", mt.Mana, mt.MaxMana)
		}
		line := hp + bar(mt.HP, mt.MaxHP, max(min(iw-width(hp)-width(mp)-1, 8), 0)) + mp
		row := fit(line, iw)
		if mt.MaxHP > 0 && mt.HP*4 <= mt.MaxHP {
			row = st.Red(row)
		}
		add(own, head, row)
	}
	if len(rows) == 0 {
		rows = append(rows, st.Dim(fit(" just you so far", iw)))
		owner = append(owner, PartyHit{})
	}
	title := "Party, led by " + m.Social.Party.GetLeader()
	switch {
	case !m.InParty():
		title = "Party slots"
	case m.IsLeader():
		title = "Party, you lead"
	}
	return &panel{title, rows, owner}
}

// inviteBanner is the one-row prompt for a party invitation waiting for an
// answer, "" when there is none.
func inviteBanner(m *model.Model, w int, st Styler) string {
	inv := m.Social.Invite
	if inv == nil {
		return ""
	}
	return st.Reverse(st.Bold(fit(fmt.Sprintf(" PARTY INVITE  %s invites you to a party.  Y accept  N decline", inv.From), w)))
}

// bannerRows is the most rows a server message takes at the top of the screen.
const bannerRows = 3

// serverBanner is a server message as banner rows, led by tag: wrapped to w and
// cut at bannerRows (the log keeps an announcement whole), in bold reverse so it
// cannot be missed.
func serverBanner(tag, text string, w int, st Styler) []string {
	lines := wrap(clean(tag+"  "+text), max(w-2, 8))
	if len(lines) > bannerRows {
		lines = lines[:bannerRows]
		lines[bannerRows-1] = strings.TrimRight(lines[bannerRows-1], " ") + "…"
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, st.Reverse(st.Bold(fit(" "+l, w))))
	}
	return out
}

// announceBanner is the server announcement on show (D100), nil when there is none.
func announceBanner(m *model.Model, w int, st Styler) []string {
	if m.Banner == nil {
		return nil
	}
	return serverBanner("SERVER", m.Banner.Text, w, st)
}

// cutBanner is the server's own words for a connection it ended or a login it
// refused, while the client is off the server; nil otherwise.
func cutBanner(v View, w int, st Styler) []string {
	if v.Cut == "" || v.Conn != ConnReconnecting {
		return nil
	}
	return serverBanner("DISCONNECTED", v.Cut+" The client keeps trying to reconnect; Q quits.", w, st)
}

// lineRow is the command line, drawn in the place of the status line: the
// channel it will send on, the text and the keys.
func lineRow(l *Line, w int, st Styler) string {
	hint := "Enter send  Tab channel  Esc cancel"
	prompt := " " + l.Prompt()
	text := prompt + l.Text + "_"
	r := []rune(clean(text))
	if room := w - width(hint) - 2; len(r) > room && room > 4 {
		text = prompt + "…" + string(r[len(r)-(room-width(prompt)):])
		if width(text) > room {
			text = "…" + string(r[len(r)-room+1:])
		}
	}
	if width(text)+1+width(hint) <= w {
		return st.Reverse(fit(fit(text, w-width(hint)-1)+" "+hint, w))
	}
	return st.Reverse(fit(text, w))
}

// socialScreenLines is the Social screen: a row of tabs and the tab's list.
func socialScreenLines(m *model.Model, ui *SocialUI, w, h int, st Styler) []string {
	var tabsRow []string
	for i, n := range tabNames {
		if i == ui.Tab {
			n = "[" + n + "]"
		} else {
			n = " " + n + " "
		}
		tabsRow = append(tabsRow, n)
	}
	rows := []string{fit(" "+strings.Join(tabsRow, " ")+"   Tab switches, Esc closes, / types", w), fit("", w)}
	body := h - len(rows) - 1
	switch ui.Tab {
	case TabChat:
		all := chatRowsOf(m, w, st)
		ui.Scroll = max(min(ui.Scroll, len(all)-body), 0)
		end := len(all) - ui.Scroll
		start := max(end-body, 0)
		rows = append(rows, pad(all[start:end], w, body)...)
		hint := " Up / Down, PgUp / PgDn scroll"
		if ui.Scroll > 0 {
			hint = fmt.Sprintf(" scrolled back %d lines: End goes to the newest", ui.Scroll)
		}
		if len(all) == 0 {
			hint = " nobody has said anything yet: / then a line says it; /p party, /tell name text"
		}
		rows = append(rows, st.Dim(fit(hint, w)))
	case TabWho:
		rows = append(rows, whoRows(m, ui, w, body, st)...)
		rows = append(rows, st.Dim(fit(" I invite  F add friend  R ask again | /who zone=NAME class=ID 3-7", w)))
	case TabFriends:
		rows = append(rows, friendRows(m, ui, w, body, st)...)
		rows = append(rows, st.Dim(fit(" I invite  D remove  R ask again | /friend add NAME", w)))
	}
	return rows
}

func tableRows(head string, lines []string, sel, w, h int, empty string, st Styler) []string {
	rows := []string{st.Bold(fit(head, w))}
	if len(lines) == 0 {
		rows = append(rows, st.Dim(fit(" "+empty, w)))
		return pad(rows, w, h)
	}
	room := h - 1
	start := 0
	if sel >= room {
		start = sel - room + 1
	}
	for i := start; i < len(lines) && len(rows) < h; i++ {
		mark := "  "
		line := fit(mark+lines[i], w)
		if i == sel {
			line = st.Reverse(fit("> "+lines[i], w))
		}
		rows = append(rows, line)
	}
	return pad(rows, w, h)
}

func whoRows(m *model.Model, ui *SocialUI, w, h int, st Styler) []string {
	var lines []string
	nw := 16 // the name column grows for a title beside a name (D234), up to a third of the width
	for _, e := range ui.Who {
		nw = max(nw, min(len([]rune(model.Titled(e.GetName(), e.GetTitle()))), max(w/3, 16)))
	}
	for _, e := range ui.Who {
		zone := e.GetZone()
		if zone == "" {
			zone = "(hidden)"
		}
		name := fit(model.Titled(e.GetName(), e.GetTitle()), nw)
		lines = append(lines, fmt.Sprintf("%s %-10s %3d  %s%s", name, e.GetClassId(), e.GetLevel(), zone, m.ControlNote(e.GetControl())+statusTag(e.GetStatus())+afkWho(e)+hiddenWho(e)))
	}
	ui.Sel = max(min(ui.Sel, len(lines)-1), 0)
	head := fmt.Sprintf("  %-*s %-10s %3s  %s", nw, "Name", "Class", "Lv", "Zone")
	if ui.WhoFilter != "" {
		head += "   (" + ui.WhoFilter + ")"
	}
	empty := "press R to ask who is online"
	if ui.WhoAsked {
		empty = "nobody matches"
		if h >= 3 {
			title := st.Bold(fit(" "+model.WhoTitle(len(ui.Who), ui.WhoCount, ui.WhoZone, ui.WhoZoneAsked), w))
			return append([]string{title}, tableRows(head, lines, ui.Sel, w, h-1, empty, st)...)
		}
	}
	return tableRows(head, lines, ui.Sel, w, h, empty, st)
}

func friendRows(m *model.Model, ui *SocialUI, w, h int, st Styler) []string {
	var lines []string
	for _, f := range m.Social.Friends {
		state := "offline"
		if f.GetOnline() {
			state = "online"
			if f.GetZone() != "" {
				state += ", " + f.GetZone()
			} else {
				state += " (zone hidden)"
			}
		}
		lines = append(lines, fmt.Sprintf("%-16s %s", f.GetName(), state))
	}
	ui.Sel = max(min(ui.Sel, len(lines)-1), 0)
	empty := "no friends yet: /friend add NAME"
	if !m.Social.HasFriends {
		empty = "press R to ask for the list"
	}
	return tableRows(fmt.Sprintf("  %-16s %s", "Name", "Status"), lines, ui.Sel, w, h, empty, st)
}

// socialHelp are the lines of the second page of the key help: playing together.
func socialHelp() []string {
	rows := []string{
		"Command line     /  opens it with the slash (a command, [cmd] >). Backspace on",
		"                 the slash, or Tab, makes it a chat line: [say] > sends to the",
		"                 characters within 40 m of you. Tab goes on to [party] > (when",
		"                 you are in a party) and [tell NAME] > (the last tell, either way)",
		"                 Enter sends, Esc cancels. R answers the last tell (when alive)",
		"Chat             /say TEXT: Talk to those near you   /p TEXT: Talk to your party",
		"                 /tell NAME TEXT: Talk to one person   /r TEXT: Answer the last",
		"                 tell   /mute NAME   /unmute NAME. /mute alone lists who you",
		"                 muted (their say, party, tell and ooc). 200 characters a",
		"                 line; the server limits how fast you talk",
		"Short forms      /s says; /pc, /partychat talk to the party; /t, /w, /whisper",
		"                 tell; /reply answers; /ignore, /unignore mute and unmute;",
		"                 /inv invites; /oocsay TEXT says TEXT on ooc even when it is",
		"                 on or off; /help opens this help",
		"OOC              /ooc TEXT speaks out of character to everyone online who has",
		"                 it on, in grey [ooc] lines, never as a bubble; Tab on the command",
		"                 line reaches it. /ooc off stops you hearing and speaking on it,",
		"                 /ooc on brings it back (the server keeps your choice)",
		"Report           /report NAME what happened   files it with the game masters, with",
		"                 the latest chat; the server answers in the log. Five an hour",
		"Bug              /bug TEXT: Report a problem to the game masters, with where you",
		"                 were; the server answers with its id (BUG-0042) in the log",
		"Feedback         /feedback TEXT: Tell us what you think: an idea or how something",
		"                 feels, with where you were; the log answers with its id (FB-0042)",
		"Names            a name in the Chat tab or the drawer is a link: click it, or N",
		"                 selects the first (Tab and Shift+Tab step, Enter opens, Esc lets",
		"                 go). The card shows class, level and zone (\"anonymous\" if",
		"                 hidden): T tells, I invites, N ignores, R reports (asks why),",
		"                 Esc closes. Your own name opens nothing. /whois NAME opens one",
		"Items            an item linked in a line shows as [Item Name], in its rarity",
		"                 colour (fine green, rare blue, named bold magenta; the brackets",
		"                 say it without colour). Shift+I shows the details of one in view,",
		"                 in the Chat tab, the drawer or what a person said (1-9 picks one",
		"                 when several), with how it compares with what you wear. To link",
		"                 one: in your character view (C) L puts the item under the cursor",
		"                 into the chat line, opening it; Ctrl+Y adds another while it is",
		"                 open (Up / Down move the cursor). A line holds up to 5",
		"Bubbles          what a character in view says (say only) shows by it for",
		"                 about 4 seconds, cut at 24 characters; the log has the line",
		"Panel            the bottom panel has tabs: Events, Chat, Party. [ and ] turn",
		"                 them; clicking a tab does too. A badge (Chat •3) counts what you",
		"                 have not seen, and clears when you look. While another tab is",
		"                 shown the newest chat line runs along the top border",
		"Toast            a tell, or a line with your name in it, shows on the status line",
		"                 for a few seconds (✉ Mira: group?  r reply); the count stays",
		"                 there (✉ 2) until you look at Chat",
		"Drawer           Shift+C lifts the chat over the map, half the screen: Up / Down,",
		"                 PgUp / PgDn, the wheel, End scroll; Tab: all, say, party, tell;",
		"                 Esc drops it. It drops by itself when something starts attacking",
		"                 you, and opened mid-fight it says so",
		"In a fight       the panel shows Events and chat is only its badge and the border",
		"                 line; when the fight ends Events says \"While fighting: 4 chat (2 party)\"",
		"Colours          say is plain, party cyan, tell yellow, ooc grey, a server or GM",
		"                 line bold yellow. Names: yours green and bold, another player",
		"                 blue, an NPC magenta, a GM bold yellow. A line with your name in",
		"                 it starts with » and is bold.",
		"                 Every line is tagged, so NO_COLOR loses nothing (yours is underlined)",
		"Scrollback       /chat: Up / Down, PgUp / PgDn, End; Tab: Who, Friends",
		"Party            /invite NAME: Invite to your party   /accept, /decline: Answer",
		"                 an invitation   /leave: Leave your party   /party: who is in it",
		"                 /kick NAME: Remove from your party (the leader). An invitation",
		"                 shows at the top: Y accepts it, N declines it",
		"                 The Party panel: * leads, health, mana, level, zone",
		"Instances        any member opens one with I; all walk to its door, E",
		"                 The Party panel lists its slots; ? Group rules says who counts",
		"                 turn-based: the Round panel marks each member's plan",
		"Status           /status away, /status autopilot, /status clear: a word beside",
		"                 your name in who, the party and You. It has no reward effect",
		"Who              /who: Who is playing; zone=NAME class=ID 3-7 filter it (each",
		"                 optional). /whois NAME: About one player",
		"                 Up / Down choose; I invites, F makes a friend, R asks again",
		"Friends          /friends: Your friends   /friend add NAME: Add a friend",
		"                 (/friend remove NAME removes one)",
		"                 D removes, I invites; the log says who logs in or out",
		"Agents           [Agent] beside a name: an agent plays that character. [Away]:",
		"                 it is away on an assignment, nobody at the keyboard. The card",
		"                 (/whois) says more. A tell to one gets an automatic reply,",
		"                 tagged [auto] and dim",
		"Handoff          /handoff on gives your turns in a turn-based instance to your",
		"                 agent; /handoff off, or any plan of your own, takes them back,",
		"                 and the log shows the return summary. /handoff alone says where",
		"                 it stands; /handoff no NAME refuses another's ask",
		"Assignments      /assign KIND AREA HOURS [cautious|steady|bold] [for ID] [bags]",
		"                 [level N] [budget], in a town or at your bind point: you sign",
		"                 off and the character works off the map (KIND: hunt, trade,",
		"                 gather, errand). /assignments shows each one and its report;",
		"                 /assignments stop NAME brings one home. /agents stop stops all",
		"                 your agents; /agents resume. The Stats tab shows the budget",
		"AFK              /afk flags you AFK at once; any action clears it. AFK shows",
		"                 beside your name in who, nearby and on the map",
		"News             /news shows the latest release notes; /news more the next",
		"                 older one, and again for older still",
		"Hidden           a game master hidden from players shows \"Hidden\" on the",
		"                 status line, and \"(hidden)\" in who and nearby for other GMs",
		"Anonymous        /anon on hides your zone from who and friends; /anon off",
		"Logs             Ctrl+L: sessions. Every session is recorded under its id in",
		"                 seq-tui/sessions in your data dir (-log-dir, -no-record)",
	}
	// The topic is the first column of the table, drawn as a key.
	for i, r := range rows {
		if topic := strings.TrimSpace(r[:17]); topic != "" {
			rows[i] = "{" + topic + "}" + strings.Repeat(" ", 17-len(topic)) + r[17:]
		}
		rows[i] = "  " + rows[i]
	}
	return rows
}
