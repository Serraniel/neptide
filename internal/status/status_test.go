// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Serraniel/neptide/internal/updater"
)

func byName(r Report) map[string]Target {
	out := map[string]Target{}
	for _, t := range r.Targets {
		out[t.Kind+"/"+t.Name] = t
	}
	return out
}

func TestCycle(t *testing.T) {
	file := filepath.Join(t.TempDir(), "status.json")
	s := New("v1", file)
	start := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	checks := []updater.Check{
		{Target: "web", Image: "web:2", Digest: "sha256:2", Track: "minor"},
		{Target: "web", Swarm: true},
		{Target: "db"}, {Target: "late"}, {Target: "told"}, {Target: "idle"},
		{Target: "local", Skipped: "built locally"},
	}
	r := s.Cycle(start, start.Add(time.Hour), checks, []updater.Event{
		{Kind: updater.Updated, Target: "web", From: "web:1", To: "web:2"},
		{Kind: updater.Failed, Target: "web", Swarm: true, Err: errors.New("no manifest")},
		{Kind: updater.RolledBack, Target: "db", From: "db:1", To: "db:2", Err: errors.New("unhealthy")},
		{Kind: updater.Deferred, Target: "late", To: "late:2", Window: "Sun 03:00-04:00"},
		{Kind: updater.Available, Target: "told", To: "told:2"},
		{Kind: updater.Beyond, Target: "idle", To: "3.0"},
		{Kind: updater.Failed, Target: "unwatched", Err: errors.New("x")},
	}, nil)
	got := byName(r)
	for name, want := range map[string]Result{
		"container/web": Updated, "service/web": Failed, "container/db": RolledBack, "container/late": Pending,
		"container/told": Pending, "container/idle": Current, "container/local": Skipped,
	} {
		if got[name].Result != want {
			t.Errorf("%s: %q, want %q", name, got[name].Result, want)
		}
		if got[name].Reason == "" && (want == Failed || want == RolledBack || want == Pending || want == Skipped) {
			t.Errorf("%s is %s without a reason", name, want)
		}
	}
	if len(got) != len(checks) {
		t.Errorf("%d targets, want %d", len(got), len(checks))
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	// After a restart, a quiet cycle keeps what the last update did.
	s = New("v2", file)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	r = s.Cycle(start.Add(time.Hour), time.Time{}, []updater.Check{{Target: "web"}, {Target: "db"}}, nil, nil)
	got = byName(r)
	if len(got) != 2 || r.Version != "v2" || r.NextCheck != nil {
		t.Errorf("after the second cycle: %+v", r)
	}
	if w := got["container/web"]; w.Result != Current || w.LastUpdate == nil || w.LastUpdate.Result != Updated || w.LastUpdate.To != "web:2" {
		t.Errorf("web lost its last update: %+v", w)
	}
	if d := got["container/db"]; d.LastUpdate == nil || d.LastUpdate.Error != "unhealthy" {
		t.Errorf("db lost its rollback: %+v", d)
	}

	// Stopping neptide during a check is no failure of the target.
	r = s.Cycle(start.Add(90*time.Minute), time.Time{}, []updater.Check{{Target: "web"}, {Target: "db"}},
		[]updater.Event{{Kind: updater.Failed, Target: "db", Err: context.Canceled}}, errors.New("stopped"))
	if d := byName(r)["container/db"]; d.Result != Current || !d.CheckedAt.Equal(start.Add(time.Hour)) {
		t.Errorf("db after an interrupted check: %+v", d)
	}

	// A cycle that couldn't list everything keeps the targets it didn't see.
	r = s.Cycle(start.Add(2*time.Hour), time.Time{}, []updater.Check{{Target: "web"}}, nil, errors.New("swarm info"))
	if got = byName(r); r.Error == "" || !got["container/db"].CheckedAt.Before(got["container/web"].CheckedAt) {
		t.Errorf("after a broken cycle: %+v", r)
	}
}

func TestPartial(t *testing.T) {
	s := New("v1", "")
	start := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	s.Cycle(start, start.Add(time.Hour), []updater.Check{{Target: "web"}, {Target: "db"}}, nil, errors.New("swarm info"))
	s.Partial(start.Add(time.Minute), []updater.Check{{Target: "web", Image: "web:2"}},
		[]updater.Event{{Kind: updater.Updated, Target: "web", From: "web:1", To: "web:2"}})
	r := s.Report()
	got := byName(r)
	if w := got["container/web"]; w.Result != Updated || w.LastUpdate == nil || w.LastUpdate.To != "web:2" {
		t.Errorf("web after its update on request: %+v", w)
	}
	if d := got["container/db"]; d.Result != Current || !d.CheckedAt.Equal(start) {
		t.Errorf("db was not part of the run: %+v", d)
	}
	if !r.CheckedAt.Equal(start) || r.Error == "" || r.NextCheck == nil {
		t.Errorf("a run on request is no cycle: %+v", r)
	}
	s.SetNext(start.Add(time.Minute))
	if n := s.Report().NextCheck; !n.Equal(start.Add(time.Minute)) {
		t.Errorf("next check %v", n)
	}
}

func TestPrint(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	due := now.Add(-time.Hour)
	r := Report{Version: "v1", CheckedAt: now.Add(-3 * time.Hour), NextCheck: &due, Targets: []Target{
		{Kind: "service", Name: "api", Result: RolledBack, Reason: "unhealthy:\nexit 1", Digest: "sha256:0123456789abcdef", LastUpdate: &Attempt{At: due, Result: RolledBack}},
	}}
	var b strings.Builder
	if err := r.Print(&b, now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"last check 3h ago", "was due 1h ago", "api (service)", "rolled_back 1h ago", "0123456789ab ", "unhealthy: exit 1"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in\n%s", want, b.String())
		}
	}
}

func TestSaveWithoutFile(t *testing.T) {
	if err := New("v1", "").Save(); err != nil {
		t.Error(err)
	}
	if err := New("v1", filepath.Join(t.TempDir(), "missing", "s.json")).Save(); err == nil {
		t.Error("an unwritable file is no error")
	}
}
