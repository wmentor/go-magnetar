package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/acp/session"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/version"
)

// Compile-time check that the session manager satisfies the ACP backend contract.
var _ acp.SessionBackend = (*session.Manager)(nil)

// acpFlow launches the ACP (Agent Client Protocol) server using the given
// agent for all sessions. It mirrors mcpFlow: mode is read from acp.mode
// ("stdio" | "http"), stdio serves JSON-RPC on os.Stdin/os.Stdout, http
// serves newline-delimited JSON-RPC over POST requests on acp.server.*.
// The default printer is already silenced in Execute, so stdout carries
// only protocol JSON; all diagnostics go to stderr.
func acpFlow(state *plugin.State, agentName, configDir string) {
	// Install the ACP approval service: guarded commands ask the client via
	// outgoing session/request_permission requests instead of the terminal.
	askSvc := acp.NewAskService()
	state.AskService = askSvc

	// Persistence is enabled under <config_dir>/acp-sessions/ so session/load
	// works end-to-end: histories are auto-saved after every prompt and
	// restored by Manager.LoadSession. Retention keeps the most recently
	// active acp.session.max_sessions sessions in memory and on disk
	// (default 30); busy sessions are always exempt.
	backend := session.NewManagerWithStore(state, agentName, configDir)
	backend.SetMaxSessions(acpSessionMaxSessions(state))

	mode := validateACPMode(state.Config.String("acp.mode"))
	if mode == "" {
		fmt.Fprintln(os.Stderr, "invalid value of acp.mode")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// On shutdown cancel in-flight prompts and close every session guard
	// exactly once. Persisted history files survive shutdown.
	defer backend.CloseAll()

	if mode == "stdio" {
		if err := acp.ServeWithBinder(ctx, os.Stdin, os.Stdout, backend, version.GetVersion(), askSvc); err != nil {
			fmt.Fprintf(os.Stderr, "ACP stdio server failed: %v\n", err)
			os.Exit(1)
		}

		return
	}

	// One process-scoped session registry shared by every POST: session IDs
	// (and their cwd file guards) created in one request stay valid in later
	// requests. Guards are closed exactly once, on server shutdown below —
	// never at the end of an individual POST.
	registry := acp.NewSessionRegistry()
	defer registry.CloseAll()

	mux := http.NewServeMux()
	mux.Handle(acpEndpoint(state), newACPHTTPHandler(ctx, backend, version.GetVersion(), askSvc, registry))

	listen := acpListenAddr(state)

	srv := &http.Server{
		Addr:              listen,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_ = srv.Shutdown(shutdownCtx)
	}()

	var err error

	if state.Config.Bool("acp.server.tls") {
		err = srv.ListenAndServeTLS(state.Config.String("acp.server.cert"), state.Config.String("acp.server.key"))
	} else {
		err = srv.ListenAndServe()
	}

	if err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "ACP HTTP server failed to start on %s: %v\n", listen, err)
		os.Exit(1)
	}
}

// validateACPMode normalizes the acp.mode value: an empty value defaults to
// "stdio"; any value other than "stdio" or "http" returns "" (invalid).
func validateACPMode(mode string) string {
	switch mode {
	case "":
		return "stdio"
	case "stdio", "http":
		return mode
	default:
		return ""
	}
}

// acpSessionMaxSessions reads the unified session retention limit from
// acp.session.max_sessions (config default: 30). Zero or negative values
// disable both in-memory eviction and disk pruning.
func acpSessionMaxSessions(state *plugin.State) int {
	return state.Config.Int("acp.session.max_sessions")
}

// acpListenAddr builds the HTTP listen address from acp.server.host and
// acp.server.port.
func acpListenAddr(state *plugin.State) string {
	return fmt.Sprintf("%s:%d", state.Config.String("acp.server.host"), state.Config.Int("acp.server.port"))
}

// acpEndpoint returns the HTTP endpoint path, defaulting to "/acp".
func acpEndpoint(state *plugin.State) string {
	endpoint := state.Config.String("acp.server.endpoint")
	if endpoint == "" {
		return "/acp"
	}

	return endpoint
}

// newACPHTTPHandler builds the HTTP transport for the ACP server. Each POST
// request body is a stream of newline-delimited JSON-RPC messages; acp.Serve
// runs with the request body as input and a flushing writer over the
// http.ResponseWriter as output. The response is application/x-ndjson.
//
// The backend and the session registry are shared across requests, so
// session IDs created via session/new remain valid in subsequent POSTs:
// session/prompt and fs/* requests resolve the session cwd guard from the
// shared registry. Session guards are owned by the registry and closed on
// process shutdown, not at the end of a POST. WebSocket upgrades are not
// supported: HTTP mode is request/response ndjson only.
//
// Limitation: outgoing permission requests are bound per Serve call, so in
// HTTP mode a permission request and the client's response must travel within
// the same POST stream. Clients that answer on a separate POST will not be
// correlated; the request then fails closed when the stream ends.
func newACPHTTPHandler(ctx context.Context, backend acp.SessionBackend, ver string,
	binder acp.PermissionBinder, registry *acp.SessionRegistry,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)

		out := &flushWriter{w: w}

		reqCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		if err := acp.ServeWithRegistry(reqCtx, r.Body, out, backend, ver, binder, registry); err != nil && ctx.Err() == nil {
			// The response stream is already committed; report failures on
			// stderr only so the protocol stream stays clean.
			fmt.Fprintf(os.Stderr, "ACP HTTP request failed: %v\n", err)
		}
	})
}

// flushWriter serializes writes to the underlying http.ResponseWriter and
// flushes after every write so streaming notifications reach the client
// without buffering. acp.Serve may write from multiple goroutines.
type flushWriter struct {
	mu sync.Mutex
	w  http.ResponseWriter
}

func (f *flushWriter) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	n, err := f.w.Write(p)
	if err != nil {
		return n, fmt.Errorf("acp: write http response: %w", err)
	}

	if fl, ok := f.w.(http.Flusher); ok {
		fl.Flush()
	}

	return n, nil
}

// ensure flushWriter implements io.Writer.
var _ io.Writer = (*flushWriter)(nil)
