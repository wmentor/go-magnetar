package acp

import (
	"sync"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// sessionRegistry is a per-connection registry of ACP session filesystem
// state (canonical cwd + FileGuard).
//
// Design rationale (protocol-owned registry instead of deriving guards from
// the backend): the protocol layer owns the cwd sandbox used by fs/*
// requests, while backends such as session.Manager own their own agent-side
// guards. Keeping the registry in the protocol layer avoids coupling the
// transport-agnostic protocol core to backend internals.
//
// Lifecycle: guards registered here are closed exactly once when the Serve
// call returns (via closeSessions), on explicit session removal (Close), or
// when a session ID is re-registered (set closes the previous guard). The
// concrete security.FileGuard.Close is a no-op, so sharing guards with a
// backend that also closes them on its own shutdown path is safe.
//
// sessionRegistry is safe for concurrent use.
type sessionRegistry struct {
	mu       sync.Mutex
	sessions map[string]*sessionState // sessionID -> session state
}

// newSessionRegistry creates an empty session registry.
func newSessionRegistry() *sessionRegistry {
	return &sessionRegistry{sessions: make(map[string]*sessionState)}
}

// get returns the state registered for sessionID, if any.
func (r *sessionRegistry) get(sessionID string) (*sessionState, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	st, ok := r.sessions[sessionID]

	return st, ok
}

// set registers st under sessionID. A previous registration under the same
// ID is replaced and its guard closed, so a backend reusing an ID never
// leaks the old handle.
func (r *sessionRegistry) set(sessionID string, st *sessionState) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if prev, ok := r.sessions[sessionID]; ok {
		_ = prev.guard.Close()
	}

	r.sessions[sessionID] = st
}

// guard returns the filesystem guard registered for sessionID.
func (r *sessionRegistry) guard(sessionID string) (plugin.FileGuard, bool) {
	st, ok := r.get(sessionID)
	if !ok {
		return nil, false
	}

	return st.guard, true
}

// Close removes the session registration and closes its guard exactly once.
// It is a no-op for unknown sessions.
func (r *sessionRegistry) Close(sessionID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if st, ok := r.sessions[sessionID]; ok {
		_ = st.guard.Close()
		delete(r.sessions, sessionID)
	}
}

// CloseAll closes every registered guard exactly once and empties the
// registry. Serve calls it when the connection ends.
func (r *sessionRegistry) CloseAll() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, st := range r.sessions {
		_ = st.guard.Close()
		delete(r.sessions, id)
	}
}
