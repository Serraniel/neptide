// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Serraniel/neptide/internal/updater"
)

const token = "0123456789abcdef0123456789abcdef"

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	r.Host = "neptide.example.org" // as behind a tunnel
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, s *Server) func(tool string, args any) (string, bool) {
	t.Helper()
	srv := httptest.NewServer(s.Handler(token))
	t.Cleanup(srv.Close)
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(),
		&mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return func(tool string, args any) (string, bool) {
		t.Helper()
		res, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		return res.Content[0].(*mcp.TextContent).Text, res.IsError
	}
}

func web(context.Context) ([]updater.Target, error) {
	return []updater.Target{{Name: "web", Image: "nginx:1"}}, nil
}

func TestRunsOnRequest(t *testing.T) {
	s := New("v1", map[string]string{"track": "digest"}, web)
	call := connect(t, s)
	go func() { // neptide's loop
		for id := range s.Requests() {
			r := s.Begin(id)
			if r.Kind == Update {
				s.End(id, []updater.Event{{Kind: updater.RolledBack, Target: r.Target, Err: errors.New("unhealthy")}}, nil)
			} else {
				s.End(id, nil, errors.New("no Docker"))
			}
		}
	}()
	defer close(s.requests)
	if out, failed := call("run_updates", map[string]any{"target": "web"}); failed || !strings.Contains(out, "rolled_back") || !strings.Contains(out, "unhealthy") {
		t.Errorf("update: %v %s", failed, out)
	}
	if out, _ := call("check_updates", nil); !strings.Contains(out, `"state":"failed"`) || !strings.Contains(out, "no Docker") {
		t.Errorf("check: %s", out)
	}
	if out, failed := call("run_updates", map[string]any{"target": "db"}); !failed || !strings.Contains(out, "list_targets") {
		t.Errorf("unknown target: %v %s", failed, out)
	}
	if out, _ := call("status", nil); !strings.Contains(out, `"kind":"update"`) || !strings.Contains(out, `"track":"digest"`) {
		t.Errorf("status: %s", out)
	}
	if out, _ := call("list_targets", nil); !strings.Contains(out, "nginx:1") {
		t.Errorf("targets: %s", out)
	}
	if _, failed := call("get_run", map[string]any{"id": "99"}); !failed {
		t.Error("an unknown run was found")
	}
}

func TestQueueIsBoundedAndKeepsWaitingRuns(t *testing.T) {
	s := New("v1", nil, web)
	for range maxQueued {
		if _, err := s.request(Check, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.request(Check, ""); !errors.Is(err, errBusy) {
		t.Errorf("one too many: %v", err)
	}
	for range 2 * keepRuns {
		s.End(s.Begin("").ID, nil, nil)
	}
	if len(s.runs) > keepRuns+maxQueued || s.find("1") == nil {
		t.Errorf("%d runs kept, the first queued one: %v", len(s.runs), s.find("1"))
	}
	begun := time.Now()
	if r, err := s.wait(t.Context(), "1", 1); err != nil || r.State != "queued" || time.Since(begun) < time.Second {
		t.Errorf("wait: %+v %v", r, err)
	}
}

func TestNeedsTheToken(t *testing.T) {
	h := New("v1", nil, web).Handler(token)
	for _, authz := range []string{"", "Bearer", "Bearer ", "Bearer wrong", "Basic " + token, token} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
		req.Header.Set("Authorization", authz)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%q: %d", authz, rec.Code)
		}
	}
	if CheckToken("short") == nil || CheckToken(token) != nil {
		t.Error("CheckToken")
	}
}
