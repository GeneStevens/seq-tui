package screen

import (
	"fmt"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// The large map's page of the whole dale (Shift+M, SEQ-522): every world zone
// the server runs, by its name and level band, the zone lines out of each and
// the zone each leads to, and the way to it from the zone you stand in: the
// doors to go through, in order. The zones have no place on one picture (each
// has its own ground), so the page draws them as the map draws a door and you,
// D and @, with the server's names.

// DaleTitle is the page's title.
const DaleTitle = "Zone overview: the whole dale"

// daleSeg is a run of a line with its style.
type daleSeg struct {
	text  string
	style func(string) string
}

// daleLine is the segments at w cells, each in its style, cut with an ellipsis
// when too long and padded to w.
func daleLine(w int, segs ...daleSeg) string {
	var b strings.Builder
	used := 0
	for _, s := range segs {
		t := clean(s.text)
		if used+width(t) > w {
			t = strings.TrimRight(fit(t, w-used), " ")
			b.WriteString(s.style(t))
			used += width(t)
			break
		}
		b.WriteString(s.style(t))
		used += width(t)
	}
	return b.String() + strings.Repeat(" ", max(w-used, 0))
}

// daleHere is the zone of the region you stand in, "" when none is (an
// instance, or before the map).
func daleHere(m *model.Model, zones []*pb.RegionZone) string {
	for _, z := range zones {
		if m.Space != "" && z.GetMap().GetSpace() == m.Space {
			return z.GetId()
		}
	}
	for _, z := range zones {
		if m.Map != nil && z.GetMap().GetName() == m.Map.GetName() {
			return z.GetId()
		}
	}
	return ""
}

// daleExit is a zone line out of a zone: its door's name and the zone it leads to.
type daleExit struct {
	door, to string
}

// daleExits is each zone's zone lines, in the server's order.
func daleExits(links []*pb.ZoneLinePair) map[string][]daleExit {
	out := map[string][]daleExit{}
	name := func(e *pb.ZoneLineEnd) string { return firstNonBlank(e.GetName(), e.GetDoor()) }
	for _, l := range links {
		a, b := l.GetA(), l.GetB()
		out[a.GetZone()] = append(out[a.GetZone()], daleExit{name(a), b.GetZone()})
		out[b.GetZone()] = append(out[b.GetZone()], daleExit{name(b), a.GetZone()})
	}
	return out
}

// daleWays is the way from the zone from to every zone it reaches: the doors to
// go through, the fewest, in the server's order where two are as few.
func daleWays(from string, exits map[string][]daleExit) map[string][]string {
	ways := map[string][]string{from: nil}
	queue := []string{from}
	for len(queue) > 0 {
		z := queue[0]
		queue = queue[1:]
		for _, e := range exits[z] {
			if _, seen := ways[e.to]; seen {
				continue
			}
			ways[e.to] = append(append([]string(nil), ways[z]...), e.door)
			queue = append(queue, e.to)
		}
	}
	return ways
}

// daleBand is a zone's level band, "Lv 1-4", "" for a zone with no camps.
func daleBand(z *pb.RegionZone) string {
	lo, hi := z.GetLevelMin(), z.GetLevelMax()
	switch {
	case hi <= 0:
		return ""
	case lo <= 0 || lo == hi:
		return fmt.Sprintf("Lv %d", hi)
	}
	return fmt.Sprintf("Lv %d-%d", lo, hi)
}

func daleLines(m *model.Model, w, h int, st Styler) []string {
	plain := func(s string) string { return s }
	door := cellStyle(kDoor, "", st)
	you := cellStyle(kSelf, "", st)
	hint := fit(" M or Esc closes", w)
	r := m.Region
	var rows []string
	switch {
	case r == nil:
		rows = append(rows, fit(" asking the server…", w))
	case r.GetRefused() != "" || len(r.GetZones()) == 0:
		rows = append(rows, fit(" "+model.Words(firstNonBlank(r.GetRefused(), "unavailable")), w))
	}
	if r != nil {
		zones := r.GetZones()
		names := map[string]string{}
		for _, z := range zones {
			names[z.GetId()] = firstNonBlank(z.GetMap().GetName(), z.GetId())
		}
		zoneName := func(id string) string { return firstNonBlank(names[id], id) }
		exits := daleExits(r.GetLinks())
		here := daleHere(m, zones)
		var ways map[string][]string
		if here != "" {
			ways = daleWays(here, exits)
		}
		for _, z := range zones {
			head := []daleSeg{{" ", plain}}
			if z.GetId() == here {
				head = append(head, daleSeg{string(glyphSelf), you}, daleSeg{" ", plain})
			}
			head = append(head, daleSeg{zoneName(z.GetId()), st.Bold})
			if b := daleBand(z); b != "" {
				head = append(head, daleSeg{"  " + b, plain})
			}
			rows = append(rows, daleLine(w, head...))
			if way, ok := ways[z.GetId()]; ok && len(way) > 0 {
				segs := []daleSeg{{"   ", plain}, {string(glyphSelf), you}}
				for _, d := range way {
					segs = append(segs, daleSeg{" → ", plain}, daleSeg{string(glyphDoor), door}, daleSeg{" " + d, plain})
				}
				rows = append(rows, daleLine(w, segs...))
			}
			for _, e := range exits[z.GetId()] {
				rows = append(rows, daleLine(w, daleSeg{"   ", plain}, daleSeg{string(glyphDoor), door}, daleSeg{" " + e.door + " → " + zoneName(e.to), plain}))
			}
		}
	}
	if len(rows) > h-1 {
		rows = append(rows[:max(h-2, 0)], fit(" …", w))
	}
	return append(pad(rows, w, h-1), hint)
}
