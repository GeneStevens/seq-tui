//go:build e2e

package app_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/scenario"
	"github.com/GeneStevens/seq-tui/screen"
	"github.com/GeneStevens/seq/core"
	"github.com/GeneStevens/seq/testserver"
)

// The release check: the terminal client played against a real seqd running
// seq-world's Thornwick packs, one check per feature, each with a transcript
// under testdata/release-check (docs/release-check.md lists them). A transcript
// is what a player did and saw: the keys and commands, the status line after
// each, and the screen at the points that matter. It is compared with the file,
// as the golden screens are (SEQ_GOLDEN=1 rewrites them after review).
//
// It is in the end-to-end lane (go test -tags e2e ./app -run TestRelease): the
// world is seq-world's main at releaseWorld, which is not the version go.mod pins
// for the unit lane's scenarios (those goldens are of the pinned world), and the
// checks run a server each and move its clock by minutes.

// releaseWorldVersion is the seq-world version the checks play on: the module is
// fetched into the module cache (without touching go.mod) and its packs are served.
const releaseWorldVersion = "v0.0.0-20261214063149-4d1caa1ea1bc"

func init() {
	if os.Getenv(scenario.EnvWorld) != "" {
		return // a checkout of seq-world under work, named by the caller
	}
	out, err := exec.Command("go", "mod", "download", "-json", "github.com/GeneStevens/seq-world@"+releaseWorldVersion).Output()
	var mod struct{ Dir string }
	if err == nil && json.Unmarshal(out, &mod) == nil && mod.Dir != "" {
		os.Setenv(scenario.EnvWorld, filepath.Join(mod.Dir, "packs"))
	}
}

// command types a command line.
func command(p *scenario.Player, line string) {
	p.Type("/" + strings.TrimPrefix(line, "/") + "\r")
}

// choose moves the picker's cursor to the character called name.
func choose(t *testing.T, p *scenario.Player, name string) {
	t.Helper()
	for i := 0; i < 5; i++ {
		if strings.Contains(p.Screen(80, 24), "> "+name) {
			return
		}
		p.Press("down")
	}
	t.Fatalf("no row for %s:\n%s", name, p.Screen(80, 24))
}

const tick = scenario.Tick

// transcript is the record of one check.
type transcript struct {
	t    *testing.T
	name string
	b    strings.Builder
}

func newTranscript(t *testing.T, name string) *transcript { return &transcript{t: t, name: name} }

// say adds a line of the check's own: what it does and what it expects.
func (r *transcript) say(format string, a ...any) {
	fmt.Fprintf(&r.b, format+"\n", a...)
}

// do types a command line and records it with the status line it left.
func (r *transcript) do(p *scenario.Player, line string) {
	r.t.Helper()
	command(p, line)
	r.status(p, "> /"+strings.TrimPrefix(line, "/"))
}

// press sends keys and records them with the status line.
func (r *transcript) press(p *scenario.Player, what string, keys ...string) {
	r.t.Helper()
	p.Press(keys...)
	r.status(p, "> keys: "+what)
}

func (r *transcript) status(p *scenario.Player, what string) {
	n, bad := p.Notice()
	if bad {
		n += "  [refused]"
	}
	r.say("%s\n    status: %s", what, n)
}

// screen adds the player's screen at 100 x 32, plain.
func (r *transcript) screen(p *scenario.Player, title string) {
	r.t.Helper()
	r.say("--- screen: %s", title)
	r.b.WriteString(trimRight(scenarioScreen(p)))
	r.say("---")
}

func scenarioScreen(p *scenario.Player) string { return p.Screen(100, 32) }

func trimRight(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// done compares the transcript with testdata/release-check/NAME.txt.
func (r *transcript) done() {
	r.t.Helper()
	got := r.b.String()
	file := filepath.Join("..", "testdata", "release-check", r.name+".txt")
	if os.Getenv(scenario.EnvGolden) == "1" {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			r.t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file)
	if err != nil {
		r.t.Fatalf("%s: %v (make golden writes it)", file, err)
	}
	if got != string(want) {
		r.t.Errorf("%s differs from its transcript (SEQ_GOLDEN=1 rewrites it after review)\n--- got\n%s--- want\n%s", file, got, want)
	}
}

// has fails the check when the screen lacks (or, with a leading "!", has) the text.
func (r *transcript) has(p *scenario.Player, ok bool, what string, texts ...string) {
	r.t.Helper()
	s := p.Screen(100, 32)
	for _, x := range texts {
		if strings.Contains(s, x) != ok {
			r.say("FAIL: %s: %q %s", what, x, map[bool]string{true: "is missing", false: "is there"}[ok])
			r.t.Errorf("%s: %q on the screen: want %v:\n%s", what, x, ok, s)
		}
	}
}

// offer records and checks the standing the server told for the NPC's train offer.
func (r *transcript) offer(p *scenario.Player, npc, want string) {
	r.t.Helper()
	var got string
	p.Model(func(m *model.Model) { got = m.OfferStandingOf(npc, model.OfferTrain, "").GetStanding() })
	r.say("server's standing for %s's train offer: %s (want %s)", npc, got, want)
	if got != want {
		r.say("FAIL: standing %q, want %q", got, want)
		r.t.Errorf("%s train standing %q, want %q", npc, got, want)
	}
}

func releaseWorld(t *testing.T, classed map[string]string) *scenario.World {
	t.Helper()
	names := map[string]string{}
	for id := range classed {
		names[id] = strings.ToUpper(id[:1]) + id[1:]
	}
	return scenario.New(t, testserver.Options{Zones: scenario.Town, Accounts: []testserver.Account{{Name: "ann", Home: scenario.Thornwick, Classed: classed, Names: names}}})
}

// Standing: Ormond Quill answers a warrior as the wizards' trainer: words for
// where to go, no Train in the conversation.
func TestReleaseStandingWarriorAtTheWizardTrainer(t *testing.T) {
	r := newTranscript(t, "01-ormond-warrior")
	w := releaseWorld(t, map[string]string{"hale": "warrior"})
	w.Place("ann", "hale", 64000, 73000)
	p := w.Login("ann", "hale")
	r.say("Hale, a level 1 Warrior, stands by Ormond Quill (Wizard Trainer) on Trainers' Lane.")
	r.press(p, "G (talk to the nearest person)", "g")
	r.screen(p, "the conversation")
	r.has(p, true, "elsewhere words", "Gorran", "Stoutarm's yard")
	r.has(p, false, "no actions offered", "What they can do for you")
	r.offer(p, "trainer-wizard", "elsewhere")
	r.done()
}

// Standing: a level 1 Wizard gets Ormond's not-yet words, Train is not listed,
// and Enter on a lesson of the traders' screen says why, sending nothing.
func TestReleaseStandingLowWizardAtTheWizardTrainer(t *testing.T) {
	r := newTranscript(t, "02-ormond-wizard")
	w := releaseWorld(t, map[string]string{"wyn": "wizard"})
	w.Place("ann", "wyn", 64000, 73000)
	p := w.Login("ann", "wyn")
	r.say("Wyn, a level 1 Wizard, stands by Ormond Quill.")
	r.press(p, "G (talk)", "g")
	r.screen(p, "the conversation")
	r.has(p, true, "not-yet words", "Not yet, I'm afraid")
	r.has(p, false, "no actions offered", "What they can do for you")
	r.offer(p, "trainer-wizard", model.StandNotYet)
	r.press(p, "Esc, N (traders in view), Enter on Flame Dart", "esc", "n", "enter")
	r.press(p, "Down, Down, Down, Enter on Glyphshield (level 3)", "down", "down", "down", "enter")
	r.screen(p, "the trainer's lessons")
	if n, _ := p.Notice(); !strings.Contains(n, "won't teach you yet: you need level 3") {
		r.say("FAIL: the reason is not said: %q", n)
		t.Errorf("status %q lacks the not-yet reason", n)
	}
	r.done()
}

// Rekindling, its rewards, and the Roll: a character at the level cap that has
// felled the Warren Chief previews and confirms with a vow at Isolde Fenn's
// hearth, reads its embers, spends one on a boon, finds itself on the Roll at the
// board, and goes off it with /set public off.
func TestReleaseRekindlingEmbersBoonRollAndPublicOff(t *testing.T) {
	r := newTranscript(t, "03-rekindle-rewards-roll")
	w := releaseWorld(t, map[string]string{"hale": "warrior"})
	w.Place("ann", "hale", 62000, 50000) // between Isolde Fenn (64 m) and the Roll (60 m)
	w.Srv.Give("hale", func(cs *core.CharacterSave) {
		cs.Stats.Level = 12
		cs.Rekindle = &core.RekindleState{Gate: true, Eligible: true}
	})
	p := w.Login("ann", "hale")
	r.say("Hale, a level 12 Warrior credited with a Chief kill, stands in Hawthorn Square between the hearth and the Roll.")
	r.do(p, "/rekindle")
	r.screen(p, "the Rekindling preview")
	r.do(p, "/rekindle confirm warrior unbroken")
	r.screen(p, "after the confirm")
	p.Model(func(m *model.Model) { r.say("model: level %d, rekindle %+v", m.Self.Level, m.Self.Rekindle) })
	r.say("The Rekindling stands the character at the town's arrival point; it walks back to the hearth (one step north, one east).")
	p.Step("up")
	p.Step("right")
	r.do(p, "/embers")
	r.screen(p, "embers and boons")
	r.do(p, "/boon vigor")
	r.screen(p, "boon preview")
	r.do(p, "/boon confirm vigor")
	r.do(p, "/embers")
	r.screen(p, "embers after the boon")
	r.do(p, "/roll")
	r.screen(p, "the Roll")
	r.do(p, "/set public off")
	r.do(p, "/embers")
	r.screen(p, "embers with public off")
	r.do(p, "/roll")
	r.screen(p, "the Roll with public off")
	r.done()
}

// Hair after five minutes (the server's sequence floor): a character plays, logs
// out, and more than five minutes of game time later its hair is changed from the
// character list. The change must still be there when the character rejoins, for
// the list and for another player who looks at it.
func TestReleaseHairChangedAfterFiveMinutesShowsOnRejoin(t *testing.T) {
	r := newTranscript(t, "04-hair-after-five-minutes")
	w := scenario.New(t, testserver.Options{Zones: scenario.Town, Accounts: []testserver.Account{
		{Name: "ann", Home: scenario.Thornwick, Classed: map[string]string{"hale": "warrior"}, Names: map[string]string{"hale": "Hale"}},
		{Name: "bob", Home: scenario.Thornwick, Classed: map[string]string{"bram": "warrior"}, Names: map[string]string{"bram": "Bram"}},
	}})
	w.Place("ann", "hale", 60000, 45000)
	w.Place("bob", "bram", 61000, 45000)
	hale := w.Login("ann", "hale")
	bram := w.Login("bob", "bram")
	look := func(who string) string {
		var out string
		bram.Model(func(m *model.Model) { out = strings.Join(screen.LookLines(m, who, 90), " | ") })
		return out
	}
	r.say("Hale plays a little (a step sends commands), then logs out; the clock moves 6 minutes.")
	w.Step("play", func() {
		hale.Step("up")
		r.say("Bram looks at Hale: %s", look("hale"))
		hale.LogOut()
	})
	w.Step("six minutes", func() { w.Advance(6 * time.Minute) })

	r.say("Hale's account opens the character list.")
	list := w.Pick("ann")
	choose(t, list, "Hale")
	r.screen(list, "the list, before")
	r.press(list, "H (change hair), Right (style: short crop), Tab, Right, Right (colour: chestnut), Enter", "h", "right", "tab", "right", "right", "enter")
	s := list.WaitScreen(100, 32, "the change", func(s string) bool { return !strings.Contains(s, "Changing the hair") })
	r.screen(list, "the list, after")
	if !strings.Contains(s, "Hair changed") || !strings.Contains(s, "Looks: male, chestnut hair, short crop") {
		r.say("FAIL: the list does not show the change")
		t.Errorf("the list does not show the change:\n%s", s)
	}

	r.say("Hale rejoins.")
	list.Press("enter")
	list.Created()
	w.Advance(tick)
	r.say("Bram looks at Hale: %s", look("hale"))
	if l := look("hale"); !strings.Contains(l, "chestnut hair, short crop") {
		r.say("FAIL: Bram does not see the new hair")
		t.Errorf("Bram's look of Hale lacks the new hair: %q", l)
	}
	list.LogOut()
	again := w.Pick("ann")
	choose(t, again, "Hale")
	r.screen(again, "the list after rejoining and leaving again")
	if s := again.Screen(100, 32); !strings.Contains(s, "Looks: male, chestnut hair, short crop") {
		r.say("FAIL: the list lost the hair on rejoin")
		t.Errorf("the list lost the hair:\n%s", s)
	}
	r.done()
}

// Show headgear: /set headgear off sends the setting, the log and the sheet say
// so, and another player no longer sees the head item in the look; on brings it back.
func TestReleaseSetHeadgearOffAndOn(t *testing.T) {
	r := newTranscript(t, "05-set-headgear")
	w := scenario.New(t, testserver.Options{Zones: scenario.Town, Accounts: []testserver.Account{
		{Name: "ann", Home: scenario.Thornwick, Classed: map[string]string{"hale": "warrior"}, Names: map[string]string{"hale": "Hale"}},
		{Name: "bob", Home: scenario.Thornwick, Classed: map[string]string{"bram": "warrior"}, Names: map[string]string{"bram": "Bram"}},
	}})
	w.Place("ann", "hale", 60000, 45000)
	w.Place("bob", "bram", 61000, 45000)
	w.Srv.Give("hale", func(cs *core.CharacterSave) {
		cs.Equipped = make([]string, len(core.GearSlots))
		cs.Equipped[core.GearIndex(core.GearHead)] = "wool-hood"
	})
	hale := w.Login("ann", "hale")
	bram := w.Login("bob", "bram")
	look := func() string {
		var out string
		bram.Model(func(m *model.Model) { out = strings.Join(screen.LookLines(m, "hale", 90), " | ") })
		return strings.Join(strings.Fields(out), " ")
	}
	sheet := func(title string) {
		hale.Press("c", "tab", "tab") // the character screen, to its Stats tab
		r.screen(hale, title)
		hale.Press("esc")
	}
	r.say("Hale wears a wool hood. Bram looks at Hale: %s", look())
	if !strings.Contains(look(), "hood") {
		r.say("FAIL: the hood is not in the look to begin with")
		t.Errorf("Bram's look of Hale has no hood: %q", look())
	}
	sheet("Hale's sheet, headgear shown")
	r.do(hale, "/set headgear off")
	w.Advance(tick)
	r.say("Bram looks at Hale: %s", look())
	if strings.Contains(look(), "hood") {
		r.say("FAIL: the hood is still seen")
		t.Errorf("Bram still sees the hood: %q", look())
	}
	sheet("Hale's sheet, headgear hidden")
	hale.Model(func(m *model.Model) {
		if !m.Self.HideHeadgear {
			r.say("FAIL: the model does not hold the setting")
			t.Error("HideHeadgear is false after /set headgear off")
		}
	})
	r.do(hale, "/set headgear on")
	w.Advance(tick)
	r.say("Bram looks at Hale: %s", look())
	if !strings.Contains(look(), "hood") {
		r.say("FAIL: the hood does not come back")
		t.Errorf("the hood did not come back: %q", look())
	}
	r.done()
}
