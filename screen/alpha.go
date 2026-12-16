package screen

import "github.com/GeneStevens/seq-tui/model"

// alphaLines is the ALPHA tag and the alpha notice, wrapped, then a blank row.
func alphaLines(w int, st Styler) []string {
	var rows []string
	for i, l := range wrap("ALPHA  "+model.AlphaNotice, max(w-2, 10)) {
		l = " " + l
		if i == 0 {
			l = st.Bold(fit(l, w))
		} else {
			l = fit(l, w)
		}
		rows = append(rows, l)
	}
	return append(rows, "")
}
