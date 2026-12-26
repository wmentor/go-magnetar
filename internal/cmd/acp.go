package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/acp/session"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/version"
)

// Compile-time check that the session manager satisfies the ACP backend contract.
var _ acp.SessionBackend = (*session.Manager)(nil)

// acpFlow launches the ACP (Agent Client Protocol) server using the given
// agent for all sessions. The only supported transport is stdio: JSON-RPC
// is served on os.Stdin/os.Stdout. The default printer is already silenced
// in Execute, so stdout carries only protocol JSON; all diagnostics go to
// stderr.
func acpFlow(state *plugin.State, agentName, configDir string) {
	// Install the ACP approval service: guarded commands and flow human_check
	// transitions ask the client via outgoing session/request_permission
	// requests instead of the terminal (the printer must never read stdin —
	// it carries the JSON-RPC protocol stream).
	askSvc := acp.NewAskService()
	state.AskService = askSvc

	if state.FlowStore != nil {
		if svcSetter, ok := state.FlowStore.(interface{ SetAskService(plugin.AskService) }); ok {
			svcSetter.SetAskService(askSvc)
		}
	}

	// Persistence is enabled under <config_dir>/acp-sessions/ so session/load
	// works end-to-end: histories are auto-saved after every prompt and
	// restored by Manager.LoadSession. Retention keeps the most recently
	// active acp.session.max_sessions sessions in memory and on disk
	// (default 30); busy sessions are always exempt.
	backend := session.NewManagerWithStore(state, agentName, configDir)
	backend.SetMaxSessions(acpSessionMaxSessions(state))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// On shutdown cancel in-flight prompts and close every session guard
	// exactly once. Persisted history files survive shutdown.
	defer backend.CloseAll()

	if err := acp.ServeWithBinder(ctx, os.Stdin, os.Stdout, backend, version.GetVersion(), askSvc); err != nil {
		fmt.Fprintf(os.Stderr, "ACP stdio server failed: %v\n", err)
		os.Exit(1)
	}
}

// acpSessionMaxSessions reads the unified session retention limit from
// acp.session.max_sessions (config default: 30). Zero or negative values
// disable both in-memory eviction and disk pruning.
func acpSessionMaxSessions(state *plugin.State) int {
	return state.Config.Int("acp.session.max_sessions")
}
