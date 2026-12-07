package app

import (
	"errors"
	"testing"

	pb "github.com/GeneStevens/seq/protocol/seqv1"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
)

func hairModel(styles, colours []string, b ...pb.BodyType) *model.Model {
	m := model.New()
	m.Welcome = &pb.Welcome{Bodies: b, HairStyles: styles, HairColours: colours, Classes: []*pb.ClassInfo{{Id: "warrior", Name: "Warrior"}}}
	return m
}

// Creation walks name, body, hair style, hair colour, class, and sends the
// choices the player made; a server that lists no hair is sent none.
func TestCreateKeyHair(t *testing.T) {
	m := hairModel([]string{"m1", "f6"}, []string{"black", "auburn"}, pb.BodyType_BODY_TYPE_MALE, pb.BodyType_BODY_TYPE_FEMALE)
	a := &App{create: &screen.Create{Name: "Aria"}}
	a.createKey("tab", m) // body
	a.createKey("f", m)
	a.createKey("tab", m) // style
	if !a.create.Styles {
		t.Fatalf("tab did not reach the style line: %+v", a.create)
	}
	a.createKey("left", m) // the default is first: left wraps to the last style
	if a.create.Style != "f6" {
		t.Errorf("left chose %q, want f6", a.create.Style)
	}
	a.createKey("down", m) // colour
	a.createKey("right", m)
	a.createKey("right", m)
	if !a.create.Colours || a.create.Colour != "auburn" {
		t.Errorf("colour line: on %v, chose %q", a.create.Colours, a.create.Colour)
	}
	a.createKey("down", m) // class
	if !a.create.Classes {
		t.Fatalf("down did not reach the classes: %+v", a.create)
	}
	act := a.createKey("enter", m)
	if act.Kind != CreateCharacter || act.Body != "female" || act.HairStyle != "f6" || act.HairColour != "auburn" {
		t.Errorf("action %+v", act)
	}
	a.createKey("up", m)
	if !a.create.Colours {
		t.Errorf("up from the first class did not return to the colour line")
	}
}

// With the defaults left alone the character is made with no hair choice, and a
// server that lists no hair gets none, so an older server is as it was.
func TestCreateKeyHairDefaultAndOlderServer(t *testing.T) {
	m := hairModel([]string{"m1"}, []string{"black"})
	a := &App{create: &screen.Create{Name: "Aria"}}
	if act := a.createKey("enter", m); act.Kind != CreateCharacter || act.HairStyle != "" || act.HairColour != "" {
		t.Errorf("defaults: %+v", act)
	}
	old := hairModel(nil, nil)
	b := &App{create: &screen.Create{Name: "Aria", Style: "m1", Colour: "black"}}
	b.createKey("down", old)
	if !b.create.Classes {
		t.Errorf("an older server: down did not go to the classes")
	}
	if act := b.createKey("enter", old); act.HairStyle != "" || act.HairColour != "" {
		t.Errorf("an older server was sent hair: %+v", act)
	}
	one := hairModel([]string{"m1"}, nil) // styles only: no colour line
	c := &App{create: &screen.Create{Name: "Aria"}}
	c.createKey("tab", one)
	c.createKey("tab", one)
	if !c.create.Classes {
		t.Errorf("styles only: the second tab is not on the classes: %+v", c.create)
	}
}

func hairRows() []*pb.CharacterEntry {
	return []*pb.CharacterEntry{
		{Character: "c1", Name: "Aria", BodyType: pb.BodyType_BODY_TYPE_FEMALE, HairStyle: "f3", HairColour: "dark_brown"},
		{Character: "c2", Name: "Brin", BodyType: pb.BodyType_BODY_TYPE_MALE, Online: true},
	}
}

// H on the picker opens the change at the character's hair, Left and Right
// choose, Enter sends it, Esc leaves; a character in play is refused in words.
func TestPickerChangeHair(t *testing.T) {
	m := hairModel([]string{"f3", "f6"}, []string{"dark_brown", "blond"})
	a := NewPicker(nil, hairRows())
	a.picker.Sel = 1
	if a.pickerKey("h", m); a.picker.Hair != nil || a.picker.Err == "" {
		t.Errorf("a character in play: hair %v, err %q", a.picker.Hair, a.picker.Err)
	}
	a.picker.Sel = 0
	if a.pickerKey("h", model.New()); a.picker.Hair != nil {
		t.Fatal("H opened the change on a server that lists no hair")
	}
	a.pickerKey("h", m)
	h := a.picker.Hair
	if h == nil || h.Style != "f3" || h.Colour != "dark_brown" || h.Colours {
		t.Fatalf("editor %+v", h)
	}
	a.pickerKey("right", m)
	a.pickerKey("tab", m)
	a.pickerKey("right", m)
	if act := a.pickerKey("esc", m); act.Kind != None || a.picker.Hair != nil {
		t.Fatalf("esc: %+v, hair %v", act, a.picker.Hair)
	}
	a.pickerKey("h", m)
	a.pickerKey("right", m) // f6
	a.pickerKey("down", m)
	a.pickerKey("left", m) // the default is before dark brown
	act := a.pickerKey("enter", m)
	if act.Kind != ChangeHair || act.ID != "c1" || act.HairStyle != "f6" || act.HairColour != "" {
		t.Errorf("enter: %+v", act)
	}
}

// A refusal is said plainly, and an answer asks for the list again.
func TestPickerHairRefusalsInWords(t *testing.T) {
	a := NewPicker(nil, hairRows())
	for reason, want := range hairRefusals {
		a.inflight, a.picker.Busy, a.picker.ChangingHair = 1, true, true
		a.hairChangedMsg(hairChanged{errors.New("hair change refused: " + reason + ": the server's own sentence")})
		if a.picker.Busy || a.picker.Err != want {
			t.Errorf("%s: busy %v, err %q, want %q", reason, a.picker.Busy, a.picker.Err, want)
		}
	}
	a.inflight = 1
	a.hairChangedMsg(hairChanged{})
	if a.picker.Err != "" || a.picker.Note == "" {
		t.Errorf("good answer: err %q, note %q", a.picker.Err, a.picker.Note)
	}
	if got := hairRefusalWords(errors.New("connection lost")); got != "connection lost" {
		t.Errorf("unknown error: %q", got)
	}
	a.listedMsg(listed{chars: hairRows()})
	if r := a.picker.Rows[0]; r.HairStyle != "f3" || r.HairColour != "dark_brown" {
		t.Errorf("row %+v", r)
	}
}
