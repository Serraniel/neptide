// SPDX-License-Identifier: AGPL-3.0-or-later

package kuma

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// OptOutLabel on a service or container keeps its monitors out of
// maintenance windows; NeptideOptOutLabel is the same for standalone
// neptide setups.
const (
	OptOutLabel        = "nepfleet.maintenance"
	NeptideOptOutLabel = "neptide.maintenance"
)

// MonitorRef identifies a stack's monitor: ID is the AutoKuma id (the
// <id> in kuma.<id>.<type>.name), Name its display name, and Key the value
// of its MatchTag, if its labels give it one.
type MonitorRef struct{ ID, Name, Key string }

// AutoKumaTag is the tag AutoKuma before 1.0 put on monitors it manages,
// with the label id as value. Later versions keep that in their own
// database instead, so their monitors have no tag.
const AutoKumaTag = "AutoKuma"

// MatchTag is the tag whose value tells monitors apart that have the same
// name, for example the same template on two hosts. NepFleet adds it to
// every monitor it renders (kuma.<id>.<type>.tag_names), with a value
// unique to the host, the stack and the id. Its AutoKuma id is the same,
// because tag_names names a tag by its id; it isn't "nepfleet", which the
// uptime-kuma template already uses for its notification.
const MatchTag = "nepfleet-id"

// MonitorRefs returns the AutoKuma monitors a rendered compose file declares,
// with ${VAR} in names taken from env.
func MonitorRefs(compose []byte, env map[string]string) []MonitorRef {
	var doc struct {
		Services map[string]struct {
			Labels any `yaml:"labels"`
		} `yaml:"services"`
	}
	if yaml.Unmarshal(compose, &doc) != nil {
		return nil
	}
	var out []MonitorRef
	for _, svc := range doc.Services {
		out = append(out, RefsFromLabels(labelMap(svc.Labels), env)...)
	}
	return dedup(out)
}

// notMonitor are the AutoKuma entity types that have a name but are no
// monitor.
var notMonitor = map[string]bool{"tag": true, "notification": true, "docker_host": true, "status_page": true, "maintenance": true}

// RefsFromLabels returns the AutoKuma monitors one container or service
// declares in its labels (kuma.<id>.<type>.name), unless it opts out.
// ${VAR} in names is taken from env; labels of a running container are
// already interpolated, so env may be nil there.
func RefsFromLabels(labels map[string]string, env map[string]string) []MonitorRef {
	if labels[OptOutLabel] == "false" || labels[NeptideOptOutLabel] == "false" {
		return nil
	}
	var out []MonitorRef
	for k, v := range labels {
		parts := strings.Split(k, ".")
		if len(parts) == 4 && parts[0] == "kuma" && parts[3] == "name" && !notMonitor[parts[2]] {
			key := tagValue(labels["kuma."+parts[1]+"."+parts[2]+".tag_names"], MatchTag)
			out = append(out, MonitorRef{ID: parts[1], Name: os.Expand(v, func(n string) string { return env[n] }), Key: key})
		}
	}
	return dedup(out)
}

// tagValue is the value of tag name in an AutoKuma tag_names label
// ([{"name": …, "value": …}]), or "".
func tagValue(tagNames, name string) string {
	var tags []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if json.Unmarshal([]byte(tagNames), &tags) != nil {
		return ""
	}
	for _, t := range tags {
		if t.Name == name {
			return t.Value
		}
	}
	return ""
}

func dedup(refs []MonitorRef) []MonitorRef {
	seen := map[string]bool{}
	var out []MonitorRef
	for _, r := range refs {
		if !seen[r.ID] {
			seen[r.ID] = true
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Match finds Kuma monitors for refs: by MatchTag value (Key), else by
// AutoKuma tag value, else by a name that exactly one monitor has. Ambiguous
// names are skipped and reported, so another host's monitor with the same
// name is never silenced. A monitor with either tag is never matched by
// name.
func Match(all []Monitor, refs []MonitorRef) (ids []int, ambiguous []string) {
	byKey := map[string][]int{}
	byTag := map[string][]int{}
	byName := map[string][]int{} // only monitors without a tag
	for _, m := range all {
		tagged := false
		for _, t := range m.Tags {
			switch {
			case t.Value == "":
			case t.Name == MatchTag:
				byKey[t.Value] = append(byKey[t.Value], m.ID)
				tagged = true
			case t.Name == AutoKumaTag:
				byTag[t.Value] = append(byTag[t.Value], m.ID)
				tagged = true
			}
		}
		// A tagged monitor belongs to that tag; matching it by name could
		// silence another host's monitor.
		if !tagged {
			byName[m.Name] = append(byName[m.Name], m.ID)
		}
	}
	for _, r := range refs {
		if r.Key != "" && len(byKey[r.Key]) > 0 {
			if len(byKey[r.Key]) == 1 {
				ids = append(ids, byKey[r.Key][0])
			} else {
				ambiguous = append(ambiguous, r.ID)
			}
			continue
		}
		switch {
		case len(byTag[r.ID]) == 1:
			ids = append(ids, byTag[r.ID][0])
		case len(byTag[r.ID]) == 0 && len(byName[r.Name]) == 1:
			ids = append(ids, byName[r.Name][0])
		case len(byTag[r.ID]) > 1 || len(byName[r.Name]) > 1:
			ambiguous = append(ambiguous, r.ID)
		}
	}
	return ids, ambiguous
}

func labelMap(labels any) map[string]string {
	out := map[string]string{}
	switch l := labels.(type) {
	case map[string]any:
		for k, v := range l {
			out[k] = fmt.Sprint(v)
		}
	case []any:
		for _, item := range l {
			if s, ok := item.(string); ok {
				k, v, _ := strings.Cut(s, "=")
				out[k] = v
			}
		}
	}
	return out
}

// Target is one Kuma instance with credentials.
type Target struct {
	Name, URL, Username, Password string
}

// String never shows the password (also used by %v and %+v).
func (t Target) String() string { return t.Name + " (" + t.URL + ", user " + t.Username + ")" }

// LogValue keeps the password out of structured logs.
func (t Target) LogValue() slog.Value {
	return slog.GroupValue(slog.String("name", t.Name), slog.String("url", t.URL), slog.String("username", t.Username))
}

// Window is an open maintenance window across instances.
type Window struct {
	parts []open
}

type open struct {
	target Target
	m      Maintenance
}

// Open puts the named monitors into a manual maintenance window in every
// target that has them. Problems are returned as warnings, never as errors:
// a monitoring outage must not block a deployment.
// The window is scheduled from a minute ago until maxDuration from now, so it
// expires on its own even if the caller is killed before it can close it.
func Open(ctx context.Context, targets []Target, monitors []MonitorRef, title, description string, maxDuration time.Duration, hc *http.Client) (*Window, []string) {
	w := &Window{}
	var warnings []string
	for _, t := range targets {
		tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		ids, err := func() ([]int, error) {
			k, err := Login(tctx, t.URL, t.Username, t.Password, hc)
			if err != nil {
				return nil, err
			}
			defer k.Close()
			all, err := k.Monitors(tctx)
			if err != nil {
				return nil, err
			}
			ids, ambiguous := Match(all, monitors)
			for _, a := range ambiguous {
				warnings = append(warnings, fmt.Sprintf("Uptime Kuma %s: monitor %q is ambiguous (several monitors match), not put into maintenance", t.Name, a))
			}
			if len(ids) == 0 {
				return nil, nil
			}
			now := time.Now()
			m, err := k.StartMaintenance(tctx, MaintenanceWindow{Title: title, Description: description, Monitors: ids,
				StatusPages: k.pagesFor(tctx, ids), Start: now.Add(-time.Minute), End: now.Add(maxDuration)})
			if err != nil {
				return nil, err
			}
			w.parts = append(w.parts, open{target: t, m: m})
			return ids, nil
		}()
		cancel()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Uptime Kuma %s: no maintenance window (%v)", t.Name, err))
		} else if ids != nil {
			warnings = append(warnings, fmt.Sprintf("Uptime Kuma %s: %d monitor(s) in maintenance", t.Name, len(ids)))
		}
	}
	return w, warnings
}

// Close ends every window that was opened.
func (w *Window) Close(ctx context.Context, hc *http.Client) []string {
	var warnings []string
	for _, p := range w.parts {
		tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := func() error {
			k, err := Login(tctx, p.target.URL, p.target.Username, p.target.Password, hc)
			if err != nil {
				return err
			}
			defer k.Close()
			return k.EndMaintenance(tctx, p.m)
		}()
		cancel()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Uptime Kuma %s: could not end %s, end it in the UI (%v)", p.target.Name, p.m, err))
		}
	}
	return warnings
}
