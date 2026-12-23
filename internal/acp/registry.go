package acp

import (
	"context"
	"io"
	"sync"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// SessionRegistry is a process-scoped registry of ACP session filesystem
// state (canonical cwd + FileGuard), shared across multiple Serve calls.
//
// Design rationale (shared registry instead of deriving guards from the
// backend): the protocol layer owns the cwd sandbox used by fs/* requests,
// while backends such as session.Manager own their own agent-side guards.
// Keeping the protocol registry explicit avoids coupling the transport-
// agnostic protocol core to backend internals and keeps Serve/ServeWithBinder
// semantics unchanged. In HTTP mode every POST runs a fresh Serve call, so a
// per-connection registry would lose all sessions between POSTs; a shared
// registry keeps session IDs (and their guards) valid across POSTs.
//
// Lifecycle: guards registered here are NOT closed when an individual Serve
// call returns. The registry owner closes them exactly once via CloseAll on
// process shutdown (or via Close on explicit session removal). The concrete
// security.FileGuard.Close is a no-op, so sharing guards with a backend that
// also closes them on its own shutdown path is safe.
//
// SessionRegistry is safe for concurrent use.
type SessionRegistry struct {
	mu       sync.Mutex
	sessions map[string]*sessionState // sessionID -> session state
}

// NewSessionRegistry creates an empty shared session registry.
func NewSessionRegistry() *SessionRegistry {
	return &SessionRegistry{sessions: make(map[string]*sessionState)}
}

// get returns the state registered for sessionID, if any.
func (r *SessionRegistry) get(sessionID string) (*sessionState, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	st, ok := r.sessions[sessionID]

	return st, ok
}

// set registers st under sessionID. A previous registration under the same
// ID is replaced and its guard closed, so a backend reusing an ID never
// leaks the old handle.
func (r *SessionRegistry) set(sessionID string, st *sessionState) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if prev, ok := r.sessions[sessionID]; ok {
		_ = prev.guard.Close()
	}

	r.sessions[sessionID] = st
}

// guard returns the filesystem guard registered for sessionID.
func (r *SessionRegistry) guard(sessionID string) (plugin.FileGuard, bool) {
	st, ok := r.get(sessionID)
	if !ok {
		return nil, false
	}

	return st.guard, true
}

// Close removes the session registration and closes its guard exactly once.
// It is a no-op for unknown sessions.
func (r *SessionRegistry) Close(sessionID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if st, ok := r.sessions[sessionID]; ok {
		_ = st.guard.Close()
		delete(r.sessions, sessionID)
	}
}

// CloseAll closes every registered guard exactly once and empties the
// registry. The registry owner calls it on process shutdown; individual
// Serve calls sharing the registry must never call it.
func (r *SessionRegistry) CloseAll() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, st := range r.sessions {
		_ = st.guard.Close()
		delete(r.sessions, id)
	}
}

// ServeWithRegistry is ServeWithBinder with a shared, process-scoped session
// registry. Sessions created via session/new (or session/load) are registered
// in reg instead of a per-connection map, so session IDs remain valid across
// Serve calls — the requirement for HTTP mode, where every POST runs a fresh
// Serve. Guards are NOT closed when this call returns; the registry owner is
// responsible for closing them via reg.CloseAll on shutdown.
//
// A nil reg falls back to the per-connection behavior of ServeWithBinder:
// guards live only for the duration of the call and are closed on return
// (stdio semantics).
func ServeWithRegistry(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend,
	version string, binder PermissionBinder, reg *SessionRegistry,
) error {
	return serve(ctx, in, out, backend, version, binder, reg)
}
