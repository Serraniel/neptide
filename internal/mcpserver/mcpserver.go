// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mcpserver lets an AI agent look at neptide and ask it for a check
// or an update now, over the Model Context Protocol. It never updates
// anything itself: requests go to neptide's own loop, one at a time, so
// labels, windows, signatures and the health gate apply as always.
package mcpserver

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Serraniel/neptide/internal/updater"
)

// Kinds of runs.
const (
	Cycle  = "cycle"  // on neptide's own schedule
	Check  = "check"  // on request, only looks
	Update = "update" // on request, applies
)

// Event is an updater.Event for the agent.
type Event struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Swarm  bool   `json:"swarm,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Text   string `json:"text"`
}

// Run is one cycle, or one check or update on request.
type Run struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"` // empty: every target
	// State is queued, running, done or failed. A done run can still have
	// failed or rolled_back events.
	State    string    `json:"state"`
	Started  time.Time `json:"started,omitzero"`
	Finished time.Time `json:"finished,omitzero"`
	Error    string    `json:"error,omitempty"`
	Events   []Event   `json:"events"`
}

const (
	keepRuns   = 30
	maxQueued  = 8
	maxWait    = 50 // seconds; proxies such as Cloudflare give up after 100
	minToken   = 32
	maxReqBody = 64 << 10
)

// Server keeps the last runs and queues requests for neptide's loop.
type Server struct {
	Version string
	// Info is what status says about the settings.
	Info map[string]string
	// Targets lists what neptide looks after.
	Targets func(context.Context) ([]updater.Target, error)

	mu       sync.Mutex
	runs     []*Run // oldest first
	lastID   int
	next     time.Time
	changed  chan struct{} // closed and replaced whenever a run changes
	requests chan string
}

// New returns a server with nothing run yet.
func New(version string, info map[string]string, targets func(context.Context) ([]updater.Target, error)) *Server {
	return &Server{Version: version, Info: info, Targets: targets, changed: make(chan struct{}), requests: make(chan string, maxQueued)}
}

// Requests gives neptide's loop the IDs of the runs asked for.
func (s *Server) Requests() <-chan string { return s.requests }

// SetNext tells when the next cycle starts.
func (s *Server) SetNext(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = t
}

func (s *Server) wake() { close(s.changed); s.changed = make(chan struct{}) }

func (s *Server) add(kind, target, state string) *Run {
	s.lastID++
	r := &Run{ID: strconv.Itoa(s.lastID), Kind: kind, Target: target, State: state, Events: []Event{}}
	s.runs = append(s.runs, r)
	if len(s.runs) > keepRuns {
		// The oldest one that is over: a queued run must stay.
		if i := slices.IndexFunc(s.runs, func(r *Run) bool { return r.State == "done" || r.State == "failed" }); i >= 0 {
			s.runs = slices.Delete(s.runs, i, i+1)
		}
	}
	return r
}

func (s *Server) find(id string) *Run {
	if i := slices.IndexFunc(s.runs, func(r *Run) bool { return r.ID == id }); i >= 0 {
		return s.runs[i]
	}
	return nil
}

// Begin marks a requested run as running and returns it. With id "", it
// records a cycle of neptide's own.
func (s *Server) Begin(id string) Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.find(id)
	if r == nil {
		r = s.add(Cycle, "", "")
	}
	r.State, r.Started = "running", time.Now().UTC()
	s.wake()
	return *r
}

// End records what a run did.
func (s *Server) End(id string, events []updater.Event, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.find(id)
	if r == nil {
		return
	}
	r.State, r.Finished = "done", time.Now().UTC()
	if err != nil {
		r.State, r.Error = "failed", err.Error()
	}
	out := make([]Event, 0, len(events))
	for _, e := range events {
		out = append(out, Event{Kind: string(e.Kind), Target: e.Target, Swarm: e.Swarm, From: e.From, To: e.To, Text: e.String()})
	}
	r.Events = out
	s.wake()
}

var errBusy = errors.New("too many runs are waiting already; see status")

func (s *Server) request(kind, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.requests) == cap(s.requests) {
		return "", errBusy
	}
	r := s.add(kind, target, "queued")
	s.requests <- r.ID // only sent to under the lock, so there is room
	return r.ID, nil
}

// wait returns a run once it is over, or as it is when the time is up.
func (s *Server) wait(ctx context.Context, id string, seconds int) (Run, error) {
	timer := time.NewTimer(time.Duration(min(max(seconds, 0), maxWait)) * time.Second)
	defer timer.Stop()
	for up := false; ; {
		s.mu.Lock()
		r, changed := s.find(id), s.changed
		if r == nil {
			s.mu.Unlock()
			return Run{}, fmt.Errorf("no run %q; status lists the last ones", id)
		}
		now := *r
		s.mu.Unlock()
		if up || now.State == "done" || now.State == "failed" {
			return now, nil
		}
		select {
		case <-ctx.Done():
			return Run{}, ctx.Err()
		case <-timer.C:
			up = true
		case <-changed:
		}
	}
}

type status struct {
	Version  string            `json:"version"`
	Settings map[string]string `json:"settings"`
	Now      time.Time         `json:"now"`
	Next     time.Time         `json:"nextCycle,omitzero"`
	Runs     []Run             `json:"runs"` // newest first
}

func (s *Server) status() status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := status{Version: s.Version, Settings: s.Info, Now: time.Now().UTC(), Next: s.next, Runs: []Run{}}
	for _, r := range slices.Backward(s.runs) {
		st.Runs = append(st.Runs, *r)
	}
	return st
}

type (
	noArgs  struct{}
	runArgs struct {
		Target string `json:"target,omitempty" jsonschema:"only this container or service, by its name in list_targets (default: all)"`
		Wait   int    `json:"wait,omitempty" jsonschema:"wait up to this many seconds (at most 50) for the result (default 50)"`
	}
	getArgs struct {
		ID   string `json:"id" jsonschema:"the run's id"`
		Wait int    `json:"wait,omitempty" jsonschema:"wait up to this many seconds (at most 50) for it to finish"`
	}
)

func answer(v any, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return nil, nil, err // the SDK makes it the tool's error
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
}

const instructions = `neptide updates Docker containers and swarm services to newer images, behind a health gate with rollback. list_targets shows what it looks after, check_updates what is newer, run_updates applies it now. Labels decide: a target in mode notify is only reported, and one outside its maintenance window waits (event deferred). A run that takes longer than the wait answers with state running: follow it with get_run.`

func (s *Server) tools() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "neptide", Version: s.Version},
		&mcp.ServerOptions{Instructions: instructions, Capabilities: &mcp.ServerCapabilities{}})
	yes, no := true, false
	reads := &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &no}

	mcp.AddTool(srv, &mcp.Tool{Name: "status", Annotations: reads,
		Description: "Version, settings, when the next cycle starts, and the last runs with what they did."},
		func(context.Context, *mcp.CallToolRequest, noArgs) (*mcp.CallToolResult, any, error) {
			return answer(s.status(), nil)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "list_targets", Annotations: reads,
		Description: "The containers and services neptide looks after, with mode, track and window as their labels say."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, any, error) {
			return answer(s.Targets(ctx))
		})
	start := func(kind string) mcp.ToolHandlerFor[runArgs, any] {
		return func(ctx context.Context, _ *mcp.CallToolRequest, a runArgs) (*mcp.CallToolResult, any, error) {
			if a.Target != "" {
				all, err := s.Targets(ctx)
				if err != nil {
					return nil, nil, err
				}
				if !slices.ContainsFunc(all, func(t updater.Target) bool { return t.Name == a.Target }) {
					return nil, nil, fmt.Errorf("neptide doesn't look after %q; see list_targets", a.Target)
				}
			}
			id, err := s.request(kind, a.Target)
			if err != nil {
				return nil, nil, err
			}
			if a.Wait == 0 {
				a.Wait = maxWait
			}
			return answer(s.wait(ctx, id, a.Wait))
		}
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "check_updates", Annotations: reads,
		Description: "Asks the registries what is newer, and changes nothing."}, start(Check))
	mcp.AddTool(srv, &mcp.Tool{Name: "run_updates", Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes},
		Description: "Applies updates now, as a normal cycle would: health-gated, rolled back on failure, within maintenance windows."}, start(Update))
	mcp.AddTool(srv, &mcp.Tool{Name: "get_run", Annotations: reads,
		Description: "One run's state and events."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a getArgs) (*mcp.CallToolResult, any, error) {
			return answer(s.wait(ctx, a.ID, a.Wait))
		})
	return srv
}

// CheckToken refuses a token short enough to guess.
func CheckToken(token string) error {
	if len(token) < minToken {
		return fmt.Errorf("the MCP token needs at least %d characters, e.g. from openssl rand -hex 32", minToken)
	}
	return nil
}

// Handler serves MCP at /mcp for requests with the token.
func (s *Server) Handler(token string) http.Handler {
	srv := s.tools()
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxReqBody,
		// Behind a tunnel the Host is a public name. Every request needs the
		// token, so a web page rebinding DNS to us gets nothing.
		DisableLocalhostProtection: true,
	})
	want := sha256.Sum256([]byte(token))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
		scheme, secret, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		got := sha256.Sum256([]byte(strings.TrimSpace(secret)))
		if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="neptide"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
	return mux
}
