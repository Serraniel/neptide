// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Serraniel/neptide/internal/mcpserver"
	"github.com/Serraniel/neptide/internal/status"
	"github.com/Serraniel/neptide/internal/updater"
)

// mcpToken reads the token agents have to send: from a file or the
// environment, never a flag (it would show in the process list).
func mcpToken(file string) (string, error) {
	token := os.Getenv("NEPTIDE_MCP_TOKEN")
	if file != "" {
		raw, err := os.ReadFile(file) //nolint:gosec // the operator's own setting
		if err != nil {
			return "", fmt.Errorf("--mcp-token-file: %w", err)
		}
		token = strings.TrimSpace(string(raw))
	}
	if token == "" {
		return "", errors.New("--mcp-listen needs a token (--mcp-token-file or NEPTIDE_MCP_TOKEN)")
	}
	return token, mcpserver.CheckToken(token)
}

// startMCP serves MCP in the background until the returned function is called.
func startMCP(addr, token string, s *mcpserver.Server, log *slog.Logger) (func(), error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("mcp: %w", err)
	}
	// Answers may wait for a run: longer than the metrics server's.
	srv := &http.Server{Handler: s.Handler(token), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 2 * time.Minute}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("mcp server stopped", "err", err)
		}
	}()
	log.Info("mcp on " + ln.Addr().String() + "/mcp")
	return func() { _ = srv.Close() }, nil
}

// onRequest does a run an agent asked for. It returns when a window of an
// update it had to defer opens (zero if none was). Updates go into st; a check
// changes nothing that isn't there.
func onRequest(ctx context.Context, u *updater.Updater, s *mcpserver.Server, st *status.Store, id string, log *slog.Logger) time.Time {
	start := time.Now()
	r := s.Begin(id)
	log.Info("run on request", "kind", r.Kind, "target", r.Target)
	opts := u.Opts
	opts.Only = r.Target
	one := u.With(opts)
	if r.Kind == mcpserver.Update {
		one.Notify = u.Notify // people hear of it as of any update
	} else {
		one.Opts.ForceNotify = true
	}
	events, err := one.Run(ctx)
	s.End(id, events, err)
	if r.Kind == mcpserver.Update {
		st.Partial(start, one.Checks(), events)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Error("run on request failed", "err", err)
	}
	return one.NextWindow()
}
