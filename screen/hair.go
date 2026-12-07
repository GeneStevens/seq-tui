package screen

import (
	"strings"

	pb "github.com/GeneStevens/seq/protocol/seqv1"

	"github.com/GeneStevens/seq/agentkit"
)

// Hair (SW-056): the server lists style and colour ids; each client owns the
// words for them. These are the terminal's, and an id this table does not know
// is shown as the id with its underscores read as spaces, so a server that adds
// one is still understood.

// hairStyleNames are the names of the thirteen styles, m1 to m7 then f1 to f6.
var hairStyleNames = map[string]string{
	"m1": "short crop",
	"m2": "swept back",
	"m3": "long, tied back",
	"m4": "shaggy",
	"m5": "braided rows",
	"m6": "shaved sides, topknot",
	"m7": "bald",
	"f1": "long and loose",
	"f2": "high ponytail",
	"f3": "braided crown",
	"f4": "bun",
	"f5": "pixie cut",
	"f6": "twin braids",
}

// HairStyleName is a hair style id in words ("braided crown"); "" is the
// body's own hair, "default".
func HairStyleName(id string) string {
	if id == "" {
		return "default"
	}
	if n, ok := hairStyleNames[id]; ok {
		return n
	}
	return strings.ReplaceAll(id, "_", " ")
}

// HairColourName is a hair colour id in words ("dark brown"); "" is "default".
func HairColourName(id string) string {
	if id == "" {
		return "default"
	}
	return strings.ReplaceAll(id, "_", " ")
}

// HairWords is a chosen hair in a sentence: "auburn hair, braided crown",
// "auburn hair", "braided crown hair"; "" when neither is chosen.
func HairWords(style, colour string) string {
	switch {
	case style == "" && colour == "":
		return ""
	case style == "":
		return HairColourName(colour) + " hair"
	case colour == "":
		return HairStyleName(style) + " hair"
	}
	return HairColourName(colour) + " hair, " + HairStyleName(style)
}

// HairOptions are the choices of a list the server gave: the default first
// (the empty id, the body's own hair or today's colour), then the list.
func HairOptions(ids []string) []string { return append([]string{""}, ids...) }

// NextHair is the option after (or before) cur among the default and the listed
// ids, wrapping round; an id the list does not hold counts as the default.
func NextHair(ids []string, cur string, forward bool) string {
	opts := HairOptions(ids)
	at := 0
	for i, o := range opts {
		if o == cur {
			at = i
		}
	}
	if forward {
		return opts[(at+1)%len(opts)]
	}
	return opts[(at+len(opts)-1)%len(opts)]
}

// capital is s with its first letter a capital.
func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// hairChoice is one line of the hair choices, "Style  < Braided crown >", the
// option chosen by id between angle brackets.
func hairChoice(label string, name string) string {
	return label + " < " + capital(name) + " >"
}

// HairEdit is the picker's change of one character's hair, when it is open:
// the style and colour as they stand in it (ids, "" for the default), which of
// the two the keys move, and the lists the server gave. A list the server gave
// empty is no choice, and its line is not shown.
type HairEdit struct {
	ID, Name string
	Style    string
	Colour   string
	// Colours is the field the cursor is on: false the style, true the colour.
	Colours bool
	// StyleIDs and ColourIDs are the server's lists.
	StyleIDs, ColourIDs []string
}

// HairLooks says what the server's welcome lists: some style, some colour.
func HairLooks(styles, colours []string) bool { return len(styles) > 0 || len(colours) > 0 }

// hairLines are the editor's lines, the one under the cursor reversed.
func hairLines(h *HairEdit, w int, st Styler) []string {
	out := []string{st.Bold(fit(" Hair of "+h.Name+": free, and as often as you like. It shows the next time it plays.", w))}
	line := func(label, name string, on bool) {
		l := fit(" "+hairChoice(label, name), w)
		if on {
			l = st.Reverse(l)
		}
		out = append(out, l)
	}
	if len(h.StyleIDs) > 0 {
		line("Style ", HairStyleName(h.Style), !h.Colours)
	}
	if len(h.ColourIDs) > 0 {
		line("Colour", HairColourName(h.Colour), h.Colours || len(h.StyleIDs) == 0)
	}
	return append(out, st.Dim(fit(" Left / Right choose. Up / Down or Tab change line. Enter saves. Esc leaves it as it was.", w)))
}

// BodyHair is the body, then the hair, of a character in words: "female, auburn
// hair, braided crown", for the picker's line about the chosen character.
func BodyHair(body, style, colour string) string {
	w := body
	if h := HairWords(style, colour); h != "" {
		w = strings.TrimPrefix(w+", "+h, ", ")
	}
	return w
}

// lookWord is the body word then a chosen hair of an entity in view, by name.
func lookWord(e *pb.EntityState) string {
	return BodyHair(agentkit.BodyWord(e.GetBodyType()), e.GetHairStyle(), e.GetHairColour())
}
