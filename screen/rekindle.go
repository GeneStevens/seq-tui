package screen

import (
	"fmt"

	"github.com/GeneStevens/seq-tui/model"
)

// The Rekindling screen (D234): the server's preview of a Rekindling, step 1 of 2,
// with what starts over, what stays, the bank note and the classes to choose from.
// It decides nothing: the offer, its words and its token are the server's, a
// confirm is the typed command "rekindle confirm CLASS", and leaving the screen
// (or doing nothing) cancels, the offer lapsing by itself.

// Rekindle is the Rekindling screen, nil when closed: the NPC the preview was asked of.
type Rekindle struct {
	NPC string
}

// RekindleLines are the lines of the screen: the preview as the server told it.
func RekindleLines(m *model.Model, r *Rekindle, w, h int, st Styler) []string {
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
		add(fmt.Sprintf("   %s go to the bank, %s to the purse: held, and locked for deposits only until you next meet the gate.",
			itemsWord(info.GetBanked()), crownsWord(info.GetPurse())))
		after := model.RekindleTimes(info.GetCount())
		if t := info.GetTitle(); t != "" {
			after += ", " + t
		}
		if after != "" {
			add(" You would be: " + after)
		}
		rows = append(rows, "", st.Bold(fit(" Choose a class", w)))
		for _, c := range m.OfferClasses(o) {
			add("   " + c)
		}
		if left := (info.GetExpiresAtMs() - m.GameTimeMs) / 1000; info.GetExpiresAtMs() > 0 && left >= 0 {
			rows = append(rows, "", fit(fmt.Sprintf(" The offer holds for %d s.", left), w))
		}
	}
	for len(rows) < h-2 {
		rows = append(rows, "")
	}
	rows = append(rows, help(" Type /rekindle confirm CLASS to Rekindle · {Esc} leaves it: doing nothing cancels", w, st))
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
