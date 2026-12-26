// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/Serraniel/neptide/internal/metrics"
	"github.com/Serraniel/neptide/internal/status"
)

// cmdStatus prints the state the running neptide keeps in its status file.
// In a container: docker exec <neptide> /neptide status.
func cmdStatus(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("neptide status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("status-file", env("STATUS_FILE", ""), "the running neptide's --status-file")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return errors.New("no status is kept: start neptide with --status-file (NEPTIDE_STATUS_FILE)")
	}
	rep, err := status.Read(*file)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s does not exist: neptide has not finished a cycle yet, or cannot write there (its log says so)", *file)
	}
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	return rep.Print(stdout, time.Now())
}

// endpoints are /metrics, /healthz and /status.
func endpoints(m *metrics.Metrics, st *status.Store) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", m.Handler())
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(st.Report())
	})
	return mux
}
