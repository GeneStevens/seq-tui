package app

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/GeneStevens/seq/agentkit"
	pb "github.com/GeneStevens/seq/protocol/seqv1"

	"github.com/GeneStevens/seq-tui/client"
	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
)

// createKey handles a key on the character creation screen. The name takes
// letters; Tab or Down moves on to the body line, when the server lists more
// than one body (D202), then to the hair style and colour lines, when it lists
// hair (SW-056), and then to the class list (the server's menu), where Up and
// Down or the number choose; Enter makes the character from any of them.
func (a *App) createKey(k string, m *model.Model) Action {
	c := a.create
	if c.Busy {
		if k == "ctrl+c" {
			return Action{Kind: Quit}
		}
		return Action{}
	}
	c.Err = ""
	bodies := m.Bodies()
	if len(bodies) < 2 {
		bodies = nil
	}
	styles, colours := m.HairStyles(), m.HairColours()
	fields := createFields(bodies != nil, len(styles) > 0, len(colours) > 0)
	at := c.Field()
	switch k {
	case "ctrl+c":
		return Action{Kind: Quit}
	case "ctrl+l":
		return Action{Kind: OpenSessions}
	case "enter":
		if n := len([]rune(c.Name)); n < 3 {
			c.Err = "a name is 3 to 16 letters"
			return Action{}
		}
		if bodies != nil && c.Body == pb.BodyType_BODY_TYPE_UNSPECIFIED {
			c.Err = "choose a body: Female or Male"
			return Action{}
		}
		menu := m.Classes()
		if c.Class >= len(menu) {
			c.Err = "the server has sent no class menu to choose from"
			return Action{}
		}
		act := Action{Kind: CreateCharacter, ID: menu[c.Class].GetId(), Note: c.Name}
		if bodies != nil {
			act.Body = agentkit.BodyWord(c.Body)
		}
		// A server that lists no hair is sent none, and a choice the server's
		// list does not hold (it changed) is the default.
		act.HairStyle, act.HairColour = listed1(styles, c.Style), listed1(colours, c.Colour)
		return act
	case "tab":
		c.SetField(fields, at, 1)
		return Action{}
	case "esc":
		if at == screen.FieldName && c.Name == "" && a.back != nil {
			a.picker, a.back, a.create = a.back, nil, nil // back to the characters
			return Action{}
		}
		c.SetField(fields, screen.FieldName, 0)
		return Action{}
	}
	switch at {
	case screen.FieldBody:
		switch k {
		case "up":
			c.SetField(fields, at, -1)
		case "down":
			c.SetField(fields, at, 1)
		case "right", "left":
			c.Body = nextBody(bodies, c.Body, k == "right")
		case "f", "F":
			c.Body = chooseBody(bodies, pb.BodyType_BODY_TYPE_FEMALE, c.Body)
		case "m", "M":
			c.Body = chooseBody(bodies, pb.BodyType_BODY_TYPE_MALE, c.Body)
		}
		return Action{}
	case screen.FieldStyle, screen.FieldColour:
		if n := classNumber(k, len(m.Classes())); n >= 0 {
			// A class number chosen from here goes to the class list and chooses
			// it, as it did before there was hair: Tab, 3, Enter.
			c.Class = n
			c.SetField(fields, screen.FieldClass, 0)
			return Action{}
		}
		switch k {
		case "up":
			c.SetField(fields, at, -1)
		case "down":
			c.SetField(fields, at, 1)
		case "right", "left":
			if at == screen.FieldStyle {
				c.Style = screen.NextHair(styles, c.Style, k == "right")
			} else {
				c.Colour = screen.NextHair(colours, c.Colour, k == "right")
			}
		}
		return Action{}
	case screen.FieldName:
		switch {
		case k == "down":
			c.SetField(fields, at, 1)
		case k == "backspace":
			if r := []rune(c.Name); len(r) > 0 {
				c.Name = string(r[:len(r)-1])
			}
		case len(k) == 1 && (k[0] >= 'a' && k[0] <= 'z' || k[0] >= 'A' && k[0] <= 'Z'):
			if len(c.Name) < screen.MaxName {
				c.Name += k
			}
		}
		return Action{}
	}
	switch {
	case k == "up":
		if c.Class == 0 {
			c.SetField(fields, at, -1)
		} else {
			c.Class--
		}
	case k == "down":
		c.Class = min(c.Class+1, max(len(m.Classes())-1, 0))
	case classNumber(k, len(m.Classes())) >= 0:
		c.Class = classNumber(k, len(m.Classes()))
	}
	return Action{}
}

// classNumber is the class a number key chooses among n (1 to 9), as its
// place in the menu, or -1 when the key is no number of one.
func classNumber(k string, n int) int {
	if len(k) == 1 && k[0] >= '1' && k[0] <= byte('0'+min(n, 9)) {
		return int(k[0] - '1')
	}
	return -1
}

// createFields are the lines the server's choices make: always the name and the
// class, the body when it lists two, the hair style and colour when it lists
// any of each.
func createFields(body, style, colour bool) []int {
	f := []int{screen.FieldName}
	for _, on := range []struct {
		f  int
		is bool
	}{{screen.FieldBody, body}, {screen.FieldStyle, style}, {screen.FieldColour, colour}} {
		if on.is {
			f = append(f, on.f)
		}
	}
	return append(f, screen.FieldClass)
}

// listed1 is id when the server's list holds it, else "", the default.
func listed1(list []string, id string) string {
	for _, l := range list {
		if l == id {
			return id
		}
	}
	return ""
}

// nextBody is the body after (or before) the chosen one among the listed; with
// none chosen, Right takes the first and Left the last.
func nextBody(bodies []pb.BodyType, cur pb.BodyType, forward bool) pb.BodyType {
	at := -1
	for i, b := range bodies {
		if b == cur {
			at = i
		}
	}
	switch {
	case at < 0 && forward:
		return bodies[0]
	case at < 0:
		return bodies[len(bodies)-1]
	case forward:
		return bodies[(at+1)%len(bodies)]
	}
	return bodies[(at+len(bodies)-1)%len(bodies)]
}

// chooseBody is want when the server lists it, else what was chosen.
func chooseBody(bodies []pb.BodyType, want, cur pb.BodyType) pb.BodyType {
	for _, b := range bodies {
		if b == want {
			return want
		}
	}
	return cur
}

// createCmd makes the character on the server, then chooses it: the first
// snapshot is in the model when it returns. When the character is made and the
// choosing fails, the answer carries its id, so the picker offers it and
// nothing makes it a second time.
func (a *App) createCmd(name, class, body, hairStyle, hairColour string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*commandTimeout)
		defer cancel()
		id, err := a.sess.CreateCharacterLook(ctx, name, class, body, hairStyle, hairColour)
		if err != nil {
			return created{err: err}
		}
		if err = selectInLine(a.sess, id); err != nil {
			return created{err: err, id: id}
		}
		return created{}
	}
}

// createError is why a character was not made, in words.
func createError(err error) string {
	var r client.Refused
	if errors.As(err, &r) {
		return model.Words(r.Reason)
	}
	return err.Error()
}

// slotKey handles a key on the slot screen: it chooses a slot, then an ability
// for it, and sends set_slot. The server refuses it in combat.
func (a *App) slotKey(k string, m *model.Model) Action {
	s := a.slots
	n := len(m.Self.Abilities)
	if s.Pick {
		switch k {
		case "up", "w", "k":
			s.Cur = max(s.Cur-1, 0)
		case "down", "s", "j":
			s.Cur = min(s.Cur+1, max(n-1, 0))
		case "esc", "left":
			s.Pick = false
		case "enter", "space", " ":
			s.Pick = false
			if s.Cur < n {
				return Action{Kind: SetSlot, Slot: s.Slot + 1, ID: m.Self.Abilities[s.Cur].GetId()}
			}
		case "ctrl+c":
			return Action{Kind: Quit}
		}
		return Action{}
	}
	switch k {
	case "up", "w", "k":
		s.Slot = max(s.Slot-1, 0)
	case "down", "s", "j":
		s.Slot = min(s.Slot+1, model.Slots-1)
	case "esc", "b", "q":
		a.slots = nil
	case "enter", "space", " ", "right":
		if n == 0 {
			return Action{Note: "you know no abilities yet"}
		}
		s.Pick, s.Cur = true, 0
		for i, ab := range m.Self.Abilities {
			if ab.GetId() == m.Self.Slots[s.Slot].Ability {
				s.Cur = i
			}
		}
	case "backspace", "delete", "x":
		return Action{Kind: SetSlot, Slot: s.Slot + 1}
	case "ctrl+c":
		return Action{Kind: Quit}
	default:
		if i := slotKey(k); i > 0 {
			s.Slot = i - 1
		}
	}
	return Action{}
}
