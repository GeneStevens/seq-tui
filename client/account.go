package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/GeneStevens/seq-tui/model"
)

// The account page's endpoints the terminal calls (D245.4, doc 39 §6 and §9;
// seq server/offline_api.go): watching the account's offline assignments and
// reading their reports, bringing one home, and "Stop all agents". They are on
// the gateway's host and take the player's own session token, the one the
// terminal signed in with; an agent credential is refused.
const (
	pathAssignments     = "/auth/assignments"
	pathAssignmentsStop = "/auth/assignments/stop"
	pathAgentsStopAll   = "/auth/agents/stop_all"
	pathAgentsResume    = "/auth/agents/resume"
)

// AccountError is a refusal from the account page's endpoints, in the server's
// words.
type AccountError struct {
	Status  int
	Code    string
	Message string
}

func (e *AccountError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("the server answered %d %s", e.Status, e.Code)
}

// account calls one endpoint: body (nil: none) as JSON, the answer into out.
func (s *Session) account(ctx context.Context, method, path string, body, out any) error {
	base, err := HTTPBase(s.cfg.URL)
	if err != nil {
		return err
	}
	if s.cfg.Credential == "" {
		return errors.New("not signed in")
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.Credential)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := s.http
	if hc == nil {
		hc = HTTPClient(s.cfg.TLS)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" && resp.StatusCode == http.StatusNotFound {
			e.Message = "this server has no offline assignments"
		}
		return &AccountError{Status: resp.StatusCode, Code: e.Error, Message: strings.TrimSpace(e.Message)}
	}
	return json.Unmarshal(raw, out)
}

// Assignments are the account's offline assignments: an open one resolved to
// now (looking changes nothing), an ended one with its report.
func (s *Session) Assignments(ctx context.Context) ([]model.Assignment, error) {
	var out struct {
		Assignments []model.Assignment `json:"assignments"`
	}
	err := s.account(ctx, http.MethodGet, pathAssignments, nil, &out)
	return out.Assignments, err
}

// StopAssignment brings the named character's assignment home now, resolved to
// now, and answers it as it ended.
func (s *Session) StopAssignment(ctx context.Context, character string) (model.Assignment, error) {
	var out struct {
		Assignment model.Assignment `json:"assignment"`
	}
	err := s.account(ctx, http.MethodPost, pathAssignmentsStop, map[string]string{"character": character}, &out)
	return out.Assignment, err
}

// StopAllAgents is "Stop all agents" (doc 39 §9): every agent session of the
// account ends, its agent credentials are paused until the player turns them
// back on, and every assignment comes home. It answers the server's words and
// the assignments it brought home.
func (s *Session) StopAllAgents(ctx context.Context) (string, []model.Assignment, error) {
	var out struct {
		Message     string             `json:"message"`
		Assignments []model.Assignment `json:"assignments"`
	}
	err := s.account(ctx, http.MethodPost, pathAgentsStopAll, nil, &out)
	return out.Message, out.Assignments, err
}

// ResumeAgents turns the account's paused agent credentials back on; it answers
// how many.
func (s *Session) ResumeAgents(ctx context.Context) (int, error) {
	var out struct {
		Resumed []string `json:"resumed"`
	}
	err := s.account(ctx, http.MethodPost, pathAgentsResume, nil, &out)
	return len(out.Resumed), err
}
