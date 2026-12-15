package app

import (
	"context"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
)

// The Rekindling's rewards (D235; SEQ-418 to SEQ-420), typed at the line: /embers,
// /boon, /echo, /roll and /set public. Each two-step one asks the server what a
// step would do and shows its preview, then sends the confirm with the preview's
// token. Every rule, number, refusal and line is the server's.

const (
	boonUsage = "usage: /boon (your embers and boons), /boon ID (what an ember would buy), then /boon confirm ID (spends it, for good)"
	echoUsage = "usage: /echo (your Echo, or the ones you may choose), /echo CLASS:ABILITY (see one), then /echo confirm CLASS:ABILITY"
	rollUsage = "usage: /roll [all|season|recent|vows] at the Roll of the Hearth's board"
	setUsage  = "usage: /set public on|off (off keeps you off the Roll of the Hearth and out of its news), /set headgear on|off (off hides your headgear from everyone's sight of you; it still counts)"
)

// openPage opens a page of the Rekindling screen once the command has run.
func openPage(npc, page, filter string) func(*App) {
	return func(a *App) { a.rekindle = &screen.Rekindle{NPC: npc, Page: page, Filter: filter} }
}

// stepResult sends one intent of the rewards, waits for its answer and says what to
// show if it failed: ok is false then, and the result is the status line for it.
func (a *App) stepResult(ctx context.Context, what, id string, err error) (resultMsg, bool) {
	if err != nil {
		return resultMsg{note: what + " not sent: " + err.Error(), bad: true}, false
	}
	st, err := a.sess.Result(ctx, id)
	switch {
	case err != nil:
		return resultMsg{note: what + ": " + err.Error(), bad: true}, false
	case st.State == model.IntentDenied:
		// The server's words for the refusal, as for a Rekindling: not eligible, no
		// ember, out of range, a lapsed or unknown token. The screen stays as it was.
		return resultMsg{note: deniedWords(st), bad: true}, false
	}
	return resultMsg{}, true
}

// embersCommand runs /embers: the embers, boons and vows the server sent, read
// from what the client holds. Nothing is sent.
func (a *App) embersCommand() resultMsg {
	var has bool
	a.sess.View(func(m *model.Model) { has = m.HasRewards() || m.BoonPrev != nil })
	if !has {
		return resultMsg{note: "you have no embers, boons or vows"}
	}
	return resultMsg{after: openPage("", screen.PageEmbers, "")}
}

// boonCommand runs /boon: with nothing, the embers page; with an id, step 1 (what
// an ember would buy); with confirm and an id, step 2 (spend it).
func (a *App) boonCommand(ctx context.Context, arg string) resultMsg {
	word, rest := firstWord(arg)
	if arg == "" {
		return a.embersCommand()
	}
	confirm := strings.EqualFold(word, "confirm")
	boon := word
	if confirm {
		boon = rest
	}
	if boon == "" || strings.ContainsAny(boon, " \t") {
		return resultMsg{note: boonUsage, bad: true}
	}
	var npc, token string
	a.sess.View(func(m *model.Model) {
		offer := ""
		if m.BoonPrev != nil {
			offer = m.BoonPrev.NPC
		}
		npc, token, boon = stepNPC(m, confirm, offer), m.BoonPrev.Token(), m.BoonID(boon)
		if confirm {
			m.ForgetRekindleLine()
		}
	})
	if npc == "" {
		return resultMsg{note: "nobody here to ask: go to the binder", bad: true}
	}
	var id string
	var err error
	if confirm {
		id, err = a.sess.BoonConfirm(ctx, npc, boon, token)
	} else {
		id, err = a.sess.BoonPreview(ctx, npc, boon)
	}
	if r, ok := a.stepResult(ctx, "boon", id, err); !ok {
		return r
	}
	if !confirm {
		return resultMsg{after: openPage(npc, screen.PageEmbers, "")}
	}
	// A spent ember is final: said plainly, with the server's line when it came.
	line := "you spend an ember on " + boon + ": it cannot be taken back"
	a.sess.View(func(m *model.Model) {
		if m.RekindleKind == "ember_spent" {
			line = m.RekindleLast
		}
	})
	return resultMsg{note: line, after: openPage(npc, screen.PageEmbers, "")}
}

// echoCommand runs /echo: with nothing, the Echo page; with CLASS:ABILITY, step 1
// (the server shows that Echo); with confirm and CLASS:ABILITY, step 2 (take it).
func (a *App) echoCommand(ctx context.Context, arg string) resultMsg {
	word, rest := firstWord(arg)
	if arg == "" {
		var has bool
		a.sess.View(func(m *model.Model) {
			k := m.Self.Rekindle
			has = k.GetEcho() != nil || len(k.GetEchoOffer()) > 0 || m.EchoPrev != nil
		})
		if !has {
			return resultMsg{note: "you have no Echo, and none is on offer"}
		}
		return resultMsg{after: openPage("", screen.PageEcho, "")}
	}
	confirm := strings.EqualFold(word, "confirm")
	echo := word
	if confirm {
		echo = rest
	}
	if echo == "" || strings.ContainsAny(echo, " \t") {
		return resultMsg{note: echoUsage, bad: true}
	}
	var npc, token string
	a.sess.View(func(m *model.Model) {
		offer := ""
		if m.EchoPrev != nil {
			offer = m.EchoPrev.NPC
		}
		npc, token, echo = stepNPC(m, confirm, offer), m.EchoPrev.Token(), m.EchoID(echo)
		if confirm {
			m.ForgetRekindleLine()
		}
	})
	if npc == "" {
		return resultMsg{note: "nobody here to ask: go to the binder", bad: true}
	}
	var id string
	var err error
	if confirm {
		id, err = a.sess.EchoConfirm(ctx, npc, echo, token)
	} else {
		id, err = a.sess.EchoPreview(ctx, npc, echo)
	}
	if r, ok := a.stepResult(ctx, "echo", id, err); !ok {
		return r
	}
	if !confirm {
		return resultMsg{after: openPage(npc, screen.PageEcho, "")}
	}
	line := "you take " + echo + " as your Echo"
	a.sess.View(func(m *model.Model) {
		if m.RekindleKind == "echo_chosen" {
			line = m.RekindleLast
		}
	})
	return resultMsg{note: line, after: openPage(npc, screen.PageEcho, "")}
}

// noRollBoard is what /roll says when no NPC known here is marked as the board.
const noRollBoard = "There is no Roll board here."

// rollFilters are the lists /roll may name; none shows every list.
var rollFilters = map[string]bool{"": true, "all": true, "season": true, "recent": true, "vows": true}

// rollCommand runs /roll: it reads the Roll of the Hearth at its board with a talk
// to the NPC the server marks as the board, answered by the Roll before the talk's
// result, and shows the list asked for. With no marked board known it says so and
// sends nothing.
func (a *App) rollCommand(ctx context.Context, arg string) resultMsg {
	filter := strings.ToLower(arg)
	if !rollFilters[filter] {
		return resultMsg{note: rollUsage, bad: true}
	}
	var npc string
	var before int
	a.sess.View(func(m *model.Model) {
		npc, before = m.RollBoard().GetId(), m.RollN
	})
	if npc == "" {
		return resultMsg{note: noRollBoard, bad: true}
	}
	id, err := a.sess.Talk(ctx, npc)
	if r, ok := a.stepResult(ctx, "roll", id, err); !ok {
		return r
	}
	var came bool
	a.sess.View(func(m *model.Model) { came = m.RollN > before })
	if !came {
		return resultMsg{note: "no Roll came: that is not the board of the Roll of the Hearth", bad: true}
	}
	return resultMsg{after: openPage(npc, screen.PageRoll, filter)}
}

// setCommand runs /set: `public on|off`, the character's setting that keeps it on
// or off the Roll of the Hearth and its news, and `headgear on|off`, whether the
// look of its head slot is drawn for others (D237).
func (a *App) setCommand(ctx context.Context, arg string) resultMsg {
	what, value := firstWord(arg)
	on := strings.ToLower(value)
	if on != "on" && on != "off" {
		return resultMsg{note: setUsage, bad: true}
	}
	switch {
	case strings.EqualFold(what, "headgear"):
		return a.setHeadgear(ctx, on == "on")
	case strings.EqualFold(what, "public"):
	default:
		return resultMsg{note: setUsage, bad: true}
	}
	a.sess.View(func(m *model.Model) { m.ForgetRekindleLine() })
	id, err := a.sess.SetPublicRekindling(ctx, on == "on")
	if r, ok := a.stepResult(ctx, "set public", id, err); !ok {
		return r
	}
	line := "public is " + on
	if on == "off" {
		line += ": you are off the Roll of the Hearth and out of its news"
	} else {
		line += ": you are on the Roll of the Hearth and in its news"
	}
	a.sess.View(func(m *model.Model) {
		if m.RekindleKind == "public_rekindling" {
			line = m.RekindleLast
		}
	})
	return resultMsg{note: line}
}

// headgearNotSupported is what /set headgear says when the server does not know
// the setting. A server that does not know the intent's body at all answers
// malformed_command (seq protocol/convert.go:366, server/session.go:1900; the
// reason is core/journal.go:91); one that knows the body but not the kind,
// unknown_intent (core/types.go:597, sim/step.go:790).
const headgearNotSupported = "this server does not support /set headgear (hiding headgear)"

// setHeadgear runs /set headgear on|off: the show_headgear setting (D237). The
// server answers with show_headgear_changed, which the sheet reads; an older
// server refuses the intent as unknown, and that is said as not supported.
func (a *App) setHeadgear(ctx context.Context, on bool) resultMsg {
	id, err := a.sess.SetShowHeadgear(ctx, on)
	if err != nil {
		return resultMsg{note: "set headgear not sent: " + err.Error(), bad: true}
	}
	st, err := a.sess.Result(ctx, id)
	if err != nil {
		return resultMsg{note: "set headgear: " + err.Error(), bad: true}
	}
	return headgearResult(st, on)
}

// headgearResult is what /set headgear says of the server's answer.
func headgearResult(st model.IntentStatus, on bool) resultMsg {
	switch {
	case st.State == model.IntentDenied && (st.Reason == "unknown_intent" || st.Reason == "malformed_command"):
		return resultMsg{note: headgearNotSupported, bad: true}
	case st.State == model.IntentDenied:
		return resultMsg{note: deniedWords(st), bad: true}
	case on:
		return resultMsg{note: "headgear is on: others see what is on your head"}
	}
	return resultMsg{note: "headgear is off: others no longer see what is on your head (it is still worn, with its stats)"}
}
