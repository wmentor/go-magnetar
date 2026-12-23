package acp

import (
	"context"
	"sync"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// sessionIDKey is the context key carrying the ACP session ID of the running
// prompt. The session manager injects it before invoking the agent so that
// tools can bind permission requests to the correct session.
type sessionIDKey struct{}

// WithSessionID returns a context carrying the given ACP session ID.
func WithSessionID(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, sessionIDKey{}, sessionID)
}

// sessionIDFrom extracts the ACP session ID from the context, if present.
func sessionIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(sessionIDKey{}).(string)

	return id
}

// AskService implements plugin.AskService by sending outgoing
// "session/request_permission" requests to the ACP client. The permission
// channel is bound by Serve via BindPermissions; when no connection is bound
// (or the context carries no session ID), Ask denies (fail-closed).
type AskService struct {
	mu sync.RWMutex
	fn PermissionFunc
}

// compile-time checks.
var (
	_ plugin.AskService = (*AskService)(nil)
	_ PermissionBinder  = (*AskService)(nil)
)

// NewAskService creates an unbound ACP AskService. Serve binds it to a live
// connection via BindPermissions.
func NewAskService() *AskService {
	return &AskService{}
}

// BindPermissions installs (or clears, when fn is nil) the permission channel
// of the active connection.
func (s *AskService) BindPermissions(fn PermissionFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.fn = fn
}

// Ask requests approval for the action described by message from the ACP
// client on behalf of the session carried by ctx. Returns false when no
// connection is bound, the session ID is missing, or the client rejects.
func (s *AskService) Ask(ctx context.Context, message string) bool {
	sessionID := sessionIDFrom(ctx)
	if sessionID == "" {
		return false
	}

	s.mu.RLock()
	fn := s.fn
	s.mu.RUnlock()

	if fn == nil {
		return false
	}

	return fn(ctx, sessionID, message)
}
