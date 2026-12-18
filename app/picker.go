package app

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	pb "github.com/GeneStevens/seq/protocol/seqv1"

	"github.com/GeneStevens/seq/agentkit"

	"github.com/GeneStevens/seq-tui/client"
	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
)

// picked answers a character chosen on the picker: err is nil when it is
// playing.
type picked struct {
	id  string
	err error
}

// className is a class id as a name for the table: the server lists the id
// ("warrior"), and the class definitions come only with a snapshot.
func className(id string) string {
	if id == "" {
		return ""
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

// pickerRows is the server's list of characters as the picker's rows.
func pickerRows(chars []*pb.CharacterEntry) []screen.PickerRow {
	var rows []screen.PickerRow
	for _, c := range chars {
		row := screen.PickerRow{ID: c.GetCharacter(), Name: c.GetName(), Class: className(c.GetClass()), Level: int64(c.GetLevel()), Zone: c.GetZone(), Online: c.GetOnline(), Body: agentkit.BodyWord(c.GetBodyType()), CanChange: c.GetBodyChangeAvailable(), HairStyle: c.GetHairStyle(), HairColour: c.GetHairColour()}
		if ms := c.GetLastPlayedMs(); ms > 0 {
			row.Played = time.UnixMilli(ms)
		}
		rows = append(rows, row)
	}
	return rows
}

// NewPicker returns the program's model for a session that is connected and has
// not chosen a character, with the account's characters as the server listed
// them (newest played first): it opens on the picker with the newest played
// chosen. An empty list has nothing to pick; use NewCreator.
func NewPicker(sess *client.Session, chars []*pb.CharacterEntry) *App {
	a := New(sess)
	p := &screen.Picker{Rows: pickerRows(chars)}
	// The server sorts them, but the choice does not depend on it.
	for i, r := range p.Rows {
		if r.Played.After(p.Rows[p.Sel].Played) {
			p.Sel = i
		}
	}
	a.picker = p
	return a
}

// NewInLine returns the program's model for a session whose select of the
// character id the server holds in the login queue (D256): the in-line view
// over the picker, busy with that character, waiting on until it enters. A
// refusal then leaves the picker open on the account's characters.
func NewInLine(sess *client.Session, chars []*pb.CharacterEntry, id string) *App {
	a := NewPicker(sess, chars)
	p := a.picker
	if i := slices.IndexFunc(p.Rows, func(r screen.PickerRow) bool { return r.ID == id }); i >= 0 {
		p.Sel = i
	} else {
		p.Rows = append(p.Rows, screen.PickerRow{ID: id, Name: id})
		p.Sel = len(p.Rows) - 1
	}
	p.Busy = true
	a.inflight++
	a.inLine = id
	return a
}

// pickerKey handles a key on the picker.
func (a *App) pickerKey(k string, m *model.Model) Action {
	p := a.picker
	if k == "ctrl+c" {
		return Action{Kind: Quit}
	}
	if p.Busy {
		return Action{}
	}
	p.Err, p.Note = "", ""
	if p.Hair != nil {
		return a.hairKey(k)
	}
	if p.Confirm { // "Change body?": Enter says yes, anything else no
		p.Confirm = false
		if c := p.Chosen(); c != nil && (k == "enter" || k == "y") {
			return Action{Kind: ChangeBody, ID: c.ID, Body: otherBody(c.Body)}
		}
		return Action{}
	}
	switch k {
	case "h":
		a.openHair(m)
	case "b":
		if c := p.Chosen(); c != nil && c.CanChange && otherBody(c.Body) != "" {
			p.Confirm = true
		}
	case "ctrl+l":
		return Action{Kind: OpenSessions}
	case "up", "w", "k":
		p.Move(-1)
	case "down", "s", "j":
		p.Move(1)
	case "n":
		p.Sel = len(p.Rows)
		return a.pickerEnter()
	case "enter", "space", " ":
		return a.pickerEnter()
	default:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
			if i := int(k[0] - '1'); i < len(p.Rows) {
				p.Sel = i
			}
		}
	}
	return Action{}
}

// openHair opens the change of the chosen character's hair, when the server
// lists any and the character is not in play (the server refuses it in play;
// the key says so in plain words, without asking).
func (a *App) openHair(m *model.Model) {
	p := a.picker
	c := p.Chosen()
	styles, colours := m.HairStyles(), m.HairColours()
	switch {
	case c == nil || !screen.HairLooks(styles, colours):
	case c.Online:
		p.Err = "That character is in play, so its hair cannot be changed now. Change it when it is not."
	default:
		p.Hair = &screen.HairEdit{ID: c.ID, Name: c.Name, Style: listed1(styles, c.HairStyle), Colour: listed1(colours, c.HairColour),
			Colours: len(styles) == 0, StyleIDs: styles, ColourIDs: colours}
	}
}

// hairKey handles a key while the hair is being changed: Left and Right choose,
// Up, Down and Tab change the line, Enter sends the change, Esc leaves.
func (a *App) hairKey(k string) Action {
	h := a.picker.Hair
	both := len(h.StyleIDs) > 0 && len(h.ColourIDs) > 0
	switch k {
	case "esc", "q":
		a.picker.Hair = nil
	case "up", "down", "tab":
		if both {
			h.Colours = !h.Colours
		}
	case "left", "right":
		forward := k == "right"
		if h.Colours {
			h.Colour = screen.NextHair(h.ColourIDs, h.Colour, forward)
		} else {
			h.Style = screen.NextHair(h.StyleIDs, h.Style, forward)
		}
	case "enter":
		return Action{Kind: ChangeHair, ID: h.ID, HairStyle: h.Style, HairColour: h.Colour}
	}
	return Action{}
}

// changeHairCmd sends the owner's change of a character's hair.
func (a *App) changeHairCmd(id, style, colour string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		return hairChanged{a.sess.ChangeHair(ctx, id, style, colour)}
	}
}

// hairRefusals say a refused change of hair in plain words, by the server's
// reason.
var hairRefusals = map[string]string{
	"not_permitted":  "Only the character's owner can change its hair.",
	"unknown_style":  "The server does not offer that hair style.",
	"unknown_colour": "The server does not offer that hair colour.",
	"in_play":        "That character is in play, so its hair cannot be changed now. Change it when it is not.",
	"try_again":      "The character was being saved at that moment. Try again.",
}

// hairRefusalWords is why a change of hair was refused: the words for the
// server's reason (the error reads "hair change refused: in_play: ..."), else
// the error as it came.
func hairRefusalWords(err error) string {
	text := strings.TrimPrefix(err.Error(), "hair change refused: ")
	reason, _, _ := strings.Cut(text, ":")
	if w, ok := hairRefusals[reason]; ok {
		return w
	}
	return text
}

// hairChangedMsg takes the answer to the change: the list is asked for again
// either way, so the picker shows the hair the server has now; a refusal says
// why, plainly.
func (a *App) hairChangedMsg(msg hairChanged) tea.Cmd {
	a.inflight--
	p := a.picker
	if p == nil {
		return nil
	}
	p.Busy, p.ChangingHair, p.Err, p.Note = false, false, "", ""
	if msg.err != nil {
		p.Err = hairRefusalWords(msg.err)
	} else {
		p.Note = "Hair changed. It shows the next time the character plays."
	}
	a.refreshing = false
	return a.refreshPicker()
}

// otherBody is the body a change from this one goes to: "" when this one is
// none (an older server).
func otherBody(w string) string { return screen.OtherBody(w) }

// changeBodyCmd sends the owner's change of a character's body.
func (a *App) changeBodyCmd(id, body string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		return bodyChanged{a.sess.ChangeBody(ctx, id, body)}
	}
}

// bodyChangedMsg takes the answer to the change: the list is asked for again
// either way, so the picker shows the body the server has now; a refusal says
// why, plainly.
func (a *App) bodyChangedMsg(msg bodyChanged) tea.Cmd {
	a.inflight--
	p := a.picker
	if p == nil {
		return nil
	}
	p.Busy, p.Changing = false, false
	if msg.err != nil {
		p.Err = strings.TrimPrefix(msg.err.Error(), "body change refused: ")
	} else {
		p.Note = "Body changed. That was the one free change."
	}
	a.refreshing = false
	return a.refreshPicker()
}

// madeNotChosen is a creation that made the character and failed to choose it:
// the picker is open on the characters, refreshed, with the new one chosen, to
// play; the character is never made again.
func (a *App) madeNotChosen(msg created) tea.Cmd {
	p := a.back
	if p == nil {
		p = &screen.Picker{}
	}
	a.leaveQueue()
	p.Busy, p.Err = false, "The character was made, but playing it failed: "+createError(msg.err)+". Press Enter to play it."
	a.picker, a.back, a.create = p, nil, nil
	a.want = msg.id
	a.refreshing = false
	return a.refreshPicker()
}

func (a *App) pickerEnter() Action {
	p := a.picker
	if c := p.Chosen(); c != nil {
		return Action{Kind: PickCharacter, ID: c.ID}
	}
	a.back, a.picker = p, nil
	a.create = &screen.Create{}
	return Action{}
}

// pickCmd chooses the character on the server: the first snapshot is in the
// model when it returns.
func (a *App) pickCmd(id string) tea.Cmd {
	return func() tea.Msg { return picked{id, selectInLine(a.sess, id)} }
}

// selectInLine chooses the character, waiting on in the login queue (D256) for
// as long as the server holds the select in line: each try waits its own while,
// and a try that ends in line (a *agentkit.QueuedError) waits on in the same
// place, as the toolkit keeps it. The in-line view meanwhile shows the server's
// words from the model. It returns when the snapshot has come, the select is
// refused, or the connection ends: quitting closes it, which gives the place up.
func selectInLine(s *client.Session, id string) error {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*commandTimeout)
		err := s.Select(ctx, id)
		cancel()
		var q *agentkit.QueuedError
		if !errors.As(err, &q) {
			return err
		}
	}
}

// leaveQueue forgets the place in line once a select has ended without
// entering, so the in-line view gives way to the screen behind it.
func (a *App) leaveQueue() {
	if a.sess != nil {
		a.sess.View(func(m *model.Model) { m.LeaveQueue() })
	}
}

// refusalMessage finds the reason in a refusal's text (select refused:
// code:ERROR_CODE_SELECT_REFUSED message:"not_permitted").
var refusalMessage = regexp.MustCompile(`message:"([^"]*)"`)

// pickedMsg takes the answer to a pick: the picker closes on success; on a
// refusal it says why. A character that is online on another connection is
// refused by the server (character_in_use) and stays on the list.
func (a *App) pickedMsg(msg picked) tea.Cmd {
	a.inflight--
	p := a.picker
	if msg.err == nil {
		a.picker = nil
		a.view.Notice, a.view.NoticeBad = "", false
		return nil
	}
	if p == nil {
		return nil
	}
	p.Busy = false
	a.leaveQueue() // out of the line: the picker is back
	text := msg.err.Error()
	if m := refusalMessage.FindStringSubmatch(text); m != nil {
		text = model.Words(m[1])
	}
	p.Err = text
	if msg.err != nil && strings.Contains(msg.err.Error(), "character_in_use") {
		return a.refreshPicker() // the list is stale: the character is in play somewhere
	}
	return nil
}

// pickerRefreshEvery is how often an open picker asks the server for the
// characters again, so that a character another connection has left stops
// showing "online (in use)". One small request per interval, and none once a
// character is chosen.
const pickerRefreshEvery = 5 * time.Second

// listed answers a refresh of the picker's list; err is not nil when the server
// could not say (the rows stay as they were).
type listed struct {
	chars []*pb.CharacterEntry
	err   error
}

// pickerTick is called on each redraw: it asks for a fresh list when the picker
// is open and idle and the interval has passed.
func (a *App) pickerTick() tea.Cmd {
	p := a.picker
	if p == nil || p.Busy || a.refreshing {
		return nil
	}
	if a.now().Sub(a.refreshed) < pickerRefreshEvery {
		return nil
	}
	return a.refreshPicker()
}

// refreshPicker asks the server for the account's characters.
func (a *App) refreshPicker() tea.Cmd {
	if a.refreshing {
		return nil
	}
	a.refreshing, a.refreshed = true, a.now()
	a.inflight++
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		chars, err := a.sess.ListCharacters(ctx)
		return listed{chars, err}
	}
}

// listedMsg takes a fresh list into the open picker, keeping the chosen
// character chosen. A failed or empty answer changes nothing.
func (a *App) listedMsg(msg listed) {
	a.inflight--
	a.refreshing = false
	p := a.picker
	if p == nil || msg.err != nil || len(msg.chars) == 0 {
		return
	}
	var chosen string
	if c := p.Chosen(); c != nil {
		chosen = c.ID
	}
	create := p.Create()
	if a.want != "" { // a character just made: chosen, to play
		chosen, create, a.want = a.want, false, ""
	}
	p.Rows = pickerRows(msg.chars)
	if create {
		p.Sel = len(p.Rows)
		return
	}
	p.Sel = 0
	for i, r := range p.Rows {
		if r.ID == chosen {
			p.Sel = i
		}
	}
}
