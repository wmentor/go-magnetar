package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// AuthMethodIDTerminalSetup is the methodId of the terminal authentication
// method advertised by backends that support terminal auth: the client
// re-launches the agent binary with the descriptor args (["--setup"]) in an
// interactive terminal, the user completes the setup wizard, and the client
// reconnects afterwards.
const AuthMethodIDTerminalSetup = "terminal-setup"

// TerminalAuthDescriptor describes a terminal authentication method per the
// ACP authentication RFD (https://agentclientprotocol.com/rfds/auth-methods).
// The client launches the SAME configured agent program with Args appended
// and Env applied on top of the base launch environment. The descriptor
// never carries a command: the client owns the launch configuration.
type TerminalAuthDescriptor struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Type        string            `json:"type"` // always "terminal"
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
}

// NewTerminalSetupDescriptor builds the standard terminal auth descriptor
// pointing at the agent's interactive configuration wizard (--setup).
func NewTerminalSetupDescriptor() TerminalAuthDescriptor {
	return TerminalAuthDescriptor{
		ID:          AuthMethodIDTerminalSetup,
		Name:        "Run setup in terminal",
		Description: "Interactive terminal setup wizard (go-magnetar --setup)",
		Type:        "terminal",
		Args:        []string{"--setup"},
	}
}

// AuthProvider is an optional SessionBackend extension, following the
// SessionLoader/SessionLister pattern. When the backend implements it, the
// server advertises terminal authentication in initialize (only when the
// client declared clientCapabilities.auth.terminal) and gates session
// creation on AuthRequired: while authentication is required, session/new
// and session/load fail with the ACP AUTH_REQUIRED error (-32000) whose
// data carries the available auth methods.
//
// Contract for implementers (e.g. session.Manager):
//   - AuthMethods returns the supported authentication methods. An empty
//     slice means the backend does not participate in authentication.
//   - AuthRequired reports whether authentication is currently required.
//     It must be safe concurrently with prompts and re-evaluate the live
//     configuration, so a completed terminal setup is picked up without
//     restarting the agent process.
//   - Authenticate validates the methodId and performs (or acknowledges)
//     the in-band authentication. Terminal methods are out-of-band and
//     must never be passed to authenticate by conforming clients; the
//     implementation rejects them with ErrInvalidAuthMethod.
type AuthProvider interface {
	AuthMethods() []TerminalAuthDescriptor
	AuthRequired() bool
	Authenticate(ctx context.Context, methodID string) error
}

// ErrInvalidAuthMethod is returned when authenticate receives an unknown
// methodId or a terminal method (terminal auth is out-of-band: the client
// must launch the setup process instead of calling authenticate).
var ErrInvalidAuthMethod = errors.New("acp: invalid authentication method")

// clientCapabilities are the capabilities declared by the client in the
// initialize request. Only the auth section is inspected; per the ACP auth
// RFD, auth belongs at the top level of clientCapabilities, NOT inside fs.
type clientCapabilities struct {
	Auth clientAuthCapabilities `json:"auth"`
}

// clientAuthCapabilities declares which authentication mechanisms the
// client supports. Terminal auth requires the client to be able to launch
// the configured agent program in an interactive terminal.
type clientAuthCapabilities struct {
	Terminal bool `json:"terminal"`
}

// authenticateParams are the params of the "authenticate" request.
type authenticateParams struct {
	MethodID string `json:"methodId"`
}

// authRequiredError builds the ACP AUTH_REQUIRED JSON-RPC error. Data
// carries the available authentication methods so the client can offer the
// auth flow to the user (per the ACP registry authentication requirements).
func authRequiredError(methods []TerminalAuthDescriptor) *rpcError {
	if methods == nil {
		methods = []TerminalAuthDescriptor{}
	}

	return &rpcError{
		Code:    codeAuthRequired,
		Message: ErrAuthRequired.Error(),
		Data:    map[string]any{"authMethods": methods},
	}
}

// authProvider returns the backend's AuthProvider extension, if any.
func (s *server) authProvider() (AuthProvider, bool) {
	ap, ok := s.backend.(AuthProvider)

	return ap, ok
}

// advertisedAuthMethods returns the auth methods to advertise in the
// initialize response. Terminal methods are advertised only when the
// client declared clientCapabilities.auth.terminal, per the ACP auth RFD.
func (s *server) advertisedAuthMethods() []any {
	ap, ok := s.authProvider()
	if !ok || !s.clientTerminalAuth {
		return []any{}
	}

	methods := ap.AuthMethods()
	result := make([]any, 0, len(methods))

	for _, m := range methods {
		result = append(result, m)
	}

	return result
}

// checkAuth gates session creation on the backend's authentication state.
// It returns an AUTH_REQUIRED error while the backend reports that
// authentication is required, nil otherwise. Backends without the
// AuthProvider extension never require authentication.
func (s *server) checkAuth() *rpcError {
	ap, ok := s.authProvider()
	if !ok || !ap.AuthRequired() {
		return nil
	}

	return authRequiredError(ap.AuthMethods())
}

// handleAuthenticate implements the ACP authenticate method. Backends
// without the AuthProvider extension keep the historical no-op behavior
// (authentication always succeeds). AuthProvider backends validate the
// methodId: terminal methods are out-of-band and rejected with
// ErrInvalidAuthMethod — the client must run the terminal setup process
// instead.
func (s *server) handleAuthenticate(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	ap, ok := s.authProvider()
	if !ok {
		return struct{}{}, nil
	}

	var params authenticateParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, invalidParams(err)
		}
	}

	if err := ap.Authenticate(ctx, params.MethodID); err != nil {
		if errors.Is(err, ErrInvalidAuthMethod) {
			return nil, invalidParams(err)
		}

		return nil, internalError(fmt.Errorf("authenticate failed: %w", err))
	}

	return struct{}{}, nil
}
