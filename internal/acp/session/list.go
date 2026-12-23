package session

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/wmentor/go-magnetar/internal/acp"
)

// DefaultMaxSessions is the default unified retention limit: the most
// recently active sessions stay registered in memory and their history
// files stay on disk; older idle sessions are evicted and older history
// files pruned. Busy sessions are always exempt. Zero or negative disables
// both.
const DefaultMaxSessions = 30

// compile-time checks: Manager satisfies the optional ACP lister and
// deleter extensions.
var (
	_ acp.SessionLister  = (*Manager)(nil)
	_ acp.SessionDeleter = (*Manager)(nil)
)

// ListSessions returns the union of live and persisted sessions as plain
// acp.SessionInfo values. Live sessions (registered in the manager) carry
// their canonical cwd, last activity time and busy flag; persisted-only
// sessions (history files without a live session, e.g. evicted by the
// retention limit or left over from a previous process) carry the stored cwd and
// the stored updatedAt timestamp (file modification time as a fallback for
// legacy files), and are never busy.
//
// Persisted files that cannot be parsed are skipped: a corrupt history must
// not break the listing of healthy sessions. Legacy bare-array files have no
// stored cwd, so their Cwd is empty (the protocol layer skips such entries:
// the ACP SessionInfo shape requires a cwd). Managers without a persistence
// store list only live sessions.
func (m *Manager) ListSessions() ([]acp.SessionInfo, error) {
	// Snapshot live sessions under the map lock; per-session fields are read
	// through their own locks, never under m.mu (lock order).
	m.mu.Lock()

	live := make(map[string]*session, len(m.sessions))
	maps.Copy(live, m.sessions)
	m.mu.Unlock()

	infos := make(map[string]acp.SessionInfo, len(live))

	for id, s := range live {
		infos[id] = acp.SessionInfo{
			SessionID: id,
			Cwd:       s.cwd,
			Title:     s.currentTitle(),
			UpdatedAt: s.lastUsed().UTC().Format(time.RFC3339),
			Live:      true,
			Busy:      s.isBusy(),
			Persisted: m.hasPersistedFile(id),
		}
	}

	if m.store != nil {
		persisted, err := m.store.list()
		if err != nil {
			return nil, fmt.Errorf("acp/session: list persisted sessions: %w", err)
		}

		for _, p := range persisted {
			if info, ok := infos[p.sessionID]; ok {
				// Live session with a history file: mark it persisted and
				// prefer the stored cwd when the live one is empty.
				info.Persisted = true
				if info.Cwd == "" {
					info.Cwd = p.cwd
				}
				infos[p.sessionID] = info

				continue
			}

			infos[p.sessionID] = acp.SessionInfo{
				SessionID: p.sessionID,
				Cwd:       p.cwd,
				Title:     p.title,
				UpdatedAt: p.updatedAt.UTC().Format(time.RFC3339),
				Persisted: true,
			}
		}
	}

	result := make([]acp.SessionInfo, 0, len(infos))
	for _, info := range infos {
		result = append(result, info)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].SessionID < result[j].SessionID
	})

	return result, nil
}

// DeleteSession removes the session from history: the persisted file is
// deleted from disk and a live session is closed (removed from the manager,
// its FileGuard closed). Unknown or already-deleted IDs are an idempotent
// no-op, per the ACP session/delete contract. A live session with an
// in-flight or queued prompt is refused with ErrSessionBusy — cancel it
// first. The protocol layer drops its own guard registration separately.
func (m *Manager) DeleteSession(sessionID string) error {
	// Validate the ID as a canonical UUID: it becomes a filename, so
	// anything else (path separators, "..", empty) must be rejected.
	parsed, err := uuid.Parse(sessionID)
	if err != nil || parsed.String() != sessionID {
		return fmt.Errorf("acp/session: delete session %q: %w: %w", sessionID, ErrInvalidSessionID, acp.ErrInvalidSessionID)
	}

	// Close the live session first: a busy session must keep its file.
	// Busy failures additionally wrap the protocol-core sentinel so the
	// ACP layer maps them to invalid params without importing this package.
	if err := m.CloseSession(sessionID); err != nil {
		if errors.Is(err, ErrSessionBusy) {
			return fmt.Errorf("acp/session: delete session %q: %w: %w", sessionID, err, acp.ErrSessionBusy)
		}

		return fmt.Errorf("acp/session: delete session %q: %w", sessionID, err)
	}

	if m.store != nil {
		if err := m.store.remove(sessionID); err != nil {
			return err
		}
	}

	return nil
}

// hasPersistedFile reports whether a history file exists for the session ID.
// The ID is a manager-generated or validated canonical UUID, so it cannot
// escape the store directory.
func (m *Manager) hasPersistedFile(sessionID string) bool {
	if m.store == nil {
		return false
	}

	_, err := os.Stat(m.store.path(sessionID))

	return err == nil
}

// persistedInfo is the listing entry of one persisted history file.
// updatedAt is the stored activity timestamp, falling back to the file
// modification time for legacy payloads without the field. title is the
// stored session title (empty for legacy payloads).
type persistedInfo struct {
	sessionID string
	cwd       string
	title     string
	updatedAt time.Time
}

// list enumerates the persisted history files in the store directory. Only
// files named <canonical UUID>.json are considered; temp files and unrelated
// entries are ignored. Unreadable or corrupt payloads are skipped so one bad
// file never breaks the whole listing. A missing directory yields an empty
// list (nothing was ever saved).
func (st *store) list() ([]persistedInfo, error) {
	entries, err := os.ReadDir(st.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("acp/session: read sessions dir %q: %w", st.dir, err)
	}

	var result []persistedInfo

	for _, entry := range entries {
		info, ok := st.parseEntry(entry)
		if !ok {
			continue
		}

		result = append(result, info)
	}

	return result, nil
}

// parseEntry converts one directory entry into a persistedInfo. It returns
// false for directories, non-UUID names, unreadable or corrupt payloads.
func (st *store) parseEntry(entry os.DirEntry) (persistedInfo, bool) {
	if entry.IsDir() {
		return persistedInfo{}, false
	}

	name := entry.Name()
	if !strings.HasSuffix(name, ".json") {
		return persistedInfo{}, false
	}

	id := strings.TrimSuffix(name, ".json")

	parsed, perr := uuid.Parse(id)
	if perr != nil || parsed.String() != id {
		return persistedInfo{}, false
	}

	info, ierr := entry.Info()
	if ierr != nil {
		return persistedInfo{}, false
	}

	data, rerr := os.ReadFile(filepath.Join(st.dir, name))
	if rerr != nil {
		return persistedInfo{}, false
	}

	session, perr := parseSessionData(data)
	if perr != nil {
		return persistedInfo{}, false
	}

	updatedAt := info.ModTime()
	if session.updatedAt != "" {
		if ts, terr := time.Parse(time.RFC3339, session.updatedAt); terr == nil {
			updatedAt = ts
		}
	}

	return persistedInfo{
		sessionID: id,
		cwd:       session.cwd,
		title:     session.title,
		updatedAt: updatedAt,
	}, true
}

// prune deletes the oldest persisted history files beyond limit, keeping
// the most recently updated ones. Files belonging to live sessions (keep)
// are never deleted. Corrupt or non-UUID entries are left untouched.
// limit <= 0 disables pruning. Pruning is best-effort: removal errors are
// returned for logging but never corrupt state.
func (st *store) prune(limit int, keep map[string]bool) error {
	if limit <= 0 {
		return nil
	}

	infos, err := st.list()
	if err != nil {
		return err
	}

	// Most recently updated first; ties broken by ID for determinism.
	sort.Slice(infos, func(i, j int) bool {
		if !infos[i].updatedAt.Equal(infos[j].updatedAt) {
			return infos[i].updatedAt.After(infos[j].updatedAt)
		}

		return infos[i].sessionID < infos[j].sessionID
	})

	var firstErr error

	kept := 0

	for _, info := range infos {
		if keep[info.sessionID] {
			continue
		}

		kept++
		if kept <= limit {
			continue
		}

		if err := st.remove(info.sessionID); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}
