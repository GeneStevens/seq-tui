package screen

import (
	"strings"

	"github.com/GeneStevens/seq-tui/model"
)

// legendItem is one entry of the legend: a glyph, drawn in the style it has on
// the map (kind and area go through cellStyle, as the map's cells do), and what
// it means.
type legendItem struct {
	glyph rune
	kind  cellKind
	area  model.AreaKind
	word  string
}

// legendGroup is a labelled line of the legend.
type legendGroup struct {
	label string
	items []legendItem
}

// legendGroups is the key to the map's glyphs and marks (D76), by kind. Every
// glyph is a constant of the map and every kind the one its cell is put down
// with, so the legend and the map cannot draw a glyph differently.
var legendGroups = []legendGroup{
	{"You", []legendItem{
		{glyphSelf, kSelf, "", "you"}, {glyphMarker, kPlan, "", "scout marker"}, {glyphPlan, kPlan, "", "plan end"},
		{'◄', kPointer, "", "objective"}, {glyphDest, kDest, "", "destination"}, {glyphBinder, kBind, "", "where you are bound"},
	}},
	{"People", []legendItem{
		{glyphCharacter, kCharacter, "", "player"}, {glyphTrainer, kDoor, "", "trainer"}, {glyphTrader, kDoor, "", "vendor"},
		{glyphBanker, kDoor, "", "banker"}, {glyphBinder, kDoor, "", "binder"}, {glyphGuard, kDoor, "", "guard"},
		{glyphTalker, kDoor, "", "quest person"}, {glyphBoard, kDoor, "", "board"}, {glyphDoor, kDoor, "", "door"},
		{'“', kBubble, "", "said, for 4 s"}, {'»', kBubble, "", "chat names you"},
	}},
	{"Quest", []legendItem{
		{glyphOffer, kMarkGold, "", "new"}, {glyphAsk, kMarkGold, "", "hand in"}, {glyphAsk, kMarkGrey, "", "in progress"},
		{glyphOffer, kMarkGrey, "", "not yet"}, {glyphSpeech, kPlan, "", "has something to say"},
		{glyphMob, kQuestMob, "", "quest mob"}, {glyphDoor, kNextDoor, "", "next door"},
	}},
	{"Events", []legendItem{
		{glyphScout, kPlan, "", "scout point"}, {glyphSpawn, kEvent, "", "raiders appear"}, {glyphGoal, kEvent, "", "raiders head for"},
	}},
	{"Creatures", []legendItem{
		{glyphMob, kMob, "", "mob"}, {'M', kTarget, "", "target"}, {glyphDeadMob, kMob, "", "dead"}, {glyphRare, kRare, "", "rare"},
		{glyphDrop, kDrop, "", "loot"}, {glyphLocked, kDrop, "", "not yours"}, {glyphCamp, kCamp, "", "camp"},
	}},
	{"Ground", []legendItem{
		{glyphBuilding, kGround, model.Building, "building"}, {glyphRock, kGround, model.Rock, "rock"}, {glyphWater, kGround, model.Water, "water"},
		{glyphFord, kGround, model.Ford, "ford"}, {glyphBridge, kGround, model.Bridge, "bridge"}, {glyphForest, kGround, model.Forest, "forest"},
		{glyphRoad, kGround, model.Road, "road"}, {glyphFloor, kGround, model.Floor, "floor"}, {glyphBounds, kBounds, "", "zone edge"},
	}},
}

const legendLabelW = 10

// shown is the glyph the map draws for the entry (the speech mark has an ASCII
// form).
func (it legendItem) shown() rune {
	if it.glyph == glyphSpeech {
		return speechGlyph()
	}
	return it.glyph
}

// listed says an entry is on the map being shown: there is a cell of its kind
// and glyph (the target is any glyph, in upper case). A nil set lists everything
// (the help's page).
func (it legendItem) listed(present marks) bool {
	if present == nil {
		return true
	}
	it.glyph = it.shown()
	if it.kind == kTarget {
		for k := range present {
			if k.k == kTarget {
				return true
			}
		}
		return false
	}
	if present[markKey{it.kind, it.glyph}] {
		return true
	}
	// A board with something to take is drawn in gold, still the board's glyph.
	return it.kind == kDoor && (present[markKey{kMarkGold, it.glyph}] || present[markKey{kMarkGrey, it.glyph}])
}

// legendLines is the legend at w cells, one labelled line for each kind of thing
// (wrapped under its label when it is too long), the glyphs drawn as the map
// draws them. It lists only the marks in present (D120), and a kind with none is
// left out.
func legendLines(m *model.Model, w int, st Styler, present marks) []string {
	var out []string
	for _, g := range legendGroups {
		label := g.label
		start := true
		line, plain := "", 0
		emit := func() {
			pre := strings.Repeat(" ", legendLabelW)
			if start {
				pre = st.Bold(fit(label, legendLabelW))
				start = false
			}
			out = append(out, pre+line)
			line, plain = "", 0
		}
		for _, it := range g.items {
			if !it.listed(present) {
				continue
			}
			text := string(it.shown()) + " " + it.word
			if plain > 0 && legendLabelW+plain+2+width(text) > w {
				emit()
			}
			if plain > 0 {
				line += "  "
				plain += 2
			}
			line += cellStyle(it.kind, it.area, st)(string(it.shown())) + " " + it.word
			plain += width(text)
		}
		if plain > 0 {
			emit()
		}
	}
	return out
}

// legendSide is the legend as a column w cells wide beside the large map (D120):
// each kind a bold heading with its marks under it, as many to a line as fit.
func legendSide(w int, st Styler, present marks) []string {
	var out []string
	for _, g := range legendGroups {
		var lines []string
		line, plain := "", 0
		for _, it := range g.items {
			if !it.listed(present) {
				continue
			}
			text := string(it.shown()) + " " + it.word
			if plain > 0 && 1+plain+2+width(text) > w {
				lines, line, plain = append(lines, " "+line), "", 0
			}
			if plain > 0 {
				line += "  "
				plain += 2
			}
			line += cellStyle(it.kind, it.area, st)(string(it.shown())) + " " + it.word
			plain += width(text)
		}
		if plain > 0 {
			lines = append(lines, " "+line)
			out = append(out, st.Bold(g.label))
			out = append(out, lines...)
		}
	}
	return out
}
