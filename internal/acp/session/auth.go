package session

import (
	"context"
	"fmt"
	"strings"

	"github.com/wmentor/go-magnetar/internal/acp"
)

// Compile-time check that the manager satisfies the optional ACP auth
// extension.
var _ acp.AuthProvider = (*Manager)(nil)

// placeholderAPIKeys are the template placeholder values that mean "the
// API key has not been configured yet".
var placeholderAPIKeys = map[string]bool{
	"":             true,
	"YOUR_API_KEY": true,
}

// AuthMethods returns the terminal authentication method pointing at the
// agent's interactive configuration wizard (--setup). The client launches
// the same agent binary with these args in an interactive terminal; the
// wizard configures the LLM API key and exits with status 0 on success,
// after which the client reconnects and re-initializes the ACP connection
// (per the ACP terminal auth flow).
func (m *Manager) AuthMethods() []acp.TerminalAuthDescriptor {
	return []acp.TerminalAuthDescriptor{acp.NewTerminalSetupDescriptor()}
}

// AuthRequired reports whether the active profile has no usable LLM API
// key configured. Values referencing environment variables ($env:VAR) or
// files ($file:path) are resolved by the standard config resolution before
// the check, so keys supplied via the environment count as configured.
//
// The config is loaded once at process startup. In stdio mode the client
// re-launches the agent after the terminal setup flow, so the fresh
// process picks up the wizard's changes; long-running HTTP deployments
// need a restart after setup (documented limitation).
func (m *Manager) AuthRequired() bool {
	if m.state == nil || m.state.Config == nil {
		return true
	}

	key := strings.TrimSpace(m.state.Config.ProfileParamString("llm.api_key"))

	return placeholderAPIKeys[key]
}

// Authenticate validates the authenticate methodId. go-magnetar supports
// terminal authentication only: it is an out-of-band flow (the client runs
// the --setup wizard in a terminal), so conforming clients never call
// authenticate with the terminal method. Any methodId is rejected with
// acp.ErrInvalidAuthMethod, telling the client to use the terminal flow
// instead.
func (m *Manager) Authenticate(_ context.Context, methodID string) error {
	return fmt.Errorf("%w: %q (use the terminal setup flow: run the agent with --setup)",
		acp.ErrInvalidAuthMethod, methodID)
}
