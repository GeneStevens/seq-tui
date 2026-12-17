package client

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// The account page's endpoints take the player's own session token, on the
// gateway's host; a refusal comes back in the server's words.
func TestAccountCallsTheGatewaysHostWithTheSessionToken(t *testing.T) {
	answer := func(status int, body string) *http.Response {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
	}
	var got *http.Request
	s := &Session{cfg: Config{URL: "wss://play.example:8443/seq/v1", Credential: "tok"}}
	s.http = &http.Client{Transport: roundTrip(func(r *http.Request) *http.Response {
		got = r
		if r.URL.Path == pathAssignmentsStop {
			return answer(http.StatusNotFound, `{"error":"no_assignment","message":"That character is not on an assignment."}`)
		}
		return answer(http.StatusOK, `{"assignments":[{"name":"Brannoc","open":true,"report":{"kills":3}}]}`)
	})}
	list, err := s.Assignments(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != "Brannoc" || !list[0].Open || list[0].Report.Kills != 3 {
		t.Fatalf("assignments: %+v %v", list, err)
	}
	if got.URL.String() != "https://play.example:8443/auth/assignments" || got.Header.Get("Authorization") != "Bearer tok" {
		t.Errorf("asked %s with %q", got.URL, got.Header.Get("Authorization"))
	}
	if _, err := s.StopAssignment(context.Background(), "Cora"); err == nil || err.Error() != "That character is not on an assignment." {
		t.Errorf("a refusal should be the server's words: %v", err)
	}
}
