package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
)

// findInfo returns the listing entry for the given session ID.
func findInfo(t *testing.T, infos []acp.SessionInfo, id string) acp.SessionInfo {
	t.Helper()

	for _, info := range infos {
		if info.SessionID == id {
			return info
		}
	}

	t.Fatalf("session %q not found in listing %+v", id, infos)

	return acp.SessionInfo{}
}

// canonicalTempDir returns a temporary directory with symlinks resolved,
// matching the canonical cwd recorded by NewSession (on macOS t.TempDir
// lives under the /var -> /private/var symlink).
func canonicalTempDir(t *testing.T) string {
	t.Helper()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir symlinks: %v", err)
	}

	return dir
}

// writePersisted saves a minimal history file for the given ID and cwd.
func writePersisted(t *testing.T, st *store, id, cwd string) {
	t.Helper()

	if err := st.save(id, cwd, "", []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleUser, Content: "hello"},
	}); err != nil {
		t.Fatalf("save persisted session %q: %v", id, err)
	}
}

func TestListSessionsEmpty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		withStore bool
	}{
		{name: "no store", withStore: false},
		{name: "store without directory", withStore: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m *Manager
			if tt.withStore {
				m, _, _ = newStoreTestManager(t)
			} else {
				m, _ = newTestManager(t)
			}

			infos, err := m.ListSessions()
			if err != nil {
				t.Fatalf("ListSessions error: %v", err)
			}
			if len(infos) != 0 {
				t.Errorf("ListSessions = %+v, want empty", infos)
			}
		})
	}
}

func TestListSessionsLiveAndPersisted(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	cwd := canonicalTempDir(t)

	// Live session with a persisted history (auto-save after a prompt).
	liveID, err := m.NewSession(context.Background(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}
	if reason, perr := m.Prompt(context.Background(), liveID, "hello", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	// Live session without a history file (no prompt yet).
	freshID, err := m.NewSession(context.Background(), cwd)
	if err != nil {
		t.Fatalf("second NewSession error: %v", err)
	}

	// Persisted-only session (never registered in this process).
	evictedID := uuid.NewString()
	writePersisted(t, m.store, evictedID, cwd)

	infos, err := m.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions error: %v", err)
	}
	if len(infos) != 3 {
		t.Fatalf("ListSessions returned %d entries, want 3: %+v", len(infos), infos)
	}

	// Sorted by session ID.
	for i := 1; i < len(infos); i++ {
		if infos[i-1].SessionID >= infos[i].SessionID {
			t.Errorf("listing not sorted by ID: %+v", infos)
		}
	}

	live := findInfo(t, infos, liveID)
	if !live.Live || !live.Persisted || live.Busy {
		t.Errorf("live persisted entry = %+v, want Live+Persisted, not Busy", live)
	}
	if live.Cwd != cwd {
		t.Errorf("live entry cwd = %q, want %q", live.Cwd, cwd)
	}
	if _, terr := time.Parse(time.RFC3339, live.UpdatedAt); terr != nil {
		t.Errorf("live UpdatedAt %q is not RFC3339: %v", live.UpdatedAt, terr)
	}

	fresh := findInfo(t, infos, freshID)
	if !fresh.Live || fresh.Persisted {
		t.Errorf("fresh entry = %+v, want Live only", fresh)
	}

	evicted := findInfo(t, infos, evictedID)
	if evicted.Live || evicted.Busy || !evicted.Persisted {
		t.Errorf("persisted-only entry = %+v, want Persisted only", evicted)
	}
	if evicted.Cwd != cwd {
		t.Errorf("persisted-only cwd = %q, want %q", evicted.Cwd, cwd)
	}
	if _, terr := time.Parse(time.RFC3339, evicted.UpdatedAt); terr != nil {
		t.Errorf("persisted UpdatedAt %q is not RFC3339: %v", evicted.UpdatedAt, terr)
	}

	// The directory reported by the helper matches the store location.
	if _, serr := os.Stat(filepath.Join(dir, liveID+".json")); serr != nil {
		t.Errorf("expected history file missing: %v", serr)
	}
}

func TestListSessionsBusy(t *testing.T) {
	t.Parallel()

	m, client, _ := newStoreTestManager(t)
	id, err := m.NewSession(context.Background(), "")
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	done := startBlockingPrompt(t, m, client, id)

	infos, err := m.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions error: %v", err)
	}

	info := findInfo(t, infos, id)
	if !info.Live || !info.Busy {
		t.Errorf("busy entry = %+v, want Live+Busy", info)
	}

	m.Cancel(id)
	if reason := <-done; reason != StopCancelled {
		t.Errorf("Prompt reason = %q, want %q", reason, StopCancelled)
	}

	infos, err = m.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions after cancel error: %v", err)
	}
	if info := findInfo(t, infos, id); info.Busy {
		t.Errorf("entry after cancel = %+v, want not Busy", info)
	}
}

func TestListSessionsAfterCloseAndEviction(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		close func(t *testing.T, m *Manager, id string)
	}{
		{
			name: "CloseSession",
			close: func(t *testing.T, m *Manager, id string) {
				t.Helper()
				if err := m.CloseSession(id); err != nil {
					t.Fatalf("CloseSession error: %v", err)
				}
			},
		},
		{
			name: "retention eviction",
			close: func(t *testing.T, m *Manager, id string) {
				t.Helper()
				m.mu.Lock()
				m.sessions[id].touch(time.Now().Add(-time.Hour))
				m.mu.Unlock()

				// Register a second, more recent session so the aged one
				// is the excess beyond the limit of 1.
				if _, err := m.NewSession(context.Background(), ""); err != nil {
					t.Fatalf("second NewSession error: %v", err)
				}

				m.evictExcess(1)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, _ := newStoreTestManager(t)
			cwd := canonicalTempDir(t)

			id, err := m.NewSession(context.Background(), cwd)
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}
			if reason, perr := m.Prompt(context.Background(), id, "hello", nil); perr != nil || reason != StopEndTurn {
				t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
			}

			tt.close(t, m, id)

			infos, err := m.ListSessions()
			if err != nil {
				t.Fatalf("ListSessions error: %v", err)
			}

			info := findInfo(t, infos, id)
			if info.Live || !info.Persisted {
				t.Errorf("entry after close = %+v, want Persisted only", info)
			}
			if info.Cwd != cwd {
				t.Errorf("entry cwd = %q, want %q", info.Cwd, cwd)
			}
		})
	}
}

func TestListSessionsSkipsInvalidFiles(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)

	goodID := uuid.NewString()
	writePersisted(t, m.store, goodID, t.TempDir())

	// Corrupt payload under a valid UUID name: skipped.
	corruptID := uuid.NewString()
	if err := os.MkdirAll(dir, sessionsDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, corruptID+".json"), []byte("{not json"), sessionFileMode); err != nil {
		t.Fatal(err)
	}

	// Non-UUID name, non-json name and a temp file: all ignored.
	for _, name := range []string{"not-a-uuid.json", "notes.txt", goodID + ".tmp-123"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), sessionFileMode); err != nil {
			t.Fatal(err)
		}
	}

	// A subdirectory must not be treated as a session file.
	if err := os.Mkdir(filepath.Join(dir, uuid.NewString()+".json"), sessionsDirMode); err != nil {
		t.Fatal(err)
	}

	infos, err := m.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions error: %v", err)
	}
	if len(infos) != 1 {
		t.Fatalf("ListSessions returned %d entries, want 1: %+v", len(infos), infos)
	}
	if infos[0].SessionID != goodID {
		t.Errorf("listed session = %q, want %q", infos[0].SessionID, goodID)
	}
}

func TestListSessionsLegacyBareArray(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	id := uuid.NewString()

	if err := os.MkdirAll(dir, sessionsDirMode); err != nil {
		t.Fatal(err)
	}
	legacy := `[{"role":"user","content":"hello"}]`
	if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(legacy), sessionFileMode); err != nil {
		t.Fatal(err)
	}

	infos, err := m.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions error: %v", err)
	}

	info := findInfo(t, infos, id)
	if info.Cwd != "" {
		t.Errorf("legacy entry cwd = %q, want empty", info.Cwd)
	}
	if !info.Persisted || info.Live {
		t.Errorf("legacy entry = %+v, want Persisted only", info)
	}
}

func TestListSessionsNoStoreLiveOnly(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)
	id, err := m.NewSession(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	infos, err := m.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions error: %v", err)
	}
	if len(infos) != 1 {
		t.Fatalf("ListSessions returned %d entries, want 1", len(infos))
	}

	info := infos[0]
	if info.SessionID != id || !info.Live || info.Persisted {
		t.Errorf("entry = %+v, want Live only for %q", info, id)
	}
}

func TestListSessionsConcurrentWithPrompts(t *testing.T) {
	t.Parallel()

	m, _, _ := newStoreTestManager(t)
	cwd := t.TempDir()

	ids := make([]string, 0, 3)
	for range 3 {
		id, err := m.NewSession(context.Background(), cwd)
		if err != nil {
			t.Fatalf("NewSession error: %v", err)
		}
		ids = append(ids, id)
	}

	stop := make(chan struct{})
	listDone := make(chan struct{})

	go func() {
		defer close(listDone)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := m.ListSessions(); err != nil {
				t.Errorf("concurrent ListSessions error: %v", err)
				return
			}
		}
	}()

	for _, id := range ids {
		for range 3 {
			if reason, err := m.Prompt(context.Background(), id, "hello", nil); err != nil || reason != StopEndTurn {
				t.Errorf("Prompt(%s) = (%q, %v), want (%q, nil)", id, reason, err, StopEndTurn)
			}
		}
	}

	close(stop)
	<-listDone

	m.CloseAll()
}
