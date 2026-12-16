package scenario_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/GeneStevens/seq-tui/scenario"
	"github.com/GeneStevens/seq/testserver"
)

// Legibility (D76): the marks, the pointer and the hints along First Steps. The
// server says which person, board or door matters (objective hints); the screen
// marks them by shape, points to the objective when it is off the map, names it
// on the status line, and says which key does what next to a door or a person.

// mapPart is the map box of a screen of that width: its rows, cut before the
// right-hand panels.
func mapPart(screen string, w int) string {
	rw := min(max(w*3/10, 28), 44)
	var out []string
	for _, l := range strings.Split(screen, "\n") {
		if strings.HasPrefix(l, "┌─ Abilities") || strings.HasPrefix(l, "┌─ Events") {
			break
		}
		if r := []rune(l); len(r) >= w {
			out = append(out, string(r[:w-rw]))
		}
	}
	return strings.Join(out, "\n")
}

func lastRow(screen string) string {
	rows := strings.Split(screen, "\n")
	return rows[len(rows)-1]
}

func hintRow(screen string) string {
	rows := strings.Split(screen, "\n")
	return rows[len(rows)-2]
}

var pointer = func(name string) *regexp.Regexp {
	return regexp.MustCompile(`[◄►▲▼◤◥◣◢] ` + name + ` \d+m|` + name + ` \d+m [◄►▲▼◤◥◣◢]`)
}

func TestMarksPointerAndHintsAlongFirstSteps(t *testing.T) {
	w := scenario.New(t, testserver.Options{Zones: scenario.Town, Accounts: townAccount()})
	p := w.NewCharacter("ann")
	makeWarrior(p, "Hale")

	w.Step("Tamsin is where the first step is to be done", func() {
		for _, sz := range [][2]int{{140, 45}, {80, 24}} {
			s := p.Screen(sz[0], sz[1])
			if sz[0] == 140 && !strings.Contains(s, "Tamsin Hale  2m S [ready to hand in]") {
				t.Errorf("%v: Nearby does not say Tamsin Hale has a step to hand in:\n%s", sz, s)
			}
			// At 80 x 24 a map row is about 4.5 m tall, so Tamsin, 2 m south of the
			// start, shares the character's cell and the @ is drawn over her ?.
			if sz[0] == 140 && !strings.Contains(mapPart(s, sz[0]), "g?") {
				t.Errorf("%v: no ? beside her g on the map:\n%s", sz, s)
			}
			if st := lastRow(s); !strings.Contains(st, "→ Talk to Tamsin Hale") {
				t.Errorf("%v: the status line does not name the objective: %q", sz, st)
			}
		}
		s := p.Screen(140, 45)
		for _, want := range []string{"Tamsin Hale <", "Hawthorn Square"} {
			if !strings.Contains(s, want) {
				t.Errorf("lacks %q:\n%s", want, s)
			}
		}
		if h := hintRow(s); !strings.Contains(h, "G: talk to Tamsin Hale <") {
			t.Errorf("hint line: %q", h)
		}
		p.Golden("marks_tamsin")
	})

	w.Step("then the class trainer, off the map", func() {
		talkTo(t, w, p, "greeter")
		p.Press("esc")
		w.Advance(time.Second)
		for _, sz := range [][2]int{{140, 45}, {80, 24}} {
			s := p.Screen(sz[0], sz[1])
			if st := lastRow(s); !strings.Contains(st, "→ Talk to Gorran Stoutarm") {
				t.Errorf("%v: the status line: %q", sz, st)
			}
			// Nearby is short here (the quest text is long): the first person in it is the board.
			if !strings.Contains(s, "<Jobs for the Downs>") && !strings.Contains(s, "<Warrior Trainer>") && !strings.Contains(s, "<Watch Greeter>") && sz[0] == 140 {
				t.Errorf("%v: Nearby does not show the title:\n%s", sz, s)
			}
		}
		// The map now takes in the whole town from the square (Thornwick's view radius
		// is 35 m, not 20), so Gorran is on it from the start, where he was at its
		// edge: the walk east, along Gatehouse Way, puts him off the 140 x 45 map
		// again. The 80 x 24 map is coarser still and holds the whole town wherever
		// the character stands, so there his own mark shows where he is (the pointer
		// is for what lies off the map, and is drawn only then).
		walkVia(t, w, p, [2]int64{104000, 45000})
		for _, sz := range [][2]int{{140, 45}, {80, 24}} {
			s := p.Screen(sz[0], sz[1])
			if sz[0] == 140 && !pointer("Gorran").MatchString(mapPart(s, sz[0])) {
				t.Errorf("%v: no pointer to Gorran at the edge of the map:\n%s", sz, s)
			}
			if sz[0] == 80 && !strings.Contains(mapPart(s, sz[0]), "!") {
				t.Errorf("%v: no ! for Gorran on the map:\n%s", sz, s)
			}
			if st := lastRow(s); !strings.Contains(st, "→ Talk to Gorran Stoutarm") {
				t.Errorf("%v: the status line: %q", sz, st)
			}
		}
		p.Golden("marks_pointer_trainer")
		walkVia(t, w, p, [2]int64{60000, 68000}, [2]int64{60000, 73000}, [2]int64{16000, 73000})
		if h := hintRow(p.Screen(140, 45)); !strings.Contains(h, "G: talk to Gorran Stoutarm <Warrior Trainer>") {
			t.Errorf("at the trainer, the hint line: %q", h)
		}
		talkTo(t, w, p, "trainer-warrior")
		p.Press("esc")
		w.Advance(time.Second)
	})

	w.Step("then the board", func() {
		walkVia(t, w, p, [2]int64{60000, 73000}, [2]int64{60000, 45000}, [2]int64{57000, 45000}, [2]int64{57000, 36000}) // 4 m south of the board: 1 m away, it shares the character's map cell and the @ hides its &
		s := p.Screen(140, 45)
		if !strings.Contains(s, "→ Take a contract") || !strings.Contains(s, "[step 3]") || !strings.Contains(mapPart(s, 140), "&") {
			t.Errorf("at the board:\n%s", s)
		}
		p.Press("g", "1", "enter")
		notice(t, p, "ok", false)
		p.Press("esc", "esc")
		w.Advance(time.Second)
	})

	w.Step("then the East Gate", func() {
		for _, sz := range [][2]int{{140, 45}, {80, 24}} {
			s := p.Screen(sz[0], sz[1])
			if st := lastRow(s); !strings.Contains(st, "→ East Gate") {
				t.Errorf("%v: the status line does not name the gate: %q", sz, st)
			}
		}
		walkVia(t, w, p, [2]int64{57000, 45000}, [2]int64{108000, 45000})
		s := p.Screen(140, 45)
		if !strings.Contains(s, "[next door]") || !strings.Contains(mapPart(s, 140), "D") {
			t.Errorf("the next door is not marked on the way to it:\n%s", s)
		}
		// The East Gate door stands at x 117.5 m (the wall gap), 3.5 m past its place marker;
		// the walk stops within 3 m of its point.
		walkVia(t, w, p, [2]int64{118000, 45000})
		for _, sz := range [][2]int{{140, 45}, {80, 24}} {
			s := p.Screen(sz[0], sz[1])
			if h := hintRow(s); !strings.Contains(h, "E: go through the East Gate to the Thornwick Downs") {
				t.Errorf("%v: the door hint: %q\n%s", sz, h, s)
			}
		}
		p.Golden("marks_door_hint")
		p.Press("e")
		p.Eventually("the Downs", inSpace("Thornwick Downs"))
	})
}
