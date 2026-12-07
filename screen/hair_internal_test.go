package screen

import (
	"strings"
	"testing"
	"time"

	pb "github.com/GeneStevens/seq/protocol/seqv1"

	"github.com/GeneStevens/seq-tui/model"
)

func hairModel(styles, colours []string) *model.Model {
	m := model.New()
	m.Welcome = &pb.Welcome{HairStyles: styles, HairColours: colours, Classes: []*pb.ClassInfo{{Id: "warrior", Name: "Warrior"}}}
	return m
}

func TestHairWords(t *testing.T) {
	for _, c := range []struct{ style, colour, want string }{
		{"", "", ""},
		{"f6", "", "twin braids hair"},
		{"", "dark_brown", "dark brown hair"},
		{"f3", "auburn", "auburn hair, braided crown"},
		{"m6", "grey", "grey hair, shaved sides, topknot"},
		{"z9", "white", "white hair, z9"},
	} {
		if got := HairWords(c.style, c.colour); got != c.want {
			t.Errorf("HairWords(%q, %q) = %q, want %q", c.style, c.colour, got, c.want)
		}
	}
}

func TestNextHairWrapsThroughTheDefault(t *testing.T) {
	ids := []string{"m1", "m2"}
	for _, c := range []struct {
		cur     string
		forward bool
		want    string
	}{{"", true, "m1"}, {"m2", true, ""}, {"", false, "m2"}, {"m1", false, ""}, {"gone", true, "m1"}} {
		if got := NextHair(ids, c.cur, c.forward); got != c.want {
			t.Errorf("NextHair(%q, %v) = %q, want %q", c.cur, c.forward, got, c.want)
		}
	}
}

// The creation screen shows the hair lines only for what the server lists, the
// choice by name.
func TestCreateLinesHair(t *testing.T) {
	text := func(m *model.Model, c *Create) string { return strings.Join(createLines(m, c, 80, 24, Plain()), "\n") }
	s := text(hairModel([]string{"m1", "f6"}, []string{"black"}), &Create{Style: "f6", Colour: "black"})
	for _, want := range []string{"Style < Twin braids >", "Colour < Black >", "its hair"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q:\n%s", want, s)
		}
	}
	if s := text(hairModel(nil, nil), &Create{}); strings.Contains(s, "Style") || strings.Contains(s, "Colour") || strings.Contains(s, "hair") {
		t.Errorf("a server with no hair shows hair:\n%s", s)
	}
	if s := text(hairModel([]string{"m1"}, nil), &Create{}); !strings.Contains(s, "Style < Default >") || strings.Contains(s, "Colour") {
		t.Errorf("styles only:\n%s", s)
	}
}

// The picker names the chosen character's hair, offers H for one not in play,
// and shows the editor.
func TestPickerLinesHair(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	m := hairModel([]string{"f3"}, []string{"auburn"})
	p := &Picker{Rows: []PickerRow{{ID: "a", Name: "Aria", Class: "Ranger", Body: "female", HairStyle: "f3", HairColour: "auburn"}, {ID: "b", Name: "Brin", Body: "male", Online: true}}}
	text := func(m *model.Model, p *Picker) string {
		return strings.Join(pickerLines(m, p, now, 90, 24, Plain()), "\n")
	}
	s := text(m, p)
	if !strings.Contains(s, "Looks: female, auburn hair, braided crown") || !strings.Contains(s, "Change hair") {
		t.Errorf("chosen character:\n%s", s)
	}
	p.Sel = 1
	if s := text(m, p); !strings.Contains(s, "Looks: male, the default hair") || strings.Contains(s, "Change hair") {
		t.Errorf("a character in play:\n%s", s)
	}
	p.Sel = 0
	p.Hair = &HairEdit{ID: "a", Name: "Aria", Style: "f3", Colour: "auburn", StyleIDs: []string{"f3"}, ColourIDs: []string{"auburn"}}
	if s := text(m, p); !strings.Contains(s, "Style  < Braided crown >") || !strings.Contains(s, "Colour < Auburn >") || !strings.Contains(s, "Enter saves") {
		t.Errorf("editor:\n%s", s)
	}
	if s := text(model.New(), &Picker{Rows: []PickerRow{{ID: "a", Name: "Aria", Body: "female"}}}); strings.Contains(s, "hair") {
		t.Errorf("an older server and no hair shows hair:\n%s", s)
	}
}

// The look card names a chosen hair in words, after the body; none chosen, it
// says what the server's words say.
func TestWearsLineNamesHair(t *testing.T) {
	e := &pb.EntityState{BodyType: pb.BodyType_BODY_TYPE_FEMALE, HairStyle: "f3", HairColour: "auburn"}
	if got := WearsLine(e); !strings.HasPrefix(got, "Wears: female, auburn hair, braided crown") {
		t.Errorf("look: %q", got)
	}
	e = &pb.EntityState{BodyType: pb.BodyType_BODY_TYPE_MALE}
	if got := WearsLine(e); strings.Contains(got, "hair") {
		t.Errorf("no hair chosen: %q", got)
	}
}
