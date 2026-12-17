package screen

import (
	"fmt"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// The screens of the people and the world of M8 (SEQ-044, SEQ-045): talking,
// the contract board, the Contracts panel, the whole-zone overview and the
// banner of a world event.

// Talk is the conversation screen, when it is open: with whom, and the option
// the cursor is on.
type Talk struct {
	NPC string
	Sel int
}

// Board is the contract board's screen, when it is open: whose board, which
// list the keys go to (0 the contracts on offer, 1 the ones held) and the
// cursor in each.
type Board struct {
	NPC  string
	Pane int
	Cur  [2]int
	// Insist is the offer an Enter has already been answered for with its reason
	// (D86): the next Enter on it sends the take anyway, since the server decides.
	Insist string
}

// ContractsUI is the Contracts panel as a screen, when it is open.
type ContractsUI struct{ Sel int }

// eventWindowMs is how long, in game time, the banner of an event that has
// ended stays up.
const eventWindowMs = 30_000

// wrapped wraps text into lines of at most w cells, each indented by one cell.
func wrapped(text string, w int, indent string) []string {
	var out []string
	for _, l := range wrap(clean(text), max(w-width(indent), 8)) {
		out = append(out, fit(indent+l, w))
	}
	return out
}

// optionLabel is an option of a conversation as the screen lists it.
func optionLabel(o *pb.DialogueOption) string {
	if o.GetAction() == "" {
		return o.GetLabel() + " (nothing to do yet)"
	}
	return o.GetLabel()
}

func talkLines(m *model.Model, v View, t *Talk, w, h int, st Styler) []string {
	var rows []string
	add := func(l string) { rows = append(rows, fit(l, w)) }
	n := m.NPC(t.NPC)
	head := " " + m.NPCTitled(t.NPC)
	if n != nil {
		sp := m.Self.Pos
		head += fmt.Sprintf(", %s %s of you", metres(dist(n.GetPos().GetX(), n.GetPos().GetY(), sp.GetX(), sp.GetY())), bearing(n.GetPos().GetX()-sp.GetX(), n.GetPos().GetY()-sp.GetY()))
	}
	rows = append(rows, st.Bold(fit(head, w)))
	rows = append(rows, handInLines(m, v, w, st)...) // a quest step handed in here (D76)
	add("")
	d := m.Said(t.NPC)
	if d == nil {
		add(" …")
		return pad(rows, w, h)
	}
	for i, l := range d.Lines {
		var parts []model.ChatPart
		if i < len(d.LinesParts) {
			parts = d.LinesParts[i]
		}
		rows = append(rows, speechRows(l, parts, w, st)...)
	}
	add("")
	opts := m.TalkOptions(t.NPC)
	if len(opts) == 0 {
		add(" They have nothing more to offer.")
	} else {
		add(" What they can do for you:")
	}
	for i, o := range opts {
		mark := "  "
		if i == t.Sel {
			mark = "> "
		}
		line := fit(fmt.Sprintf(" %s%d  %s", mark, i+1, optionLabel(o)), w)
		if i == t.Sel {
			line = st.Reverse(line)
		}
		rows = append(rows, line)
	}
	rows = append(rows, offerLines(m, n, w, st)...)
	if len(rows) > h-2 {
		rows = rows[:h-2]
	}
	for len(rows) < h-2 {
		rows = append(rows, strings.Repeat(" ", w))
	}
	again := ""
	if len(model.DialogueLinks(d)) > 0 {
		again = " · {I} shows an item they name"
	}
	rows = append(rows, help(" {1}-{9} or {Up} / {Down} choose · {Enter} does it · {Esc} closes · {G} talks again"+again, w, st))
	rows = append(rows, help(" The answer is on the status line; every refusal says why.", w, st))
	return pad(rows[:min(len(rows), h)], w, h)
}

// offerLines are the quest chains the person holds for the character (quests
// v2): an open one says talking to them offers it, a locked one why not yet. A
// locked mark is a word as well as a dim line. Where the server tells how the
// character stands toward a chain (D236), only a welcome one is listed, and it
// is a new one whatever its lock says; the ones not yet are told when G is tried.
func offerLines(m *model.Model, n *pb.NpcInfo, w int, st Styler) []string {
	var offers []*pb.QuestOfferInfo
	for _, o := range model.QuestOffers(n) {
		if m.QuestListed(n.GetId(), o) {
			offers = append(offers, o)
		}
	}
	if len(offers) == 0 {
		return nil
	}
	rows := []string{"", fit(" Quests they hold for you:", w)}
	for _, o := range offers {
		if s := m.OfferStandingOf(n.GetId(), model.OfferQuest, o.GetId()); s != nil {
			rows = append(rows, st.Yellow(fit(fmt.Sprintf("   [new] %s: G talks to them again to take it", o.GetName()), w)))
		} else if why := model.OfferLocked(o); why != "" {
			rows = append(rows, st.Dim(fit(fmt.Sprintf("   [locked] %s: %s", o.GetName(), why), w)))
		} else {
			rows = append(rows, st.Yellow(fit(fmt.Sprintf("   [new] %s: G talks to them again to take it", o.GetName()), w)))
		}
	}
	return rows
}

// levels says the levels a contract is for: "L1-3", "L6+".
func levels(lo, hi int64) string {
	switch {
	case hi == 0:
		return fmt.Sprintf("L%d+", lo)
	case lo == hi:
		return fmt.Sprintf("L%d", lo)
	}
	return fmt.Sprintf("L%d-%d", lo, hi)
}

// kindWord is a contract's kind in a word a player reads.
func kindWord(kind string) string {
	switch kind {
	case "hunt":
		return "Hunt"
	case "gather":
		return "Gather"
	case "scout":
		return "Scout"
	case "bounty":
		return "Bounty"
	}
	return kind
}

// markerWords says where a held scout contract's marker is, from the character.
func markerWords(m *model.Model, c *pb.ContractInfo) string {
	if c.GetMarker() == "" || c.GetHave() >= c.GetNeed() {
		return ""
	}
	p := m.Marker(c)
	if p == nil || m.Self.Pos == nil {
		return "the marker is in another place"
	}
	sp := m.Self.Pos
	name := "the marker"
	if n := m.MarkerName(c.GetMarker()); n != c.GetMarker() {
		name = n
	}
	return fmt.Sprintf("%s is %s %s", name, metres(dist(p.GetX(), p.GetY(), sp.GetX(), sp.GetY())), bearing(p.GetX()-sp.GetX(), p.GetY()-sp.GetY()))
}

func offerRow(m *model.Model, o *pb.ContractOffer, w int) string {
	lv := levels(o.GetMinLevel(), o.GetMaxLevel())
	rest := fmt.Sprintf(" %-6s %s", kindWord(o.GetKind()), lv)
	if at := m.OpensAt(o); at > 0 {
		// Not takeable yet (D86): dim, and the words say when it opens.
		rest = fmt.Sprintf(" opens at level %d", at)
		return greyed + fit(fit(o.GetName(), max(w-width(rest), 4))+rest, w)
	}
	return fit(fit(o.GetName(), max(w-width(rest), 4))+rest, w)
}

func heldRow(m *model.Model, c *pb.ContractInfo, w int) string {
	state := stateWords(m, c, w)
	return fit(fit(c.GetName(), max(w-width(state)-1, 4))+" "+state, w)
}

func boardLines(m *model.Model, v View, b *Board, w, h int, st Styler) []string {
	n := m.NPC(b.NPC)
	var rows []string
	add := func(l string) { rows = append(rows, fit(l, w)) }
	if n == nil {
		add(" The board is out of view. Esc closes.")
		return pad(rows, w, h)
	}
	held := m.Self.Contracts
	add(fmt.Sprintf(" %s | you hold %d of 3 contracts | %s", model.NPCLabel(n), len(held), inCrowns(m)))
	moment := handInLines(m, v, w, st)
	rows = append(rows, moment...)
	lw := (w - 1) / 2
	rw := w - 1 - lw
	left := []string{st.Bold(fit(" On offer now (Enter takes it)", lw))}
	var texts []string
	offers := m.BoardOffers(n)
	for _, o := range offers {
		texts = append(texts, offerRow(m, o, max(lw-4, 1)))
	}
	if len(texts) == 0 {
		left = append(left, fit("  (nothing for your level)", lw))
	}
	room := max(h-11-len(moment), 1)
	left = append(left, listRows(texts, b.Cur[0], room, lw, b.Pane == 0, st)...)
	right := []string{st.Bold(fit(" You hold (Enter hands in, X gives up)", rw))}
	texts = nil
	for _, c := range held {
		texts = append(texts, heldRow(m, c, max(rw-4, 1)))
	}
	if len(texts) == 0 {
		right = append(right, fit("  (none)", rw))
	}
	right = append(right, ready(listRows(texts, b.Cur[1], room, rw, b.Pane == 1, st), st)...)
	rows = append(rows, cols(left, right, lw, rw)...)
	for len(rows) < h-8 {
		rows = append(rows, strings.Repeat(" ", w))
	}
	rows = rows[:min(len(rows), h-8)]
	rows = append(rows, strings.Repeat("─", w))
	// The detail of the one under the cursor.
	switch {
	case b.Pane == 0 && b.Cur[0] < len(offers):
		o := offers[b.Cur[0]]
		add(fmt.Sprintf(" %s: %s, %s, for %s.", o.GetName(), kindWord(o.GetKind()), levels(o.GetMinLevel(), o.GetMaxLevel()), needWords(o.GetKind(), o.GetNeed())))
		if at := m.OpensAt(o); at > 0 {
			add(" " + model.OpensAtWords(at))
		}
		rows = append(rows, wrapped(o.GetDescription(), w, " ")...)
		add(" Pays " + m.RewardWords(o.GetReward()) + ".")
		if l := rewardFact(m, o.GetReward()); l != "" {
			add(l)
		}
	case b.Pane == 1 && b.Cur[1] < len(held):
		c := held[b.Cur[1]]
		add(fmt.Sprintf(" %s: %s, %s.", c.GetName(), kindWord(c.GetKind()), model.Progress(c)))
		rows = append(rows, wrapped(c.GetDescription(), w, " ")...)
		add(" Pays " + m.RewardWords(c.GetReward()) + ".")
		if l := rewardFact(m, c.GetReward()); l != "" {
			add(l)
		}
		add(" " + readyWords(m, c))
	}
	if len(rows) > h-2 {
		rows = rows[:h-2]
	}
	for len(rows) < h-2 {
		rows = append(rows, strings.Repeat(" ", w))
	}
	rows = append(rows, help(" {Tab} offered / held · {Enter} take / hand in · {X} give up · {Esc} back", w, st))
	rows = append(rows, help(" {Up} / {Down} choose. The answer is on the status line; every refusal says why.", w, st))
	return pad(rows[:min(len(rows), h)], w, h)
}

func needWords(kind string, need int64) string {
	switch kind {
	case "hunt", "bounty":
		return fmt.Sprintf("%d kills", need)
	case "gather":
		return fmt.Sprintf("%d items", need)
	case "scout":
		return "a visit to a marker"
	}
	return fmt.Sprintf("%d", need)
}

// rewardFact is the line that compares a contract's reward item with what is
// worn (D78), blank when the reward is not gear.
func rewardFact(m *model.Model, r *pb.RewardInfo) string {
	if r.GetItem() == "" || m.FactWords(r.GetItem()) == "" {
		return ""
	}
	return " " + m.ItemName(r.GetItem()) + ": " + m.FactWords(r.GetItem())
}

// readyWords says whether a held contract is finished, and where to hand it in
// (D76: the server's hint names the board).
func readyWords(m *model.Model, c *pb.ContractInfo) string {
	if c.GetReady() {
		return "Finished: " + handInWhere(m, c) + "."
	}
	return "Not finished yet."
}

// handInWhere is where a finished contract is handed in, "hand it in at Notice Board, 23m NE".
func handInWhere(m *model.Model, c *pb.ContractInfo) string {
	for _, h := range m.Self.Hints {
		if h.GetKind() == "ready" && strings.HasSuffix(h.GetLabel(), c.GetName()) {
			name := m.NPCTitled(h.GetId())
			if h.GetPos() != nil && m.Self.Pos != nil {
				sp := m.Self.Pos
				return fmt.Sprintf("hand it in at %s, %s %s", name, metres(dist(h.GetPos().GetX(), h.GetPos().GetY(), sp.GetX(), sp.GetY())), bearing(h.GetPos().GetX()-sp.GetX(), h.GetPos().GetY()-sp.GetY()))
			}
			return "hand it in at " + name
		}
	}
	return "hand it in at a contract board"
}

// contractRows are the held contracts as a list: one line each when compact,
// else the name and kind, the progress, where the marker is and the reward. The
// contract number sel (-1: none) is marked.
func contractRows(m *model.Model, w int, full bool, sel int, st Styler) []string {
	var rows []string
	for i, c := range m.Self.Contracts {
		mark := " "
		if i == sel {
			mark = ">"
		}
		if !full {
			state := stateWords(m, c, w-1)
			rows = append(rows, ready([]string{fit(fit(" "+c.GetName(), max(w-width(state)-2, 1))+" "+state, w)}, st)...)
			continue
		}
		state := model.Progress(c)
		if c.GetReady() {
			state = "READY: " + handInWhere(m, c)
		}
		head := st.Bold(fit(fmt.Sprintf("%s %s (%s)", mark, c.GetName(), kindWord(c.GetKind())), w))
		if i == sel {
			head = st.Reverse(fit(fmt.Sprintf("%s %s (%s)", mark, c.GetName(), kindWord(c.GetKind())), w))
		}
		rows = append(rows, head)
		line := fit("   "+state, w)
		if c.GetReady() {
			line = st.Green(line)
		}
		rows = append(rows, line)
		if mk := markerWords(m, c); mk != "" {
			rows = append(rows, fit("   "+mk, w))
		}
		rows = append(rows, fit("   Pays "+m.RewardWords(c.GetReward()), w))
		rows = append(rows, wrapped(c.GetDescription(), w, "   ")...)
	}
	return rows
}

// ready shows the word READY in green in the rows that are not reversed (the
// cursor's row is drawn in reverse, and a colour inside would end it).
func ready(rows []string, st Styler) []string {
	for i, r := range rows {
		if !strings.Contains(r, "\x1b[7m") {
			rows[i] = strings.Replace(r, "READY", st.Green("READY"), 1)
		}
	}
	return rows
}

// stateWords is a held contract's progress in as many words as the row has room
// for: a scout says where to go ("0/1 — go to Wickett Mill (scout marker)"), the
// rest are the short form of compactState. w is the row's width; the name keeps
// at least 12 cells of it.
func stateWords(m *model.Model, c *pb.ContractInfo, w int) string {
	short := compactState(c)
	if c.GetKind() == "gather" && !c.GetReady() {
		return gatherState(c, short, w, min(width(c.GetName()), 12))
	}
	if c.GetKind() != "scout" || c.GetReady() {
		return short
	}
	where := "the marker"
	if n := m.MarkerName(c.GetMarker()); n != c.GetMarker() {
		where = n
	}
	head := fmt.Sprintf("%d/%d — go", c.GetHave(), c.GetNeed())
	for _, v := range []string{head + " to " + where + " (scout marker)", head + " to " + where, head} {
		if w-width(v)-1 >= min(width(c.GetName()), 12) {
			return v
		}
	}
	return head
}

// gatherState is a gather contract's count with its rule (D121), "1/3 · looted
// since you took it", shortened as the row's width w allows: the name keeps at
// least keep cells of it.
func gatherState(c *pb.ContractInfo, count string, w, keep int) string {
	for _, tail := range []string{model.GatherRule, "looted since taken", "looted"} {
		if v := count + " · " + tail; w-width(v)-1 >= keep {
			return v
		}
	}
	return count
}

// compactState is a contract's progress in the fewest cells: "2/3", "go", "READY".
func compactState(c *pb.ContractInfo) string {
	switch {
	case c.GetReady():
		return "READY"
	case c.GetKind() == "scout":
		return "go"
	}
	return fmt.Sprintf("%d/%d", c.GetHave(), c.GetNeed())
}

func contractsScreenLines(m *model.Model, c *ContractsUI, w, h int, st Styler) []string {
	var rows []string
	add := func(l string) { rows = append(rows, fit(l, w)) }
	add(fmt.Sprintf(" You hold %d of 3 contracts. Take them at a contract board (G beside it); only your own kills count.", len(m.Self.Contracts)))
	add("")
	if len(m.Self.Contracts) == 0 {
		add(" You hold no contracts.")
	}
	rows = append(rows, contractRows(m, w, true, c.Sel, st)...)
	if len(rows) > h-2 {
		rows = rows[:h-2]
	}
	for len(rows) < h-2 {
		rows = append(rows, strings.Repeat(" ", w))
	}
	rows = append(rows, help(" {Up} / {Down} choose · {X} gives the contract up (anywhere) · hand a finished one in at its board", w, st))
	rows = append(rows, help(" {Esc} closes", w, st))
	return pad(rows[:min(len(rows), h)], w, h)
}

// contractsBox is the Contracts panel in the right column: its height for the
// contracts held (0 if none), and its lines.
func contractsBox(m *model.Model, w int, st Styler) (h int, lines []string) {
	if len(m.Self.Contracts) == 0 {
		return 0, nil
	}
	lines = contractRows(m, w, false, -1, st)
	return len(lines) + 2, lines
}

// minOverviewRows is the least the large map is given before its legend gives
// way to a line.
const minOverviewRows = 10

// The legend goes in a column beside the large map (D120) in a window this wide
// (inside the box), so the map has the full height; in a narrower one it stays
// below the map.
const (
	sideLegendMinW = 100
	sideLegendW    = 34
	sideGap        = 3
)

const legendElsewhere = "The legend is on page 2 of the help (?)."

func overviewLines(m *model.Model, v View, w, h int, st Styler) []string {
	status := func() string {
		b := m.Map.GetBounds()
		sp := m.Self.Pos
		return fit(fmt.Sprintf(" %s, %dm by %dm, north up. You: %dm E, %dm N of the SW corner.", m.Map.GetName(),
			(b.GetMaxX()-b.GetMinX())/1000, (b.GetMaxY()-b.GetMinY())/1000, (sp.GetX()-b.GetMinX())/1000, (sp.GetY()-b.GetMinY())/1000), w)
	}
	hint := fit(" Option-click: walk · arrows + Enter · wheel or + - zoom · Ctrl+A names all · M or Esc closes", w)
	if w >= sideLegendMinW {
		return pad(overviewBeside(m, v, w, h, st, status(), hint), w, h)
	}
	return pad(overviewBelow(m, v, w, h, st, status(), hint), w, h)
}

// overviewBeside is the large map with its legend in a column to the right of
// it, the two centred in the window and the map as tall as it can be.
func overviewBeside(m *model.Model, v View, w, h int, st Styler, status, hint string) []string {
	mh := max(h-2, 1)
	cw := overviewWidth(m, v, w-sideLegendW-sideGap, mh)
	pre := max((w-(cw+sideGap+sideLegendW))/2, 0)
	v.Hits.shift(pre)
	rows, present := overviewRows(m, v, cw, mh, st)
	legend := legendSide(sideLegendW, st, present)
	if len(legend) > mh {
		legend = append(legend[:mh-1], " "+legendElsewhere[:len(legendElsewhere)-1])
	}
	out := make([]string, 0, h)
	for i, row := range rows {
		line := strings.Repeat(" ", pre) + row
		if i < len(legend) {
			line += strings.Repeat(" ", sideGap) + legend[i]
		}
		out = append(out, line+strings.Repeat(" ", max(w-visibleWidth(line), 0)))
	}
	return append(out, status, hint)
}

// overviewBelow is the large map with its legend under it, as many lines as the
// marks on the map need, or a line saying where the legend is when the window
// has no room for them.
func overviewBelow(m *model.Model, v View, w, h int, st Styler, status, hint string) []string {
	room := h - 2 - minOverviewRows
	// The legend's height depends on the marks on the map, and the map's height on
	// the legend's: start from the whole legend (or what fits), and draw again at
	// the height the marks asked for.
	n := min(len(legendLines(m, w-2, st, nil)), max(room, 1))
	var rows, legend []string
	for range 3 {
		var present marks
		rows, present = overviewRows(m, v, w, h-2-n, st)
		legend = legendLines(m, w-2, st, present)
		if len(legend) > room {
			legend = []string{legendElsewhere}
		}
		if len(legend) == n {
			break
		}
		n = len(legend)
	}
	if len(legend) > n {
		legend = append(legend[:n-1], legendElsewhere)
	}
	out := append(rows, status)
	for _, l := range legend {
		// Already styled and fitted to w-2: fit would print its escapes as "?".
		l = " " + l
		out = append(out, l+strings.Repeat(" ", max(w-visibleWidth(l), 0)))
	}
	for len(legend) < n {
		out, legend = append(out, strings.Repeat(" ", w)), append(legend, "")
	}
	return append(out, hint)
}

// eventBanner is the one-line banner of a world event that is on or just ended,
// "" when there is none. now is the game time.
func eventBanner(m *model.Model, v View, w int, st Styler) string {
	now := m.GameTimeMs
	if v.GameNow > now {
		now = v.GameNow
	}
	e := m.RecentEvent(now, eventWindowMs)
	if e == nil {
		return ""
	}
	name := e.Title()
	var text string
	switch e.Kind {
	case "started":
		text = fmt.Sprintf(" EVENT  %s: %s", name, e.Text)
	case "leak":
		text = fmt.Sprintf(" EVENT  %s: %d got through. %s", name, e.Leaks, e.Text)
	case "won":
		text = fmt.Sprintf(" EVENT OVER  %s won: %s", name, e.Text)
	case model.TroublePosted: // a trouble (D246.3): the You panel keeps it while it is on
		text = fmt.Sprintf(" TROUBLE SOON  %s: %s", name, e.Text)
	case model.TroubleStarted:
		text = fmt.Sprintf(" TROUBLE  %s: %s", name, e.Text)
	case model.TroubleEnded:
		text = fmt.Sprintf(" TROUBLE OVER  %s: %s", name, e.Text)
	default:
		text = fmt.Sprintf(" EVENT OVER  %s lost: %s", name, e.Text)
	}
	return st.Reverse(st.Bold(fit(text, w)))
}
