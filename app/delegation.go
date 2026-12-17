package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// Delegation at the command line (D245; seq-design doc 39): /handoff hands the
// character's turns in a turn-based instance to its agent and takes them back;
// /assign sets an offline assignment; /assignments watches them and reads their
// reports; /agents stops (or resumes) every agent of the account. Every rule,
// refusal and number is the server's: the client sends and shows.

const (
	handoffUsage = "usage: /handoff on (your agent takes your turns), /handoff off (take them back), /handoff no [NAME] (refuse an ask), /handoff (where it stands)"
	assignUsage  = "usage: /assign hunt|trade|gather|errand AREA HOURS [cautious|steady|bold] [for ID] [bags] [level N] [budget], in a town or at your bind point"
	agentsUsage  = "usage: /agents stop (ends every agent session, pauses their credentials and brings every assignment home) or /agents resume"
)

// notes puts lines in the log, as the client's own.
func (a *App) notes(lines []string) { a.sess.View(func(m *model.Model) { noteAll(m, lines) }) }

// noteAll puts lines in the log of a model already in hand.
func noteAll(m *model.Model, lines []string) {
	for _, l := range lines {
		m.Notice(l)
	}
}

// handoffCommand runs /handoff.
func (a *App) handoffCommand(ctx context.Context, arg string) resultMsg {
	action, rest := firstWord(strings.ToLower(arg))
	asker := ""
	switch action {
	case "":
		var lines []string
		a.sess.View(func(m *model.Model) { lines = m.HandoffLines() })
		if len(lines) == 0 {
			return resultMsg{note: "no handoff: /handoff on gives your turns in a turn-based instance to your agent"}
		}
		a.notes(lines)
		return resultMsg{note: "handoff: the log says where it stands"}
	case "on", "off":
		if rest != "" {
			return resultMsg{note: handoffUsage, bad: true}
		}
	case "no":
		if rest != "" {
			var ok bool
			a.sess.View(func(m *model.Model) { asker, ok = m.HandoffAsker(rest) })
			if !ok {
				return resultMsg{note: "handoff no: " + rest + " is not asking to hand their turns over", bad: true}
			}
		}
	default:
		return resultMsg{note: handoffUsage, bad: true}
	}
	id, err := a.sess.Handoff(ctx, action, asker)
	if r, ok := a.stepResult(ctx, "handoff "+action, id, err); !ok {
		return r
	}
	switch action {
	case "on":
		return resultMsg{note: "handoff on: the log says when your agent takes your turns"}
	case "off":
		return resultMsg{note: "handoff off: your turns are yours"}
	}
	return resultMsg{note: "handoff no: said"}
}

// parseAssign reads /assign's words into the server's request; a non-empty
// string is what is wrong with them.
func parseAssign(arg string) (*pb.SetAssignment, string) {
	f := strings.Fields(strings.ToLower(arg))
	if len(f) < 3 {
		return nil, assignUsage
	}
	hours, err := strconv.ParseUint(f[2], 10, 32)
	if err != nil {
		return nil, "assign: HOURS is a whole number, 1 to 12"
	}
	req := &pb.SetAssignment{Kind: f[0], Area: f[1], Hours: uint32(hours), Danger: "steady"}
	for i := 3; i < len(f); i++ {
		switch w := f[i]; w {
		case "cautious", "steady", "bold":
			req.Danger = w
		case "bags":
			req.StopBagsFull = true
		case "budget":
			req.StopBudget = true
		case "for", "level":
			if i+1 >= len(f) {
				return nil, assignUsage
			}
			i++
			if w == "for" {
				req.Target = f[i]
				continue
			}
			n, err := strconv.ParseUint(f[i], 10, 32)
			if err != nil {
				return nil, "assign: level N is a whole number"
			}
			req.StopLevel = uint32(n)
		default:
			return nil, "assign: " + w + "? " + assignUsage
		}
	}
	return req, ""
}

// assignCommand runs /assign: it sets an offline assignment, and the server then
// logs the character out.
func (a *App) assignCommand(ctx context.Context, arg string) resultMsg {
	if arg == "" {
		var meter string
		a.sess.View(func(m *model.Model) { meter = model.UnattendedWords(m.Unattended) })
		if meter != "" {
			a.notes([]string{meter + "."})
		}
		return resultMsg{note: assignUsage}
	}
	req, why := parseAssign(arg)
	if why != "" {
		return resultMsg{note: why, bad: true}
	}
	id, err := a.sess.SetAssignment(ctx, req)
	if r, ok := a.stepResult(ctx, "assign", id, err); !ok {
		return r
	}
	return resultMsg{note: "assignment set: your character leaves the world to work. /assignments shows how it goes; signing in to it brings it home"}
}

// assignmentsCommand runs /assignments: every assignment of the account and its
// report, in the log; /assignments stop NAME brings one home.
func (a *App) assignmentsCommand(ctx context.Context, arg string) resultMsg {
	word, name := firstWord(arg)
	now := time.Now().UnixMilli()
	switch {
	case strings.EqualFold(word, "stop") && name != "":
		as, err := a.sess.StopAssignment(ctx, name)
		if err != nil {
			return resultMsg{note: "assignments stop: " + err.Error(), bad: true}
		}
		a.sess.View(func(m *model.Model) { noteAll(m, m.AssignmentLines(as, now)) })
		return resultMsg{note: as.Name + " is home: the log has the report"}
	case arg != "":
		return resultMsg{note: "usage: /assignments (each one and its report) or /assignments stop NAME (bring it home now)", bad: true}
	}
	list, err := a.sess.Assignments(ctx)
	if err != nil {
		return resultMsg{note: "assignments: " + err.Error(), bad: true}
	}
	if len(list) == 0 {
		return resultMsg{note: "no assignments: /assign sets one, in a town or at your bind point"}
	}
	a.sess.View(func(m *model.Model) {
		for _, as := range list {
			noteAll(m, m.AssignmentLines(as, now))
		}
		if u := model.UnattendedWords(m.Unattended); u != "" {
			m.Notice(u + ".")
		}
	})
	return resultMsg{note: "assignments: the log has each one"}
}

// agentsCommand runs /agents stop and /agents resume.
func (a *App) agentsCommand(ctx context.Context, arg string) resultMsg {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "stop":
		msg, home, err := a.sess.StopAllAgents(ctx)
		if err != nil {
			return resultMsg{note: "agents stop: " + err.Error(), bad: true}
		}
		now := time.Now().UnixMilli()
		a.sess.View(func(m *model.Model) {
			for _, as := range home {
				noteAll(m, m.AssignmentLines(as, now))
			}
		})
		return resultMsg{note: firstNonEmpty(msg, "your agents are stopped")}
	case "resume":
		n, err := a.sess.ResumeAgents(ctx)
		if err != nil {
			return resultMsg{note: "agents resume: " + err.Error(), bad: true}
		}
		return resultMsg{note: "agent credentials turned back on: " + strconv.Itoa(n)}
	}
	return resultMsg{note: agentsUsage, bad: true}
}
