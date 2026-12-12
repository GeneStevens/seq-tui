package screen

import (
	"fmt"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// The Rekindling screen (D234): the server's preview of a Rekindling, step 1 of 2,
// with what starts over, what stays, the bank note and the classes to choose from.
// It decides nothing: the offer, its words and its token are the server's, a
// confirm is the typed command "rekindle confirm CLASS", and leaving the screen
// (or doing nothing) cancels, the offer lapsing by itself.

// Rekindle is the Rekindling screen, nil when closed: the NPC the preview was asked
// of and the page it shows. The same screen holds the rewards' pages (D235): the
// embers and boons, the Echo and the Roll of the Hearth, whose Filter names the
// list shown ("" every list).
type Rekindle struct {
	NPC    string
	Page   string // "" the preview, PageEmbers, PageEcho or PageRoll
	Filter string // PageRoll: "all", "season", "recent" or "vows", "" for every list
}

// The pages of the Rekindling screen besides the preview.
const (
	PageEmbers = "embers"
	PageEcho   = "echo"
	PageRoll   = "roll"
)

// RekindleTitle is the screen's title for its page.
func RekindleTitle(r *Rekindle) string {
	switch r.Page {
	case PageEmbers:
		return "Embers and boons"
	case PageEcho:
		return "Your Echo"
	case PageRoll:
		return "The Roll of the Hearth"
	}
	return "Rekindling"
}

// RekindleLines are the lines of the screen: the preview as the server told it, or
// the page of the rewards the player asked for.
func RekindleLines(m *model.Model, r *Rekindle, w, h int, st Styler) []string {
	switch r.Page {
	case PageEmbers:
		return embersLines(m, w, h, st)
	case PageEcho:
		return echoLines(m, w, h, st)
	case PageRoll:
		return rollLines(m, r.Filter, w, h, st)
	}
	rows := []string{st.Bold(fit(" Rekindling at "+m.NPCTitled(r.NPC), w)), ""}
	add := func(l string) { rows = append(rows, fit(l, w)) }
	wrap := func(prefix, l string) { rows = append(rows, wrapped(l, w, prefix)...) }
	o := m.Offer
	switch {
	case o == nil:
		add(" Asking for the preview…")
		if t := m.RekindleWords(); t != "" {
			wrap(" ", t)
		}
	case o.Expired(m.GameTimeMs):
		add(" That offer has lapsed: ask again with the rekindle command.")
	default:
		if o.Text != "" {
			wrap(" ", o.Text)
			rows = append(rows, "")
		}
		info := o.Info
		if len(info.GetResets()) > 0 {
			rows = append(rows, st.Bold(fit(" Starts over", w)))
			for _, l := range info.GetResets() {
				wrap("   - ", l)
			}
		}
		if len(info.GetStays()) > 0 {
			rows = append(rows, st.Bold(fit(" Stays", w)))
			for _, l := range info.GetStays() {
				wrap("   - ", l)
			}
		}
		rows = append(rows, "", st.Bold(fit(" The bank and purse", w)))
		if info.GetBankKept() {
			add("   Your bank and purse stay open: nothing is locked.")
		} else {
			add(fmt.Sprintf("   %s go to the bank, %s to the purse: held, and locked for deposits only until you next meet the gate.",
				itemsWord(info.GetBanked()), crownsWord(info.GetPurse())))
		}
		after := model.RekindleTimes(info.GetCount())
		if t := info.GetTitle(); t != "" {
			after += ", " + t
		}
		if after != "" {
			add(" You would be: " + after)
		}
		if info.GetEmbers() > 0 {
			add(fmt.Sprintf(" Embers unspent after it: %d", info.GetEmbers()))
		}
		rows = append(rows, "", st.Bold(fit(" Choose a class", w)))
		for _, c := range m.OfferClasses(o) {
			add("   " + c)
		}
		if len(info.GetVows()) > 0 {
			rows = append(rows, "", st.Bold(fit(" Vows you may take for the run (none gives power; the server breaks and keeps them)", w)))
			for _, v := range info.GetVows() {
				add("   " + v)
			}
		}
		if len(info.GetEchoes()) > 0 || info.GetEcho() != "" {
			rows = append(rows, "", st.Bold(fit(" Echoes you may take for your later runs", w)))
			if info.GetEcho() != "" {
				add("   Yours now: " + info.GetEcho() + " (kept when you choose none)")
			}
			for _, e := range info.GetEchoes() {
				wrap("   ", echoOption(m, e))
			}
		}
		if left := (info.GetExpiresAtMs() - m.GameTimeMs) / 1000; info.GetExpiresAtMs() > 0 && left >= 0 {
			rows = append(rows, "", fit(fmt.Sprintf(" The offer holds for %d s.", left), w))
		}
	}
	for len(rows) < h-2 {
		rows = append(rows, "")
	}
	rows = append(rows, help(rekindleHelp(o), w, st))
	rows = append(rows, "")
	return pad(rows[:min(len(rows), h)], w, h)
}

// itemsWord says how many items: "no items", "1 item", "4 items".
func itemsWord(n uint32) string {
	switch n {
	case 0:
		return "No items"
	case 1:
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

// rekindleHelp is the last line of the preview: how to confirm, with the vows and
// the Echo only where the server offered them.
func rekindleHelp(o *model.RekindleOffer) string {
	var info *pb.RekindlePreviewInfo
	if o != nil {
		info = o.Info
	}
	cmd := "/rekindle confirm CLASS"
	if len(info.GetVows()) > 0 {
		cmd += " [VOW ...]"
	}
	if len(info.GetEchoes()) > 0 {
		cmd += " [echo=CLASS:ABILITY]"
	}
	return " Type " + cmd + " to Rekindle · {Esc} leaves it: doing nothing cancels"
}

// echoOption says an Echo on offer in a line: "Bash (warrior:warrior-bash, level 1, mana) for: cleric".
func echoOption(m *model.Model, e *pb.EchoOption) string {
	name := firstNonBlank(e.GetName(), e.GetAbilityId())
	line := fmt.Sprintf("%s (%s, level %d", name, model.EchoRef(e.GetClassId(), e.GetAbilityId()), e.GetLevel())
	if e.GetResource() != "" {
		line += ", paid from " + e.GetResource()
	}
	line += ")"
	if fc := e.GetForClasses(); len(fc) > 0 {
		line += " for: " + strings.Join(fc, ", ")
	}
	return line
}

func firstNonBlank(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
