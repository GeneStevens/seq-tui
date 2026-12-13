package screen

import (
	"fmt"
	"strings"
	"time"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// The Rekindling's rewards (D235): the pages of the Rekindling screen for embers
// and boons, the Echo and the Roll of the Hearth. Each shows what the server sent
// and the typed command for the next step; no number or rule is the client's.

// startPage is a page's first rows: its title and a blank.
func startPage(title string, w int, st Styler) []string {
	return []string{st.Bold(fit(" "+title, w)), ""}
}

// finishPage fills a page to h rows and ends it with its help line.
func finishPage(rows []string, helpMarkup string, w, h int, st Styler) []string {
	for len(rows) < h-2 {
		rows = append(rows, "")
	}
	rows = append(rows, help(helpMarkup, w, st), "")
	return pad(rows[:min(len(rows), h)], w, h)
}

// secondsLeft says how long a preview holds, "" when it does not say or has lapsed.
func secondsLeft(expiresMs, now int64) string {
	if expiresMs <= 0 || expiresMs < now {
		return ""
	}
	return fmt.Sprintf("The offer holds for %d s.", (expiresMs-now)/1000)
}

// embersLines are the Embers page: the embers earned, spent and unspent, the
// boons held and their ranks, the vows of the run and their totals, and the
// preview of a boon when one is held.
func embersLines(m *model.Model, w, h int, st Styler) []string {
	rows := startPage("Embers and boons", w, st)
	add := func(l string) { rows = append(rows, fit(l, w)) }
	wrap := func(prefix, l string) { rows = append(rows, wrapped(l, w, prefix)...) }
	k := m.Self.Rekindle
	if !m.HasRewards() && m.BoonPrev == nil {
		add(" You have no embers, boons or vows.")
		return finishPage(rows, " {Esc} leaves it", w, h, st)
	}
	add(fmt.Sprintf(" Embers: %d earned, %d spent, %d unspent; %d may still buy boons.", k.GetEmbers(), k.GetSpent(), m.Unspent(), k.GetEmberCapLeft()))
	rows = append(rows, "", st.Bold(fit(" Boons", w)))
	if len(k.GetBoons()) == 0 {
		add("   none yet")
	}
	for _, b := range k.GetBoons() {
		add(fmt.Sprintf("   %-18s rank %d  %s  (%s)", firstNonBlank(b.GetName(), b.GetId()), b.GetRanks(), model.BoonEffect(b), b.GetId()))
	}
	if len(k.GetVows()) > 0 || len(k.GetVowCounts()) > 0 {
		rows = append(rows, "", st.Bold(fit(" Vows", w)))
		for _, v := range k.GetVows() {
			add(fmt.Sprintf("   %-18s %s", v.GetId(), model.VowState(v)))
		}
		for _, c := range k.GetVowCounts() {
			add(fmt.Sprintf("   %s over all your runs: taken %d, broken %d, kept %d", c.GetId(), c.GetTaken(), c.GetBroken(), c.GetKept()))
		}
	}
	if k.GetPrivate() {
		rows = append(rows, "")
		add(" You are off the Roll of the Hearth and out of its news (set public on puts you back).")
	}
	if o := m.BoonPrev; o != nil {
		rows = append(rows, "", st.Bold(fit(" An ember would buy", w)))
		switch {
		case o.Expired(m.GameTimeMs):
			add("   That offer has lapsed: ask again with the boon command.")
		default:
			if o.Text != "" {
				wrap("   ", o.Text)
			}
			i := o.Info
			add(fmt.Sprintf("   %s: rank %d of %d, %d%% of the base %s; %d ember(s) unspent, %d may still buy boons after this one.",
				firstNonBlank(i.GetName(), i.GetBoonId()), i.GetRanks(), i.GetMaxRanks(), i.GetPct(), strings.ReplaceAll(i.GetStat(), "_", " "), i.GetUnspent(), i.GetCapLeft()))
			add("   A spent ember is final: it cannot be taken back.")
			if s := secondsLeft(i.GetExpiresAtMs(), m.GameTimeMs); s != "" {
				add("   " + s)
			}
		}
	}
	line := " /boon ID previews what an ember buys · {Esc} leaves it"
	if o := m.BoonPrev; o != nil && !o.Expired(m.GameTimeMs) {
		line = " Type /boon confirm " + o.Info.GetBoonId() + " to spend the ember, for good · {Esc} leaves it: doing nothing cancels"
	}
	return finishPage(rows, line, w, h, st)
}

// echoLines are the Echo page: the character's Echo and its key, else the Echoes
// it may choose at the NPC, and the preview of one when held.
func echoLines(m *model.Model, w, h int, st Styler) []string {
	rows := startPage("Your Echo", w, st)
	add := func(l string) { rows = append(rows, fit(l, w)) }
	wrap := func(prefix, l string) { rows = append(rows, wrapped(l, w, prefix)...) }
	k := m.Self.Rekindle
	switch e := k.GetEcho(); {
	case e != nil:
		state := fmt.Sprintf("key %d", e.GetSlot())
		if !e.GetActive() {
			state = "silent: your class cannot use it here"
		}
		add(fmt.Sprintf(" %s (%s), %s", firstNonBlank(e.GetName(), e.GetAbilityId()), model.EchoRef(e.GetClassId(), e.GetAbilityId()), state))
		if e.GetResource() != "" {
			add(" Paid from " + e.GetResource() + ".")
		}
		add(" It changes only at your next Rekindling.")
	case len(k.GetEchoOffer()) > 0:
		add(" You have no Echo yet. You may choose one at the Rekindling NPC, and it changes only at a Rekindling:")
		for _, o := range k.GetEchoOffer() {
			wrap("   ", echoOption(m, o))
		}
	default:
		add(" You have no Echo, and none is on offer.")
	}
	if o := m.EchoPrev; o != nil {
		rows = append(rows, "", st.Bold(fit(" Previewed", w)))
		if o.Expired(m.GameTimeMs) {
			add("   That offer has lapsed: ask again with the echo command.")
		} else {
			if o.Text != "" {
				wrap("   ", o.Text)
			}
			i := o.Info
			add(fmt.Sprintf("   %s (%s), level %d, key %d", firstNonBlank(i.GetName(), i.GetAbilityId()), o.Ref(), i.GetLevel(), i.GetSlot()))
			if s := secondsLeft(i.GetExpiresAtMs(), m.GameTimeMs); s != "" {
				add("   " + s)
			}
		}
	}
	line := " {Esc} leaves it"
	switch {
	case m.EchoPrev != nil && !m.EchoPrev.Expired(m.GameTimeMs):
		line = " Type /echo confirm " + m.EchoPrev.Ref() + " to take it · {Esc} leaves it: doing nothing cancels"
	case k.GetEcho() == nil && len(k.GetEchoOffer()) > 0:
		line = " /echo CLASS:ABILITY shows one at the NPC · {Esc} leaves it"
	}
	return finishPage(rows, line, w, h, st)
}

// rankLines are the lines of a list of the Roll: place, name with title and count.
func rankLines(rs []*pb.RollRank, none string) []string {
	if len(rs) == 0 {
		return []string{"   " + none}
	}
	var out []string
	for i, r := range rs {
		out = append(out, fmt.Sprintf("   %2d. %s  %d", i+1, model.Titled(r.GetName(), r.GetTitle()), r.GetCount()))
	}
	return out
}

// classNamed is a class by its name on the menu, else its id.
func classNamed(m *model.Model, id string) string {
	if n := m.Class(id).GetName(); n != "" {
		return n
	}
	return id
}

// seasonLine says the season and its end, or that the world has none.
func seasonLine(r *pb.RollBoard) string {
	if r.GetSeason() == 0 {
		return "This world keeps no seasons."
	}
	line := fmt.Sprintf("Season %d", r.GetSeason())
	if e := r.GetSeasonEndMs(); e > 0 {
		line += ", ends " + time.UnixMilli(e).UTC().Format("2 Jan 2006")
	}
	return line + "."
}

// rollLines are the Roll page: the server's lists as it sent them, the one the
// filter names or every one, with the season.
func rollLines(m *model.Model, filter string, w, h int, st Styler) []string {
	rows := startPage("The Roll of the Hearth", w, st)
	add := func(l string) { rows = append(rows, fit(l, w)) }
	r := m.Roll
	if r == nil {
		add(" The Roll has not been read: go to its board and type /roll.")
		return finishPage(rows, " {Esc} leaves it", w, h, st)
	}
	add(" " + seasonLine(r))
	show := func(what string) bool { return filter == "" || filter == what }
	if show("all") {
		rows = append(rows, "", st.Bold(fit(" Most Rekindlings, all time", w)))
		for _, l := range rankLines(r.GetAllTime(), "nobody yet") {
			add(l)
		}
	}
	if show("season") {
		rows = append(rows, "", st.Bold(fit(" Most Rekindlings this season", w)))
		if r.GetSeason() == 0 {
			add("   no seasons here")
		} else {
			for _, l := range rankLines(r.GetThisSeason(), "nobody yet") {
				add(l)
			}
		}
	}
	if show("recent") {
		rows = append(rows, "", st.Bold(fit(" Most recent Rekindlings", w)))
		if len(r.GetRecent()) == 0 {
			add("   nobody yet")
		}
		for _, x := range r.GetRecent() {
			line := fmt.Sprintf("   %s (%d): %s to %s", model.Titled(x.GetName(), x.GetTitle()), x.GetCount(), classNamed(m, x.GetClassFrom()), classNamed(m, x.GetClassTo()))
			if x.GetAtMs() > 0 {
				line += ", " + time.UnixMilli(x.GetAtMs()).UTC().Format("2 Jan 15:04")
			}
			add(line)
		}
	}
	if show("vows") {
		rows = append(rows, "", st.Bold(fit(" Keepers of the vows", w)))
		if len(r.GetVows()) == 0 {
			add("   nobody yet")
		}
		for _, v := range r.GetVows() {
			add("   " + v.GetVow())
			for _, l := range rankLines(v.GetKeepers(), "nobody yet") {
				add("  " + l)
			}
		}
	}
	return finishPage(rows, " /roll [all|season|recent|vows] reads it again at its board · {Esc} leaves it", w, h, st)
}

// rewardLines are the Rekindling's rewards on the character sheet (D235): the
// boons held (their numbers are already in the stats below), the vows of the run
// and the Echo, one line each, and none for what the server has not sent.
func rewardLines(m *model.Model, w int) []string {
	k := m.Self.Rekindle
	var rows []string
	bs := k.GetBoons()
	if len(bs) == 0 {
		bs = m.Self.Sheet.GetBoons() // the sheet's own list, where the record has none
	}
	if len(bs) > 0 {
		var parts []string
		for _, b := range bs {
			parts = append(parts, fmt.Sprintf("%s %d", firstNonBlank(b.GetName(), b.GetId()), b.GetRanks()))
		}
		rows = append(rows, wrapped("Boons: "+strings.Join(parts, ", "), w, " ")...)
	}
	if vs := k.GetVows(); len(vs) > 0 {
		var parts []string
		for _, v := range vs {
			parts = append(parts, v.GetId()+" ("+model.VowState(v)+")")
		}
		rows = append(rows, wrapped("Vows: "+strings.Join(parts, ", "), w, " ")...)
	}
	if e := k.GetEcho(); e != nil {
		state := fmt.Sprintf("key %d", e.GetSlot())
		if !e.GetActive() {
			state = "silent"
		}
		rows = append(rows, fit(fmt.Sprintf(" Echo: %s, %s", firstNonBlank(e.GetName(), e.GetAbilityId()), state), w))
	}
	return rows
}
