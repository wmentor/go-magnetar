package session

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/wmentor/go-magnetar/internal/acp"
)

// LoadSession restores a previously persisted session under the client-
// requested sessionID, rooted at cwd. The session ID must be a canonical
// UUID (it becomes a filename, so this also prevents path traversal) and
// must not collide with a live session.
//
// The persisted file is read from <config_dir>/acp-sessions/<sessionID>.json.
// Both the versioned envelope written by auto-save and bare message arrays
// produced by the /session.save chat command are accepted. When the file
// stores a cwd, the requested cwd (canonicalized via filepath.Abs and
// filepath.EvalSymlinks) must match it; legacy bare-array files bind to the
// requested cwd.
//
// The restored session behaves identically to a fresh one for Prompt and
// Cancel: it gets its own state clone and a FileGuard sandboxed to cwd.
//
// Note: an empty requested cwd combined with a legacy bare-array file (no
// stored cwd) yields an unsandboxed session, exactly like NewSession with an
// empty cwd. Callers that require sandboxing must pass a non-empty cwd.
func (m *Manager) LoadSession(_ context.Context, sessionID, cwd string) error {
	if m.state == nil {
		return ErrNilState
	}

	if m.store == nil {
		return ErrNoStore
	}

	// Strict ID validation: canonical UUID only. The ID becomes a filename,
	// so anything else (path separators, "..", empty) must be rejected.
	parsed, err := uuid.Parse(sessionID)
	if err != nil || parsed.String() != sessionID {
		return fmt.Errorf("acp/session: load session %q: %w", sessionID, ErrInvalidSessionID)
	}

	// Fast-path collision check for a friendly error before touching disk.
	// This is only an optimization: the authoritative, race-free check
	// happens atomically in registerSession below.
	m.mu.Lock()
	_, exists := m.sessions[sessionID]
	m.mu.Unlock()

	if exists {
		return mapLoadError(sessionID, fmt.Errorf("acp/session: load session %q: %w", sessionID, ErrSessionExists))
	}

	persisted, err := m.store.load(sessionID)
	if err != nil {
		return mapLoadError(sessionID, err)
	}

	canonicalCwd, err := canonicalizeCwd(cwd)
	if err != nil {
		return err
	}

	if persisted.cwd != "" {
		storedCanonical, cerr := canonicalizeCwd(persisted.cwd)
		if cerr != nil {
			return cerr
		}
		if storedCanonical != canonicalCwd {
			return fmt.Errorf("acp/session: load session %q: requested cwd %q, stored cwd %q: %w",
				sessionID, canonicalCwd, storedCanonical, ErrSessionCwdMismatch)
		}
	}

	s, err := m.buildSession(canonicalCwd)
	if err != nil {
		return err
	}

	// Restore the history and title before registration: the session is not
	// yet visible to Prompt/Cancel, so no per-session lock is needed and no
	// prompt can observe a partially restored state. The stored title is
	// restored as the auto title (immutable, so the next save never
	// re-derives it); legacy files without one start untitled and derive
	// the title on their first save.
	s.agent.SetMessages(persisted.messages)
	s.autoTitle = persisted.title

	// Check-and-register is atomic under m.mu: concurrent LoadSession calls
	// with the same ID cannot both succeed. On collision the freshly built
	// guard is closed to avoid leaks.
	if err := m.registerSession(sessionID, s); err != nil {
		s.closeGuard()
		return mapLoadError(sessionID, err)
	}

	// Enforce the in-memory retention limit; the freshly loaded session is
	// the most recently active one, so only older idle sessions evict.
	m.evictExcess(m.maxSessions)

	return nil
}

// mapLoadError annotates persistence lookup failures with the plain-typed
// sentinels of the ACP protocol core so the protocol layer can map them to
// JSON-RPC error codes without importing this package: a missing persisted
// file additionally wraps acp.ErrUnknownSession, a live-session collision
// additionally wraps acp.ErrSessionBusy. The package-local sentinels stay in
// the chain. All other errors are returned unchanged.
func mapLoadError(sessionID string, err error) error {
	switch {
	case errors.Is(err, ErrSessionNotFound) || errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("acp/session: load session %q: %w: %w", sessionID, err, acp.ErrUnknownSession)
	case errors.Is(err, ErrSessionExists):
		return fmt.Errorf("acp/session: load session %q: %w: %w", sessionID, err, acp.ErrSessionBusy)
	default:
		return err
	}
}

// canonicalizeCwd resolves cwd to an absolute, symlink-free path, mirroring
// the cwd handling of the ACP protocol layer (handleSessionNew). An empty
// cwd stays empty (no sandbox, same as NewSession).
func canonicalizeCwd(cwd string) (string, error) {
	if cwd == "" {
		return "", nil
	}

	abs, err := filepath.Abs(cwd)
	if err != nil {
		return "", fmt.Errorf("acp/session: resolve cwd %q: %w", cwd, err)
	}

	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("acp/session: resolve cwd symlinks %q: %w", abs, err)
	}

	return resolved, nil
}
