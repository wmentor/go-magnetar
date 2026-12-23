package session

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/wmentor/go-magnetar/internal/security"
)

// newTrackingSession creates a session with an empty cwd and replaces its
// guard with a close-tracking wrapper, so tests can assert close-exactly-once.
// With an empty cwd buildSession keeps the cloned state Root (nil in the
// fake test state), so the tracking guard is the only guard of the session.
func newTrackingSession(t *testing.T, m *Manager) (string, *closeTrackingGuard) {
	t.Helper()

	id, err := m.NewSession(t.Context(), "")
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	inner, err := security.NewFileGuard(t.TempDir(), sessionGuardConfig{})
	if err != nil {
		t.Fatalf("NewFileGuard error: %v", err)
	}

	tracking := &closeTrackingGuard{FileGuard: inner}

	m.mu.Lock()
	m.sessions[id].guard = tracking
	m.mu.Unlock()

	return id, tracking
}

// startBlockingPrompt launches a Prompt whose fake LLM call blocks until the
// prompt context is cancelled. It returns after the prompt is in flight and
// a channel delivering the Prompt result.
func startBlockingPrompt(t *testing.T, m *Manager, client *fakeClient, id string) <-chan string {
	t.Helper()

	started := make(chan struct{})

	client.mu.Lock()
	client.resp = func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	client.mu.Unlock()

	done := make(chan string, 1)

	go func() {
		reason, _ := m.Prompt(context.Background(), id, "hello", nil)
		done <- reason
	}()

	<-started

	return done
}

func TestCloseSession(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		setup      string // "idle", "unknown", "busy", "double"
		wantErr    error
		wantClosed int
	}{
		{name: "idle session closed", setup: "idle", wantClosed: 1},
		{name: "unknown session is idempotent no-op", setup: "unknown"},
		{name: "busy session refused", setup: "busy", wantErr: ErrSessionBusy},
		{name: "double close is idempotent", setup: "double", wantClosed: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, client := newTestManager(t)

			var id string
			var tracking *closeTrackingGuard
			var done <-chan string

			switch tt.setup {
			case "unknown":
				id = uuid.NewString()
			default:
				id, tracking = newTrackingSession(t, m)
			}

			if tt.setup == "busy" {
				done = startBlockingPrompt(t, m, client, id)
			}

			err := m.CloseSession(id)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("CloseSession error = %v, want %v", err, tt.wantErr)
			}

			if tt.setup == "double" {
				if err := m.CloseSession(id); err != nil {
					t.Fatalf("second CloseSession error = %v, want nil", err)
				}
			}

			if tt.setup == "busy" {
				// The refused close must leave the session registered and
				// the prompt running; cancelling it keeps the session usable.
				m.Cancel(id)
				if reason := <-done; reason != StopCancelled {
					t.Fatalf("Prompt reason after refused close = %q, want %q", reason, StopCancelled)
				}
			}

			if tracking != nil {
				if got := tracking.closeCount(); got != tt.wantClosed {
					t.Errorf("guard Close calls = %d, want %d", got, tt.wantClosed)
				}
			}

			if tt.setup == "idle" || tt.setup == "double" {
				// Prompt after CloseSession must report an unknown session.
				if _, perr := m.Prompt(t.Context(), id, "again", nil); !errors.Is(perr, ErrUnknownSession) {
					t.Errorf("Prompt after CloseSession error = %v, want ErrUnknownSession", perr)
				}
			}
		})
	}
}

func TestCloseSessionKeepsPersistedFile(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	cwd := t.TempDir()

	id, err := m.NewSession(t.Context(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	if reason, perr := m.Prompt(t.Context(), id, "hello", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	if err := m.CloseSession(id); err != nil {
		t.Fatalf("CloseSession error: %v", err)
	}

	// The persisted history file must survive the close...
	if _, serr := os.Stat(sessionFilePath(dir, id)); serr != nil {
		t.Fatalf("persisted file removed by CloseSession: %v", serr)
	}

	// ...and the session must be loadable again under the same ID and cwd.
	if lerr := m.LoadSession(t.Context(), id, cwd); lerr != nil {
		t.Fatalf("LoadSession after CloseSession error: %v", lerr)
	}
}

func TestEvictExcess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		max         int
		busy        bool
		wantEvicted bool
	}{
		{name: "oldest idle beyond limit evicted", max: 1, wantEvicted: true},
		{name: "within limit kept", max: 2},
		{name: "busy session exempt", max: 1, busy: true},
		{name: "zero disables eviction", max: 0},
		{name: "negative disables eviction", max: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, client := newTestManager(t)
			oldID, oldGuard := newTrackingSession(t, m)

			var done <-chan string
			if tt.busy {
				done = startBlockingPrompt(t, m, client, oldID)
			} else {
				// Age the first session so it is the least recently active.
				m.mu.Lock()
				m.sessions[oldID].touch(time.Now().Add(-time.Hour))
				m.mu.Unlock()
			}

			// Register a second, more recently active session.
			newID, _ := newTrackingSession(t, m)

			m.evictExcess(tt.max)

			m.mu.Lock()
			_, oldRegistered := m.sessions[oldID]
			_, newRegistered := m.sessions[newID]
			m.mu.Unlock()

			if oldRegistered == tt.wantEvicted {
				t.Errorf("old session registered = %v, want %v", oldRegistered, !tt.wantEvicted)
			}
			if !newRegistered {
				t.Error("most recently active session evicted")
			}

			wantClosed := 0
			if tt.wantEvicted {
				wantClosed = 1
			}

			if got := oldGuard.closeCount(); got != wantClosed {
				t.Errorf("guard Close calls = %d, want %d", got, wantClosed)
			}

			if tt.busy {
				m.Cancel(oldID)
				if reason := <-done; reason != StopCancelled {
					t.Errorf("Prompt reason = %q, want %q", reason, StopCancelled)
				}
			}
		})
	}
}

func TestEvictExcessOnRegistration(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)
	m.SetMaxSessions(2)

	ids := make([]string, 0, 3)
	base := time.Now()

	for i := range 3 {
		id, err := m.NewSession(t.Context(), "")
		if err != nil {
			t.Fatalf("NewSession error: %v", err)
		}
		ids = append(ids, id)

		// Assign strictly increasing activity timestamps BEFORE the next
		// registration, so eviction always targets the oldest session
		// regardless of clock granularity. The freshly created session is
		// the newest, so it is still registered here.
		m.mu.Lock()
		if s, ok := m.sessions[id]; ok {
			s.touch(base.Add(time.Duration(i) * time.Second))
		}
		m.mu.Unlock()
	}

	m.mu.Lock()
	_, firstRegistered := m.sessions[ids[0]]
	count := len(m.sessions)
	m.mu.Unlock()

	if firstRegistered {
		t.Error("oldest session not evicted on registration")
	}
	if count != 2 {
		t.Errorf("registered sessions = %d, want 2", count)
	}
}

func TestEvictExcessKeepsPersistedFile(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	cwd := t.TempDir()

	id, err := m.NewSession(t.Context(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	if reason, perr := m.Prompt(t.Context(), id, "hello", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	m.mu.Lock()
	m.sessions[id].touch(time.Now().Add(-time.Hour))
	m.mu.Unlock()

	if _, err := m.NewSession(t.Context(), cwd); err != nil {
		t.Fatalf("second NewSession error: %v", err)
	}

	m.evictExcess(1)

	if _, serr := os.Stat(sessionFilePath(dir, id)); serr != nil {
		t.Fatalf("persisted file removed by eviction: %v", serr)
	}

	if lerr := m.LoadSession(t.Context(), id, cwd); lerr != nil {
		t.Fatalf("LoadSession after eviction error: %v", lerr)
	}

	// Loaded sessions must also be evictable (activity tracked on load).
	m.mu.Lock()
	m.sessions[id].touch(time.Now().Add(-time.Hour))
	m.mu.Unlock()

	m.evictExcess(1)

	m.mu.Lock()
	_, registered := m.sessions[id]
	m.mu.Unlock()

	if registered {
		t.Error("loaded session not evicted by evictExcess")
	}
}

func TestCloseAllWithInFlightPrompt(t *testing.T) {
	t.Parallel()

	m, client := newTestManager(t)
	busyID, busyGuard := newTrackingSession(t, m)
	idleID, idleGuard := newTrackingSession(t, m)

	done := startBlockingPrompt(t, m, client, busyID)

	closed := make(chan struct{})
	go func() {
		m.CloseAll()
		close(closed)
	}()

	// CloseAll must cancel the in-flight prompt and return.
	select {
	case reason := <-done:
		if reason != StopCancelled {
			t.Errorf("Prompt reason after CloseAll = %q, want %q", reason, StopCancelled)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("CloseAll did not cancel the in-flight prompt")
	}

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("CloseAll did not return")
	}

	for name, guard := range map[string]*closeTrackingGuard{busyID: busyGuard, idleID: idleGuard} {
		if got := guard.closeCount(); got != 1 {
			t.Errorf("guard %s Close calls = %d, want 1", name, got)
		}
	}

	m.mu.Lock()
	remaining := len(m.sessions)
	m.mu.Unlock()

	if remaining != 0 {
		t.Errorf("sessions remaining after CloseAll = %d, want 0", remaining)
	}

	// CloseAll is idempotent.
	m.CloseAll()
}

func TestConcurrentCloseSessionAndPrompt(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)
	id, _ := newTrackingSession(t, m)

	var wg sync.WaitGroup

	// Race Prompt, CloseSession, Cancel and eviction against each other.
	// Every outcome must be one of the documented results; the point of
	// the test is race-freedom and absence of deadlocks (go test -race).
	for range 4 {
		wg.Go(func() {
			for range 20 {
				_, err := m.Prompt(context.Background(), id, "hello", nil)
				if err != nil && !errors.Is(err, ErrUnknownSession) {
					t.Errorf("Prompt error = %v, want nil or ErrUnknownSession", err)
					return
				}
			}
		})

		wg.Go(func() {
			for range 20 {
				if err := m.CloseSession(id); err != nil && !errors.Is(err, ErrSessionBusy) {
					t.Errorf("CloseSession error = %v, want nil or ErrSessionBusy", err)
					return
				}
			}
		})

		wg.Go(func() {
			for range 20 {
				m.Cancel(id)
			}
		})

		wg.Go(func() {
			for range 20 {
				m.evictExcess(1)
			}
		})
	}

	wg.Wait()
	m.CloseAll()
}

// TestCloseSessionRefusesQueuedPrompt verifies that a prompt admitted under
// m.mu but still queued on the session prompt lock counts as busy: neither
// CloseSession nor retention eviction may close the session in that window.
func TestCloseSessionRefusesQueuedPrompt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		close func(m *Manager, id string) error
	}{
		{
			name: "CloseSession",
			close: func(m *Manager, id string) error {
				return m.CloseSession(id)
			},
		},
		{
			name: "evictExcess",
			close: func(m *Manager, id string) error {
				m.mu.Lock()
				m.sessions[id].touch(time.Now().Add(-time.Hour))
				m.mu.Unlock()

				m.evictExcess(1)

				m.mu.Lock()
				_, registered := m.sessions[id]
				m.mu.Unlock()

				if !registered {
					return errors.New("queued-prompt session evicted by evictExcess")
				}
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, client := newTestManager(t)
			id, _ := newTrackingSession(t, m)

			firstDone := startBlockingPrompt(t, m, client, id)

			// Queue a second prompt: it is admitted under m.mu (pending++)
			// and then blocks on the session prompt lock.
			m.mu.Lock()
			s := m.sessions[id]
			s.cancelMu.Lock()
			s.pending++
			s.cancelMu.Unlock()
			m.mu.Unlock()

			err := tt.close(m, id)

			s.cancelMu.Lock()
			s.pending--
			s.cancelMu.Unlock()

			if tt.name == "CloseSession" && !errors.Is(err, ErrSessionBusy) {
				t.Errorf("CloseSession error = %v, want ErrSessionBusy", err)
			}
			if tt.name == "evictExcess" && err != nil {
				t.Error(err)
			}

			m.Cancel(id)
			if reason := <-firstDone; reason != StopCancelled {
				t.Errorf("Prompt reason = %q, want %q", reason, StopCancelled)
			}

			// The session must still be usable after the refused close.
			// Restore the canned final-answer response first: the blocking
			// response closes its started channel and must run only once.
			client.mu.Lock()
			client.resp = func(_ *http.Request) (*http.Response, error) {
				return jsonResponse(finalAnswerJSON), nil
			}
			client.mu.Unlock()

			if reason, perr := m.Prompt(t.Context(), id, "again", nil); perr != nil || reason != StopEndTurn {
				t.Errorf("Prompt after refused close = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
			}

			m.CloseAll()
		})
	}
}

// TestPromptQueuedOnClosedSession verifies the re-validation in Prompt: a
// prompt queued on the session lock while the session is removed must fail
// with ErrUnknownSession instead of running on a closed FileGuard.
//
// The removal is performed directly under m.mu — exactly what CloseAll's
// final phase does. CloseAll itself cannot be used here deterministically:
// it waits for the prompt lock (tryPromptLock) before removing the session,
// so while the test holds the lock CloseAll cannot remove anything, and
// after the lock is released the queued prompt and CloseAll race for it.
// The prompt lock is acquired on an idle session (no prompt in flight),
// so acquiring it here cannot deadlock.
func TestPromptQueuedOnClosedSession(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)
	id, tracking := newTrackingSession(t, m)

	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()

	// Hold the session prompt lock so the queued prompt cannot start.
	s.mu.Lock()

	queued := make(chan error, 1)
	go func() {
		_, err := m.Prompt(context.Background(), id, "queued", nil)
		queued <- err
	}()

	// Wait until the queued prompt has been admitted (pending > 0) and is
	// blocked on the prompt lock.
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.cancelMu.Lock()
		pending := s.pending
		s.cancelMu.Unlock()

		if pending > 0 {
			break
		}
		if time.Now().After(deadline) {
			s.mu.Unlock()
			t.Fatal("queued prompt was not admitted in time")
		}
		time.Sleep(time.Millisecond)
	}

	// Remove the session and close its guard, mirroring CloseAll's final
	// phase, while the queued prompt is still blocked on the prompt lock.
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
	s.closeGuard()

	// Release the lock: the queued prompt proceeds to re-validation, which
	// must reject it.
	s.mu.Unlock()

	select {
	case err := <-queued:
		if !errors.Is(err, ErrUnknownSession) {
			t.Errorf("queued Prompt error = %v, want ErrUnknownSession", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued prompt did not return")
	}

	if got := tracking.closeCount(); got != 1 {
		t.Errorf("guard close count = %d, want 1", got)
	}

	// CloseAll on the emptied manager must be a fast idempotent no-op.
	m.CloseAll()
}
