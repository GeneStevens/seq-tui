package screen

import (
	"fmt"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq/agentkit"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// abilityRows is the height of the ability bar's box: two rows of four slots
// and the row of effects.
const abilityRows = 5

// abilityBoxRows is the ability bar's height: a row more for the Echo when the
// character has one (D235).
func abilityBoxRows(m *model.Model) int {
	if m.Self.Echo.Ability != "" {
		return abilityRows + 1
	}
	return abilityRows
}

// abilityKeys is the bar's title of keys, 1-9 where an Echo is in its slot.
func abilityKeys(m *model.Model) string {
	if m.Self.Echo.Ability != "" {
		return "1-9"
	}
	return "1-8"
}

// gameNow is the game time the countdowns read: the view's, else the last the
// server said.
func gameNow(m *model.Model, v View) int64 {
	if v.GameNow > 0 {
		return v.GameNow
	}
	return m.GameTimeMs
}

// secs says a span of game time in seconds, rounded up ("1.2s" under ten).
func secs(ms int64) string {
	if ms < 10_000 {
		return fmt.Sprintf("%.1fs", float64(max(ms, 0)+99)/1000)
	}
	if ms < 120_000 {
		return fmt.Sprintf("%ds", (ms+999)/1000)
	}
	return fmt.Sprintf("%dm", (ms+59_999)/60_000)
}

// wholeSecs is a span in whole seconds, rounded up; a long one in minutes.
func wholeSecs(ms int64) string {
	if ms >= 120_000 {
		return fmt.Sprintf("%dm", (ms+59_999)/60_000)
	}
	return fmt.Sprintf("%ds", (max(ms, 0)+999)/1000)
}

// className is a class id as a player reads it: the name the class menu gives
// it, else the id with a capital.
func className(m *model.Model, id string) string {
	if c := m.Class(id); c != nil && c.GetName() != "" {
		return c.GetName()
	}
	if id == "" {
		return ""
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

// xpLines is the XP bar of the You panel: how far through the level, and how
// much is left.
func xpLine(m *model.Model, w int) string {
	s := m.Self
	if s.AtCap {
		// Full, and labelled: there is no next level to count down to (SEQ-094).
		left, right := " XP ", fmt.Sprintf(" %d max", s.XP)
		return fit(left+bar(1, 1, max(w-width(left)-width(right), 0))+right, w)
	}
	if s.XPNext <= 0 {
		return fit(fmt.Sprintf(" XP %d (top level)", s.XP), w)
	}
	left := " XP "
	right := fmt.Sprintf(" %d to Lv %d", max(s.XPNext-s.XP, 0), s.Level+1)
	return fit(left+bar(s.XP-s.XPStart, s.XPNext-s.XPStart, max(w-width(left)-width(right), 0))+right, w)
}

// castLine is the cast bar of the You panel: the ability and the time left; when
// the last cast did not land, the line says so until another begins.
func castLine(m *model.Model, v View, w int, st Styler) string {
	s := m.Self
	if c := s.Cast; c != nil && c.LandsInRound > 0 {
		// A cast that waits for a later round has no countdown: game time stands
		// still between rounds.
		return fit(fmt.Sprintf(" Cast %s: lands in round %d", m.AbilityName(c.Ability), c.LandsInRound), w)
	}
	if c := s.Cast; c != nil {
		left := " Cast " + fit(m.AbilityName(c.Ability), max(min(w-18, 14), 6))
		left = strings.TrimRight(left, " ")
		now := gameNow(m, v)
		right := " " + secs(c.EndsAtMs-now)
		total := int64(0)
		if a := m.AbilityByID(c.Ability); a != nil {
			total = a.GetCastMs()
		}
		total = max(total, c.EndsAtMs-now)
		return fit(left+" "+bar(total-(c.EndsAtMs-now), total, max(w-width(left)-width(right)-1, 0))+right, w)
	}
	if e := s.LastCastEnd; e != nil {
		line := fmt.Sprintf(" ! %s %s: %s", m.AbilityName(e.Ability), e.Broken, castShort(e.Reason))
		if width(line) > w { // the room is short: drop the ability's name, the log has it
			line = fmt.Sprintf(" ! %s: %s", strings.ToUpper(e.Broken[:1])+e.Broken[1:], castShort(e.Reason))
		}
		return st.Red(st.Bold(fit(line, w)))
	}
	return ""
}

// castShort is why a cast did not land, in two or three words.
func castShort(reason string) string {
	switch reason {
	case "moved":
		return "you moved"
	case "damage":
		return "damage"
	case "interrupt":
		return "interrupted"
	}
	return model.CastWhy(reason)
}

// kitLines are the rows of the You panel for a character with abilities: name
// and class, hit points, mana (for those that have it), XP, and the cast.
func kitLines(m *model.Model, v View, w int, st Styler) []string {
	s := m.Self
	head := fmt.Sprintf(" %s  %s %s", s.Name, levelWord(s), className(m, s.Class))
	hp := fmt.Sprintf(" HP %d/%d ", s.HP, s.MaxHP)
	hpLine := fit(hp+bar(s.HP, s.MaxHP, max(w-width(hp)-1, 0)), w)
	if s.Dead {
		hpLine = st.Red(st.Bold(fit(" DEAD  HP 0/"+fmt.Sprint(s.MaxHP), w)))
	} else if s.MaxHP > 0 && s.HP*4 <= s.MaxHP {
		hpLine = st.Red(hpLine)
	}
	rows := []string{st.Bold(withCrowns(head, s.Crowns, w)), hpLine}
	if s.MaxMana > 0 {
		mp := fmt.Sprintf(" MP %d/%d ", s.Mana, s.MaxMana)
		rows = append(rows, fit(mp+bar(s.Mana, s.MaxMana, max(w-width(mp)-1, 0)), w))
	}
	rows = append(rows, xpLine(m, w))
	switch {
	case s.Dead:
		last := st.Bold(fit(" You are dead. R: release", w))
		if s.Released {
			last = st.Bold(fit(fmt.Sprintf(" Released: back in %d s", (s.RespawnInMs+999)/1000), w))
		}
		rows = append(rows, last)
	case castLine(m, v, w, st) != "":
		rows = append(rows, castLine(m, v, w, st))
	case v.roomy:
		rows = append(rows, fit(" Atk "+onOff(s.AutoAttack)+" | "+targetName(m), w))
	default:
		rows = append(rows, fit(" Atk "+onOff(s.AutoAttack)+" Ret "+onOff(s.AutoRetaliate)+" | "+targetName(m), w))
	}
	if !s.Dead && v.roomy {
		rows = append(rows, retaliateLine(s, w))
	}
	return withAttackers(m, withDestination(m, withStatus(m, rows, w, st), w, st), w, st)
}

// slotStatus says in a word whether the slot can be used now.
func slotStatus(g model.Gauge, left int64) string {
	switch g {
	case model.SlotReady:
		return "ready"
	case model.SlotOn:
		return onOff(true) // a stance or Sneak is on: the key turns it off
	case model.SlotCasting:
		return "busy"
	case model.SlotCooldown:
		return secs(left)
	case model.SlotGCD:
		return "gcd"
	case model.SlotNoMana:
		return "mana"
	case model.SlotNoTarget:
		return "tgt?"
	case model.SlotRange:
		return "range"
	}
	return "empty"
}

func slotCell(m *model.Model, v View, n, cw int, st Styler) string {
	g, left := m.Slot(n, gameNow(m, v))
	name, cost := "-", ""
	id := m.Self.Echo.Ability // the Echo's key, 9 (D235)
	if n <= model.Slots {
		id = m.Self.Slots[n-1].Ability
	}
	if n == model.EchoSlot && !m.EchoActive() && g != model.SlotEmpty {
		return st.Dim(fit(fmt.Sprintf("%d %s silent", n, m.AbilityName(id)), cw-1) + " ") // chosen, but the server has silenced it
	}
	if a := m.AbilityByID(id); a != nil {
		name = a.GetName()
		if cw >= 28 && a.GetManaCost() > 0 {
			cost = fmt.Sprintf("%dmp ", a.GetManaCost())
		}
	}
	if g == model.SlotEmpty {
		return st.Dim(fit(fmt.Sprintf("%d -", n), cw)) // an empty slot says nothing more
	}
	// The status follows its own slot's name, closer to it than to the next
	// slot, and the cells are told apart by the blank that ends each.
	right := cost + slotStatus(g, left)
	cell := fit(fmt.Sprintf("%d %s %s", n, fit(strings.TrimRight(name, " "), max(min(width(name), cw-3-width(right)-2), 1)), right), cw-1) + " "
	if g != model.SlotReady && g != model.SlotOn {
		return st.Dim(cell)
	}
	return st.Bold(cell)
}

func effectLabel(m *model.Model, e model.Effect) string {
	switch e.Kind {
	case "stun":
		return "Stunned"
	case "root":
		return "Rooted"
	case "snare":
		return "Snared"
	}
	return m.AbilityName(e.Ability)
}

func effectList(m *model.Model, v View, fx []model.Effect) string {
	if len(fx) == 0 {
		return "none"
	}
	now := gameNow(m, v)
	out := make([]string, len(fx))
	for i, e := range fx {
		out[i] = effectLabel(m, e)
		left := wholeSecs(e.EndsAtMs - now)
		switch {
		case e.EndsAtMs <= 0:
		case e.Approx:
			out[i] += " ~" + left
		default:
			out[i] += " " + left
		}
	}
	return strings.Join(out, ", ")
}

// abilityLines is the ability bar: the eight slots in two rows of four, then the
// effects on the character and on its target with the time left.
func abilityLines(m *model.Model, v View, w int, st Styler) []string {
	cw, extra := (w-1)/4, (w-1)%4
	var rows []string
	for r := 0; r < 2; r++ {
		line := " "
		for c := 0; c < 4; c++ {
			line += slotCell(m, v, r*4+c+1, cw+boolInt(c < extra), st)
		}
		rows = append(rows, line)
	}
	if m.Self.Echo.Ability != "" { // a Rekindled character's Echo, in a row of its own (D235)
		rows = append(rows, " "+slotCell(m, v, model.EchoSlot, cw*2, st))
	}
	list := effectList(m, v, m.Self.Effects)
	if r := m.RegenActive(); r != nil { // a regen item's resting bonus (D115)
		bonus := "resting bonus " + wholeSecs(r.EndsAtMs-gameNow(m, v))
		if len(m.Self.Effects) == 0 {
			list = bonus
		} else {
			list += ", " + bonus
		}
	}
	fx := " You: " + list
	if t := m.Self.Target; t != "" {
		fx += "   |   " + targetName(m) + ": " + effectList(m, v, m.TargetEffects[t])
	}
	return append(rows, fit(" "+strings.TrimSpace(fx), w))
}

// Create is the character creation screen, when it is open: the name typed so
// far, which class of the server's class menu the cursor is on, and which of
// the two the keys go to.
type Create struct {
	Name  string
	Class int
	// Classes says the cursor is on the class list; Bodies, on the body line
	// (shown only when the server lists more than one body); else it is on
	// the name.
	Classes, Bodies bool
	// Styles and Colours say the cursor is on the hair style or the hair colour
	// line (SW-056), after the body line; each is shown only when the server
	// lists some.
	Styles, Colours bool
	// Style and Colour are the hair chosen, as the server's ids; "" is the
	// default, the body's own hair in today's colour, and what each begins as.
	Style, Colour string
	// Body is the body chosen, none to begin with (D202): the player chooses.
	Body pb.BodyType
	// Busy: the character is being made. Err is why the last try failed.
	Busy bool
	Err  string
}

// The lines of the creation screen the cursor moves between, in order.
const (
	FieldName = iota
	FieldBody
	FieldStyle
	FieldColour
	FieldClass
)

// Field is the line the cursor is on.
func (c *Create) Field() int {
	switch {
	case c.Bodies:
		return FieldBody
	case c.Styles:
		return FieldStyle
	case c.Colours:
		return FieldColour
	case c.Classes:
		return FieldClass
	}
	return FieldName
}

// SetField puts the cursor on the line d steps along from line at among the
// lines that are shown (fields, in order), wrapping round; d 0 puts it on at.
func (c *Create) SetField(fields []int, at, d int) {
	i := 0
	for j, f := range fields {
		if f == at {
			i = j
		}
	}
	to := fields[min(max(i+d, 0), len(fields)-1)]
	if d == 1 && i == len(fields)-1 {
		to = fields[0] // Tab from the last line goes back to the name
	}
	c.Bodies, c.Styles, c.Colours, c.Classes = to == FieldBody, to == FieldStyle, to == FieldColour, to == FieldClass
}

// MaxName is the longest name the server takes.
const MaxName = 16

// rolesWords names a class's roles: one base role, or two for a hybrid.
func rolesWords(roles []string) string {
	return strings.Join(roles, " + ")
}

// BodyName is a body as a player reads it ("Female"); "" for none.
func BodyName(b pb.BodyType) string {
	w := agentkit.BodyWord(b)
	if w == "" {
		return ""
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

// bodyLine is the creation screen's line of bodies, the chosen one in
// brackets: "Body   Female · Male".
func bodyLine(bodies []pb.BodyType, chosen pb.BodyType) string {
	var names []string
	for _, b := range bodies {
		n := BodyName(b)
		if b == chosen {
			n = "[" + n + "]"
		}
		names = append(names, n)
	}
	return " Body   " + strings.Join(names, " · ")
}

func createLines(m *model.Model, c *Create, w, h int, st Styler) []string {
	var rows []string
	add := func(s string) { rows = append(rows, fit(s, w)) }
	menu := m.Classes()
	bodies := m.Bodies()
	if len(bodies) < 2 {
		bodies = nil
	}
	styles, colours := m.HairStyles(), m.HairColours()
	switch {
	case bodies != nil && HairLooks(styles, colours):
		add(" Make a character: a name, a body, its hair and a class.")
	case bodies != nil:
		add(" Make a character: a name, a body and a class.")
	case HairLooks(styles, colours):
		add(" Make a character: a name, its hair and a class.")
	default:
		add(" Make a character: a name and a class.")
	}
	if h >= 26 {
		rows = append(rows, alphaLines(w, st)...)
	} else {
		rows = append(rows, st.Bold(fit(" ALPHA  SEQ is in alpha.", w)), "") // too short for the notice: the picker said it whole
	}
	onName := !c.Classes && !c.Bodies && !c.Styles && !c.Colours
	cursor := "_"
	if !onName {
		cursor = ""
	}
	name := fmt.Sprintf(" Name   %s%s", c.Name, cursor)
	if onName {
		rows = append(rows, st.Reverse(fit(name+strings.Repeat(" ", max(MaxName-width(c.Name), 0))+"   3 to 16 letters", w)))
	} else {
		add(name + "   3 to 16 letters")
	}
	if bodies != nil {
		line := bodyLine(bodies, c.Body)
		if c.Bodies {
			rows = append(rows, st.Reverse(fit(line, w)))
		} else {
			add(line)
		}
	}
	// The hair on one line, "Hair   Style < Swept back >   Colour < Black >",
	// the part the cursor is on reversed.
	if len(styles) > 0 || len(colours) > 0 {
		line, on := " Hair   ", ""
		if len(styles) > 0 {
			p := hairChoice("Style", HairStyleName(c.Style))
			line += p
			if c.Styles {
				on = p
			}
		}
		if len(colours) > 0 {
			if len(styles) > 0 {
				line += "   "
			}
			p := hairChoice("Colour", HairColourName(c.Colour))
			line += p
			if c.Colours {
				on = p
			}
		}
		line = fit(line, w)
		if on != "" { // fit takes control characters out, so the style goes on after it
			line = strings.Replace(line, on, st.Reverse(on), 1)
		}
		rows = append(rows, line)
	}
	add("")
	add(" Class (the server's menu)")
	if len(menu) == 0 {
		add("  The server has sent no class menu yet.")
	}
	for i, cl := range menu {
		mark := "  "
		if i == c.Class {
			mark = "> "
		}
		line := fit(fmt.Sprintf(" %s%d  %-9s %s", mark, i+1, cl.GetName(), rolesWords(cl.GetRoles())), w)
		if i == c.Class && c.Classes {
			line = st.Reverse(line)
		} else if i == c.Class {
			line = st.Bold(line)
		}
		rows = append(rows, line)
	}
	add("")
	// The class under the cursor: what it is, and the kit it starts with, free.
	var tail []string
	switch {
	case c.Busy:
		tail = append(tail, fit(" Making the character…", w))
	case c.Err != "":
		tail = append(tail, st.Red(st.Bold(fit(" ! "+c.Err, w))))
	default:
		tail = append(tail, fit("", w))
	}
	switch {
	case bodies != nil && HairLooks(styles, colours):
		tail = append(tail, fit(" Type the name. Tab moves on: Left / Right choose the body and hair; 1-"+fmt.Sprint(max(len(menu), 1))+" the class.", w))
	case HairLooks(styles, colours):
		tail = append(tail, fit(" Type the name. Tab moves on: Left / Right choose the hair; 1-"+fmt.Sprint(max(len(menu), 1))+" choose the class.", w))
	case bodies != nil:
		tail = append(tail, fit(" Type the name. Tab or Down moves on: Left / Right or F / M choose the body; then Up / Down or 1-"+fmt.Sprint(max(len(menu), 1))+" choose the class.", w))
	default:
		tail = append(tail, fit(" Type the name. Tab or Down moves to the classes: Up / Down or 1-"+fmt.Sprint(max(len(menu), 1))+" choose.", w))
	}
	tail = append(tail, fit(" Enter makes the character and plays it. Ctrl+C quits.", w))
	if c.Class >= 0 && c.Class < len(menu) {
		cl := menu[c.Class]
		for _, l := range wrap(cl.GetDescription(), w-2) {
			add(" " + l)
		}
		if gear := startItemsLine(cl); gear != "" {
			for _, l := range wrap(gear, w-2) {
				add(" " + l)
			}
		}
		var kit []string
		for _, a := range cl.GetKit() {
			kit = append(kit, fmt.Sprintf("%s (%s)", a.GetName(), abilityDetail(a)))
		}
		if len(kit) > 0 {
			add(" Starts with, free:")
			for _, k := range kit {
				if len(rows)+len(tail) >= h {
					break
				}
				add("   " + k)
			}
		}
	}
	for len(rows)+len(tail) < h {
		rows = append(rows, strings.Repeat(" ", w))
	}
	rows = rows[:min(len(rows), h-len(tail))]
	return append(rows, tail...)
}

// Slots is the slot screen, when it is open: the slot the cursor is on and,
// while an ability is being chosen for it, the cursor in the list of what the
// character knows.
type Slots struct {
	Slot int // 0 to 7
	Pick bool
	Cur  int // the ability under the cursor while Pick
}

// startItemsLine is what a new character of the class starts with (D283), in
// the server's order: "Starts with: Rusty Sword, Padded Vest". "" for a class
// with none, and from a server that does not say.
func startItemsLine(cl *pb.ClassInfo) string {
	var names []string
	for _, it := range cl.GetStartItems() {
		if n := strings.TrimSpace(it.GetName()); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "Starts with: " + strings.Join(names, ", ")
}

// effectWords is what an ability does in numbers (SEQ-412), in the signed form
// "Hits for 12-18, stuns 2 s". An effect this form has no word for is left out;
// "" when none has one, and from a server that does not say.
func effectWords(a *pb.AbilityInfo) string {
	var parts []string
	for _, e := range a.GetEffects() {
		switch e.GetKind() {
		case "damage":
			if e.GetMax() <= 0 {
				continue
			}
			n := fmt.Sprint(e.GetMax())
			if e.GetMin() > 0 && e.GetMin() < e.GetMax() {
				n = fmt.Sprintf("%d-%d", e.GetMin(), e.GetMax())
			}
			parts = append(parts, "hits for "+n)
		case "stun":
			if e.GetDurationMs() > 0 {
				parts = append(parts, "stuns "+seconds(e.GetDurationMs()))
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	out := strings.Join(parts, ", ")
	return strings.ToUpper(out[:1]) + out[1:]
}

// seconds is a span in whole or tenths of seconds: "2 s", "1.5 s".
func seconds(ms int64) string {
	if ms%1000 == 0 {
		return fmt.Sprintf("%d s", ms/1000)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(ms)/1000), ".0") + " s"
}

// slotDetail is an ability's line on the slot screen: its numbers, then what it
// does in them when the server says.
func slotDetail(a *pb.AbilityInfo) string {
	if e := effectWords(a); e != "" {
		return abilityDetail(a) + "; " + e
	}
	return abilityDetail(a)
}

func abilityDetail(a *pb.AbilityInfo) string {
	cast := "instant"
	if a.GetCastMs() > 0 {
		cast = fmt.Sprintf("%.1f s cast", float64(a.GetCastMs())/1000)
	}
	d := cast
	if a.GetCooldownMs() > 0 {
		d += fmt.Sprintf(", cd %ds", a.GetCooldownMs()/1000)
	}
	if a.GetManaCost() > 0 {
		d += fmt.Sprintf(", %d mana", a.GetManaCost())
	}
	if a.GetRangeMm() > 0 {
		d += fmt.Sprintf(", range %dm", a.GetRangeMm()/1000)
	}
	return d + ", " + a.GetTarget()
}

func slotScreenLines(m *model.Model, v View, w, h int, st Styler) []string {
	sl := v.Slots
	var rows []string
	add := func(s string) { rows = append(rows, fit(s, w)) }
	add(" Keys 1-8 use the slots in play. Up / Down or 1-8 choose; Enter picks an ability.")
	if m.TurnBased() {
		add(" Backspace empties a slot, Esc closes. Here a change joins the plan (Enter submits).")
	} else {
		add(" Backspace empties a slot, Esc closes. Slots change out of combat only.")
	}
	for i := 0; i < model.Slots; i++ {
		id := m.Self.Slots[i].Ability
		planned := ""
		if p, ok := v.PlanSlots[i+1]; ok {
			id, planned = p, "  (in the plan)"
		}
		text := "(empty)"
		if a := m.AbilityByID(id); a != nil {
			text = fmt.Sprintf("%-16s %s", a.GetName(), slotDetail(a))
		}
		text += planned
		mark := "  "
		if i == sl.Slot {
			mark = "> "
		}
		line := fit(fmt.Sprintf(" %s%d  %s", mark, i+1, text), w)
		if i == sl.Slot && !sl.Pick {
			line = st.Reverse(line)
		}
		rows = append(rows, line)
	}
	if e := m.Self.Echo.Ability; e != "" {
		add(fmt.Sprintf("    %d  %-16s your Echo: its key, not a slot to set (it changes at a Rekindling)", model.EchoSlot, m.AbilityName(e)))
	}
	add("")
	if sl.Pick {
		add(fmt.Sprintf(" Choose the ability for slot %d: Up / Down, Enter sets it, Esc goes back.", sl.Slot+1))
	} else {
		add(" Known abilities")
	}
	room := h - len(rows)
	known := m.Self.Abilities
	from := 0
	if sl.Pick && sl.Cur >= room {
		from = sl.Cur - room + 1
	}
	for i := from; i < len(known) && len(rows) < h; i++ {
		a := known[i]
		where := "     "
		if s := m.SlotOf(a.GetId()); s > 0 {
			where = fmt.Sprintf("key %d", s)
		}
		mark := "  "
		if sl.Pick && i == sl.Cur {
			mark = "> "
		}
		line := fit(fmt.Sprintf(" %s%-16s %s  %s", mark, a.GetName(), where, slotDetail(a)), w)
		if sl.Pick && i == sl.Cur {
			line = st.Reverse(line)
		}
		rows = append(rows, line)
	}
	return pad(rows[:min(len(rows), h)], w, h)
}

// withCrowns is the You panel's first line: the name and level, and the
// character's crowns at the right end ("| 84 crowns", or "| 84cr" when the room is
// short); the name gives way first.
func withCrowns(head string, crowns int64, w int) string {
	for _, c := range []string{fmt.Sprintf("| %d crowns", crowns), fmt.Sprintf("| %dcr", crowns)} {
		if width(head)+1+width(c) <= w {
			return fit(head, w-width(c)) + c
		}
	}
	c := fmt.Sprintf("| %dcr", crowns)
	return fit(head, max(w-width(c)-1, 1)) + " " + c
}

// levelWord is the level as the You panel says it: "Lv 5", and at the level cap
// "Lv 12 (max)", where no more experience is earned (SEQ-094).
func levelWord(s model.Self) string {
	if s.AtCap {
		return fmt.Sprintf("Lv %d (max)", s.Level)
	}
	return fmt.Sprintf("Lv %d", s.Level)
}
