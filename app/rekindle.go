package app

import (
	"context"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
)

// The Rekindling (D234) at the binder, in two steps: /rekindle asks what a
// Rekindling would do and shows the server's preview, /rekindle confirm CLASS makes
// it with the preview's token. Nothing is sent by doing nothing: the preview
// lapses by itself. Every rule, refusal and line is the server's.

// rekindleUsage is the line for a command the client cannot read.
const rekindleUsage = "usage: /rekindle (see what a Rekindling would do), then /rekindle confirm CLASS"

// rekindleNPC is the NPC a Rekindling step is asked of: the one the preview came
// from, else the binder nearest the character, else the nearest NPC (the server
// says "can't Rekindle you" in its own words when it is the wrong one).
func rekindleNPC(m *model.Model, confirming bool) string {
	if o := m.Offer; confirming && o != nil && o.NPC != "" {
		return o.NPC
	}
	best := m.NearestBinder()
	if best == nil {
		best = m.NearestNPC()
	}
	return best.GetId()
}

// rekindleCommand runs /rekindle: arg is what follows it.
func (a *App) rekindleCommand(ctx context.Context, arg string) resultMsg {
	word, class := firstWord(arg)
	confirm := strings.EqualFold(word, "confirm")
	if arg != "" && !confirm {
		return resultMsg{note: rekindleUsage, bad: true}
	}
	if confirm && class == "" {
		return resultMsg{note: "rekindle confirm: name the class, one of the preview's: " + rekindleUsage, bad: true}
	}
	var npc, token string
	a.sess.View(func(m *model.Model) {
		npc, token = rekindleNPC(m, confirm), m.Offer.Token()
		if confirm {
			class = m.ClassID(m.Offer, class)
			m.ForgetRekindleLine()
		}
	})
	if npc == "" {
		return resultMsg{note: "nobody here to Rekindle you: go to the binder", bad: true}
	}
	var id string
	var err error
	if confirm {
		id, err = a.sess.RekindleConfirm(ctx, npc, class, token)
	} else {
		id, err = a.sess.RekindlePreview(ctx, npc)
	}
	if err != nil {
		return resultMsg{note: "rekindle not sent: " + err.Error(), bad: true}
	}
	st, err := a.sess.Result(ctx, id)
	switch {
	case err != nil:
		return resultMsg{note: "rekindle: " + err.Error(), bad: true}
	case st.State == model.IntentDenied:
		// The server's words for the refusal: not eligible, out of range, in combat,
		// a lapsed or unknown token. A refused confirm leaves the screen as it was.
		return resultMsg{note: deniedWords(st), bad: true}
	case confirm:
		return resultMsg{note: a.rekindleDone(class), after: func(a *App) { a.rekindle = nil }}
	}
	return resultMsg{after: func(a *App) { a.rekindle = &screen.Rekindle{NPC: npc} }}
}

// rekindleDone is the status line of a made Rekindling: the server's own line when
// its event has come, else a plain word.
func (a *App) rekindleDone(class string) string {
	var line string
	a.sess.View(func(m *model.Model) { line = m.RekindleConfirmed() })
	return firstNonEmpty(line, "you Rekindle as "+class)
}

// rekindleKey handles a key on the Rekindling screen: Esc leaves it (and sends
// nothing, so the offer lapses), "/" opens the command line to confirm.
func (a *App) rekindleKey(k string) Action {
	switch k {
	case "ctrl+c":
		return Action{Kind: Quit}
	case "esc", "q":
		a.rekindle = nil
	case "/":
		return Action{Kind: OpenLine}
	}
	return Action{}
}
