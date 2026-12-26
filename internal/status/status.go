// SPDX-License-Identifier: AGPL-3.0-or-later

// Package status keeps what neptide last found out about every target, so a
// person or NepFleet can read whether updates and rollbacks work.
package status

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/Serraniel/neptide/internal/updater"
)

// Result is the outcome of a target's last check.
type Result string

// Results.
const (
	Current    Result = "current"     // nothing newer on its track
	Updated    Result = "updated"     // updated in the last cycle
	RolledBack Result = "rolled_back" // the new version failed, the old one runs
	Failed     Result = "failed"
	Pending    Result = "pending" // an update waits, the reason says for what
	Skipped    Result = "skipped" // never updated, the reason says why
)

// Target is one container or service.
type Target struct {
	Kind   string `json:"kind"` // container | service
	Name   string `json:"name"`
	Image  string `json:"image,omitempty"`
	Digest string `json:"digest,omitempty"`
	Track  string `json:"track,omitempty"`
	Result Result `json:"result"`
	Reason string `json:"reason,omitempty"`
	// Beyond is a newer release outside the track.
	Beyond    string    `json:"beyondTrack,omitempty"`
	CheckedAt time.Time `json:"checkedAt"`
	// LastUpdate is the last attempt to update it. It stays when later
	// cycles find nothing to do.
	LastUpdate *Attempt `json:"lastUpdate,omitempty"`
}

// Attempt is one update that was started.
type Attempt struct {
	At     time.Time `json:"at"`
	Result Result    `json:"result"` // updated | rolled_back
	From   string    `json:"from"`
	To     string    `json:"to"`
	Error  string    `json:"error,omitempty"`
}

// Report is the state after the last cycle.
type Report struct {
	Version string `json:"version"`
	// CheckedAt is when the last cycle started, NextCheck when the next one
	// will (missing with --once).
	CheckedAt time.Time  `json:"checkedAt"`
	NextCheck *time.Time `json:"nextCheck,omitempty"`
	// Error is why the last cycle could not look at every target. Targets
	// it didn't reach keep their older state.
	Error   string   `json:"error,omitempty"`
	Targets []Target `json:"targets"`
}

// Store holds the report, and its file if it has one.
type Store struct {
	mu   sync.Mutex
	file string
	rep  Report
}

// New returns an empty store. file may be empty.
func New(version, file string) *Store {
	return &Store{file: file, rep: Report{Version: version, Targets: []Target{}}}
}

// Read reads a status file.
func Read(file string) (*Report, error) {
	raw, err := os.ReadFile(file) //nolint:gosec // the operator's own setting
	if err != nil {
		return nil, err
	}
	var rep Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if rep.Targets == nil {
		rep.Targets = []Target{}
	}
	return &rep, nil
}

// Load takes over the state from before a restart, if there is a file.
func (s *Store) Load() error {
	if s.file == "" {
		return nil
	}
	rep, err := Read(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rep.Version = s.rep.Version
	s.rep = *rep
	return nil
}

// Save writes the file in one step, so a reader never sees half of it.
func (s *Store) Save() error {
	if s.file == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s.Report(), "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.file), ".status-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(append(raw, '\n'))
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.file)
}

// Report is a copy of the current state.
func (s *Store) Report() Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.report()
}

func (s *Store) report() Report {
	rep := s.rep
	rep.Targets = slices.Clone(rep.Targets)
	return rep
}

type key struct {
	swarm bool
	name  string
}

func (t *Target) key() key { return key{t.Kind == "service", t.Name} }

// Cycle records a finished cycle. next is when the following one starts, or
// zero.
func (s *Store) Cycle(start, next time.Time, checks []updater.Check, events []updater.Event, err error) Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Whatever a broken cycle didn't reach keeps its older state.
	s.rep.Targets = merge(s.rep.Targets, start, checks, events, err != nil)
	s.rep.CheckedAt, s.rep.NextCheck, s.rep.Error = start.UTC().Truncate(time.Second), nil, ""
	if !next.IsZero() {
		s.setNext(next)
	}
	if err != nil {
		s.rep.Error = err.Error()
	}
	return s.report()
}

// Partial records a run on request between two cycles: the targets it looked
// at change, everything else stays.
func (s *Store) Partial(start time.Time, checks []updater.Check, events []updater.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rep.Targets = merge(s.rep.Targets, start, checks, events, true)
}

// SetNext changes when the next cycle starts.
func (s *Store) SetNext(next time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setNext(next)
}

func (s *Store) setNext(next time.Time) {
	n := next.UTC().Truncate(time.Second)
	s.rep.NextCheck = &n
}

// merge returns the targets after a run. Those it didn't check are gone,
// unless keep is set.
func merge(before []Target, start time.Time, checks []updater.Check, events []updater.Event, keep bool) []Target {
	old := map[key]Target{}
	for _, t := range before {
		old[t.key()] = t
	}
	// Stopping neptide fails the check it is in: that says nothing about the
	// target, which keeps its older state.
	interrupted := map[key]bool{}
	for _, e := range events {
		if e.Kind == updater.Failed && errors.Is(e.Err, context.Canceled) {
			interrupted[key{e.Swarm, e.Target}] = true
		}
	}
	at := start.UTC().Truncate(time.Second)
	targets := make([]Target, 0, len(checks))
	index := map[key]int{}
	for _, c := range checks {
		if interrupted[key{c.Swarm, c.Target}] {
			continue
		}
		t := Target{Kind: "container", Name: c.Target, Image: c.Image, Digest: c.Digest, Track: c.Track, Result: Current, CheckedAt: at}
		if c.Swarm {
			t.Kind = "service"
		}
		if c.Skipped != "" {
			t.Result, t.Reason = Skipped, c.Skipped
		}
		k := t.key()
		t.LastUpdate = old[k].LastUpdate
		index[k] = len(targets)
		targets = append(targets, t)
	}
	for _, e := range events {
		// A container that isn't watched can still have an event: it shares
		// the network of one that was updated.
		if i, ok := index[key{e.Swarm, e.Target}]; ok {
			apply(&targets[i], e)
		}
	}
	if keep {
		for k, t := range old {
			if _, seen := index[k]; !seen {
				targets = append(targets, t)
			}
		}
	}
	slices.SortFunc(targets, func(a, b Target) int {
		return strings.Compare(a.Kind+"/"+a.Name, b.Kind+"/"+b.Name)
	})
	return targets
}

func apply(t *Target, e updater.Event) {
	now := time.Now().UTC().Truncate(time.Second)
	switch e.Kind {
	case updater.Beyond:
		t.Beyond = e.To
	case updater.Available:
		t.Result, t.Reason = Pending, "notify only: "+e.To+" is available"
	case updater.Deferred:
		t.Result, t.Reason = Pending, "deferred: "+e.To+" waits for the maintenance window ("+e.Window+")"
	case updater.Updated:
		t.Result, t.Reason = Updated, ""
		t.LastUpdate = &Attempt{At: now, Result: Updated, From: e.From, To: e.To}
	case updater.RolledBack:
		t.Result, t.Reason = RolledBack, text(e.Err)
		t.LastUpdate = &Attempt{At: now, Result: RolledBack, From: e.From, To: e.To, Error: text(e.Err)}
	case updater.Failed:
		// After an update or a rollback in the same cycle too: the target
		// needs attention, and lastUpdate still says what happened before.
		t.Result, t.Reason = Failed, text(e.Err)
	case updater.Restarted:
		if t.Result == Current {
			t.Reason = "restarted on schedule (" + e.Window + ")"
		}
	}
}

func text(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out: " + err.Error()
	}
	return err.Error()
}

var results = []Result{Current, Updated, Pending, Skipped, RolledBack, Failed}

func (r Report) counts() map[Result]int {
	n := map[Result]int{}
	for _, t := range r.Targets {
		n[t.Result]++
	}
	return n
}

// Summary is the cycle in one log line: how many targets had which result,
// and why some were not updated.
func (r Report) Summary() []any {
	n := r.counts()
	out := []any{"targets", len(r.Targets)}
	for _, res := range results {
		out = append(out, string(res), n[res])
	}
	var why []string
	for _, t := range r.Targets {
		if t.Result == Skipped || t.Result == Pending {
			why = append(why, t.Name+": "+t.Reason)
		}
	}
	if len(why) > 0 {
		out = append(out, "not_updated", strings.Join(why, "; "))
	}
	return out
}

// Print writes the report as a table.
func (r *Report) Print(w io.Writer, now time.Time) error {
	fmt.Fprintf(w, "neptide %s, last check %s", r.Version, ago(now, r.CheckedAt))
	if r.NextCheck != nil {
		if late := now.Sub(*r.NextCheck); late > time.Minute {
			fmt.Fprintf(w, "; the next one was due %s: a long cycle is running, or neptide is not", ago(now, *r.NextCheck))
		} else {
			fmt.Fprintf(w, ", next %s", r.NextCheck.Local().Format("2006-01-02 15:04"))
		}
	}
	fmt.Fprintln(w)
	if r.Error != "" {
		fmt.Fprintf(w, "The last check stopped early: %s\n", line(r.Error))
	}
	if len(r.Targets) == 0 {
		fmt.Fprintln(w, "No targets: label containers or services with neptide.enable=true.")
		return nil
	}
	fmt.Fprintln(w)
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tRESULT\tIMAGE\tDIGEST\tTRACK\tLAST UPDATE\tREASON")
	for _, t := range r.Targets {
		name := t.Name
		if t.Kind == "service" {
			name += " (service)"
		}
		last := "-"
		if t.LastUpdate != nil {
			last = string(t.LastUpdate.Result) + " " + ago(now, t.LastUpdate.At)
		}
		reason := t.Reason
		if t.Beyond != "" {
			reason = strings.TrimPrefix(reason+"; "+t.Beyond+" is outside its track", "; ")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", line(name), t.Result, dash(line(t.Image)), dash(short(t.Digest)), dash(t.Track), last, line(reason))
	}
	return tw.Flush()
}

func ago(now, t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func short(d string) string {
	d = strings.TrimPrefix(d, "sha256:")
	return d[:min(len(d), 12)]
}

// line keeps an error or a name in its table cell.
func line(s string) string { return strings.Join(strings.Fields(s), " ") }
