package session

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// CloseSession removes an idle session from the manager and closes its
// FileGuard exactly once. Unknown IDs are an idempotent no-op (nil error),
// so double CloseSession calls are safe. A session with an in-flight or
// queued prompt is refused with ErrSessionBusy — cancel it first or wait
// for the prompt to finish. The persisted history file (if any) is kept
// for LoadSession.
func (m *Manager) CloseSession(sessionID string) error {
	m.mu.Lock()

	s, ok := m.sessions[sessionID]
	if !ok {
		m.mu.Unlock()
		return nil
	}

	if s.isBusy() {
		m.mu.Unlock()
		return fmt.Errorf("acp/session: close session %q: %w", sessionID, ErrSessionBusy)
	}

	delete(m.sessions, sessionID)
	m.mu.Unlock()

	// Removal under m.mu guarantees this is the only closer; the guard
	// itself is closed without holding the map lock.
	s.closeGuard()

	return nil
}

// evictExcess enforces the in-memory retention limit: only the maxSessions
// most recently active sessions stay registered; older idle sessions are
// evicted (removed from the map, their FileGuard closed). Busy sessions
// (a prompt in flight or queued) are never evicted and do not count against
// the limit. maxSessions <= 0 disables eviction. Persisted history files
// are never touched here — disk retention is handled by store.prune.
//
// Removal happens under m.mu; guards are closed after the lock is released.
// Removal under the lock guarantees a single closer, and Prompt admits
// prompts under the same lock (marking them busy via the pending counter),
// so a prompt either starts before removal — making the session busy and
// exempt — or gets ErrUnknownSession after it.
func (m *Manager) evictExcess(maxSessions int) {
	if maxSessions <= 0 {
		return
	}

	m.mu.Lock()

	type entry struct {
		id       string
		s        *session
		lastUsed time.Time
	}

	var idle []entry

	busy := 0

	for id, s := range m.sessions {
		if s.isBusy() {
			busy++
			continue
		}

		idle = append(idle, entry{id: id, s: s, lastUsed: s.lastUsed()})
	}

	excess := len(m.sessions) - busy - maxSessions
	if excess <= 0 || len(idle) == 0 {
		m.mu.Unlock()
		return
	}

	// Least recently active first; ties broken by ID for determinism.
	sort.Slice(idle, func(i, j int) bool {
		if !idle[i].lastUsed.Equal(idle[j].lastUsed) {
			return idle[i].lastUsed.Before(idle[j].lastUsed)
		}

		return idle[i].id < idle[j].id
	})

	if excess > len(idle) {
		excess = len(idle)
	}

	evicted := make([]*session, 0, excess)

	for _, e := range idle[:excess] {
		delete(m.sessions, e.id)
		evicted = append(evicted, e.s)
	}
	m.mu.Unlock()

	// Close guards outside m.mu: removal under the lock already ensures
	// exactly one closer, and guard.Close may do real work.
	for _, s := range evicted {
		s.closeGuard()
	}
}

// CloseAll shuts the manager down: it cancels every in-flight prompt, waits
// for the prompts to unwind, then closes all session guards exactly once
// and empties the session map. Persisted history files are kept. CloseAll
// is idempotent.
//
// CloseAll does NOT gate new prompts or session creation: embedders must
// stop issuing Prompt/NewSession/LoadSession calls before (or concurrently
// with) shutdown. A prompt queued on a session closed by CloseAll fails
// with ErrUnknownSession once it acquires the prompt lock (Prompt
// re-validates registration), and sessions created after CloseAll stay
// registered until closed explicitly.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	sessions := make([]*session, 0, len(m.sessions))

	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()

	// Cancel in-flight prompts without holding m.mu (lock order: s.cancelMu
	// is independent and never acquired under m.mu by prompt paths).
	for _, s := range sessions {
		s.cancelInFlight()
	}

	// Wait for prompts to unwind. Acquiring s.mu is only safe here because
	// m.mu is NOT held (s.mu is never acquired under m.mu anywhere).
	// tryPromptLock is a no-op critical section: it returns once the prompt
	// (if any) has released s.mu.
	var wg sync.WaitGroup

	for _, s := range sessions {
		wg.Go(func() { s.tryPromptLock() })
	}

	wg.Wait()

	m.mu.Lock()
	closing := make([]*session, 0, len(m.sessions))

	for id, s := range m.sessions {
		delete(m.sessions, id)
		closing = append(closing, s)
	}
	m.mu.Unlock()

	for _, s := range closing {
		s.closeGuard()
	}
}

// tryPromptLock acquires and immediately releases the prompt lock, waiting
// for any in-flight prompt on this session to finish. Callers must NOT hold
// m.mu (lock order: s.mu is never acquired under m.mu).
func (s *session) tryPromptLock() {
	s.mu.Lock()
	defer s.mu.Unlock()
}

// isBusy reports whether a prompt is in flight or queued on the prompt
// lock. Prompt increments pending under m.mu before releasing it and
// decrements it only when the prompt returns; the cancel handle is stored
// under s.cancelMu right after the prompt acquires s.mu and cleared before
// it releases s.mu. A non-zero count therefore covers the whole window
// from map lookup to prompt completion, so CloseSession/evictExcess (which
// check isBusy under m.mu) can never close a session a prompt is about
// to run on.
func (s *session) isBusy() bool {
	s.cancelMu.Lock()
	defer s.cancelMu.Unlock()

	return s.pending > 0 || s.cancel != nil
}

// cancelInFlight cancels the running prompt, if any. It is a no-op for idle
// sessions and safe to call repeatedly.
func (s *session) cancelInFlight() {
	s.cancelMu.Lock()
	defer s.cancelMu.Unlock()

	if s.cancel != nil {
		s.cancel()
	}
}

// touch records session activity at now. Called on creation, registration
// (covers LoadSession) and prompt start/end.
func (s *session) touch(now time.Time) {
	s.activityMu.Lock()
	s.activity = now
	s.activityMu.Unlock()
}

// lastUsed returns the time of the last recorded session activity.
func (s *session) lastUsed() time.Time {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()

	return s.activity
}
