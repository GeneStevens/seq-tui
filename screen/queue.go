package screen

import (
	"fmt"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
)

// The login queue (D256): a select the server holds in line while the world is
// full. The view is the server's own words, which carry the place, and the place
// itself in the title; it stands where the picker or the creation screen was
// until the snapshot comes.

// queueKeys are the keys of the in-line view: quitting closes the connection,
// which gives the place up.
var queueKeys = [][2]string{
	{"Ctrl+C", "quit (gives up the place in line)"},
}

// InLine says whether the screen is the in-line view: the server holds the
// select in line, and the picker or the creation screen is open behind it.
func InLine(m *model.Model, v View) bool {
	return m.Queue != "" && (v.Picker != nil || v.Create != nil)
}

// queueTitle is the in-line view's title, with the place when the server's
// words give one.
func queueTitle(m *model.Model) string {
	if p := m.QueuePlace(); p > 0 {
		return fmt.Sprintf("In line: %d", p)
	}
	return "In line"
}

func queueLines(m *model.Model, w, h int, st Styler) []string {
	var rows []string
	rows = append(rows, fit("", w))
	for _, l := range wrapped(m.Queue, w, " ") {
		rows = append(rows, st.Bold(l))
	}
	var tail []string
	for _, l := range keyTable(queueKeys, w) {
		tail = append(tail, help(l, w, st))
	}
	for len(rows)+len(tail) < h {
		rows = append(rows, strings.Repeat(" ", w))
	}
	rows = rows[:min(len(rows), max(h-len(tail), 0))]
	return append(rows, tail...)
}
