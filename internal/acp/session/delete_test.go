package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
)

func TestDeleteSession(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setup     string // "live", "persisted", "unknown", "busy", "invalid-id"
		wantErrIs []error
		wantFile  bool // persisted file must exist after delete
	}{
		{name: "live session with history", setup: "live"},
		{name: "persisted-only session", setup: "persisted"},
		{name: "unknown session is idempotent no-op", setup: "unknown"},
		{name: "busy session refused keeps file", setup: "busy", wantErrIs: []error{ErrSessionBusy, acp.ErrSessionBusy}, wantFile: true},
		{name: "invalid id rejected", setup: "invalid-id", wantErrIs: []error{ErrInvalidSessionID, acp.ErrInvalidSessionID}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, client, dir := newStoreTestManager(t)
			cwd := canonicalTempDir(t)

			var id string

			switch tt.setup {
			case "invalid-id":
				id = "../escape"
			case "unknown":
				id = uuid.NewString()
			case "persisted":
				id = uuid.NewString()
				writePersisted(t, m.store, id, cwd)
			default: // live, busy
				var err error
				id, err = m.NewSession(context.Background(), cwd)
				if err != nil {
					t.Fatalf("NewSession error: %v", err)
				}
				if reason, perr := m.Prompt(context.Background(), id, "hello", nil); perr != nil || reason != StopEndTurn {
					t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
				}
			}

			var done <-chan string
			if tt.setup == "busy" {
				done = startBlockingPrompt(t, m, client, id)
			}

			err := m.DeleteSession(id)

			for _, want := range tt.wantErrIs {
				if !errors.Is(err, want) {
					t.Errorf("DeleteSession error = %v, want %v", err, want)
				}
			}
			if len(tt.wantErrIs) == 0 && err != nil {
				t.Fatalf("DeleteSession error: %v", err)
			}

			_, serr := os.Stat(sessionFilePath(dir, id))
			if tt.wantFile && serr != nil {
				t.Errorf("persisted file removed despite refused delete: %v", serr)
			}
			if !tt.wantFile && tt.setup != "invalid-id" && !os.IsNotExist(serr) {
				t.Errorf("persisted file still exists after delete (stat err = %v)", serr)
			}

			if tt.setup == "busy" {
				m.Cancel(id)
				if reason := <-done; reason != StopCancelled {
					t.Errorf("Prompt reason = %q, want %q", reason, StopCancelled)
				}
			}

			if tt.setup == "live" {
				// The live session must be gone: prompts fail as unknown
				// and the session no longer appears in listings.
				if _, perr := m.Prompt(context.Background(), id, "again", nil); !errors.Is(perr, ErrUnknownSession) {
					t.Errorf("Prompt after delete error = %v, want ErrUnknownSession", perr)
				}

				infos, lerr := m.ListSessions()
				if lerr != nil {
					t.Fatalf("ListSessions error: %v", lerr)
				}
				for _, info := range infos {
					if info.SessionID == id {
						t.Errorf("deleted session still listed: %+v", info)
					}
				}

				// Double delete is an idempotent no-op.
				if derr := m.DeleteSession(id); derr != nil {
					t.Errorf("second DeleteSession error = %v, want nil", derr)
				}
			}
		})
	}
}

func TestDeleteSessionNoStore(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)
	id, err := m.NewSession(context.Background(), "")
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	if err := m.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession error: %v", err)
	}

	if _, perr := m.Prompt(context.Background(), id, "again", nil); !errors.Is(perr, ErrUnknownSession) {
		t.Errorf("Prompt after delete error = %v, want ErrUnknownSession", perr)
	}
}

func TestPruneKeepsMostRecent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		max     int
		wantLen int
	}{
		{name: "prune to limit", max: 2, wantLen: 2},
		{name: "limit above count keeps all", max: 10, wantLen: 4},
		{name: "zero disables pruning", max: 0, wantLen: 4},
		{name: "negative disables pruning", max: -1, wantLen: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newStore(filepath.Join(t.TempDir(), sessionsDirName))
			cwd := t.TempDir()

			ids := make([]string, 0, 4)
			base := time.Now().UTC().Truncate(time.Second)

			// Save four sessions with strictly increasing updatedAt.
			for i := range 4 {
				id := uuid.NewString()
				ids = append(ids, id)

				if err := st.save(id, cwd, "", []openai.ChatCompletionMessage{
					{Role: openai.ChatMessageRoleUser, Content: "hello"},
				}); err != nil {
					t.Fatalf("save error: %v", err)
				}

				// Rewrite the envelope with a controlled timestamp.
				env := sessionEnvelope{
					Version:   storeVersion,
					Cwd:       cwd,
					UpdatedAt: base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339),
					Messages:  []openai.ChatCompletionMessage{{Role: openai.ChatMessageRoleUser, Content: "hello"}},
				}
				writeEnvelope(t, st, id, env)
			}

			if err := st.prune(tt.max, nil); err != nil {
				t.Fatalf("prune error: %v", err)
			}

			infos, err := st.list()
			if err != nil {
				t.Fatalf("list error: %v", err)
			}
			if len(infos) != tt.wantLen {
				t.Fatalf("after prune: %d files, want %d", len(infos), tt.wantLen)
			}

			if tt.max > 0 && tt.max < 4 {
				// The most recent files survive: ids[2], ids[3].
				survivors := make(map[string]bool)
				for _, info := range infos {
					survivors[info.sessionID] = true
				}
				for _, id := range ids[2:] {
					if !survivors[id] {
						t.Errorf("recent session %s pruned", id)
					}
				}
				for _, id := range ids[:2] {
					if survivors[id] {
						t.Errorf("old session %s not pruned", id)
					}
				}
			}
		})
	}
}

func TestPruneExemptsLiveSessions(t *testing.T) {
	t.Parallel()

	st := newStore(filepath.Join(t.TempDir(), sessionsDirName))
	cwd := t.TempDir()
	base := time.Now().UTC().Truncate(time.Second)

	oldID := uuid.NewString()
	newID := uuid.NewString()

	for i, id := range []string{oldID, newID} {
		env := sessionEnvelope{
			Version:   storeVersion,
			Cwd:       cwd,
			UpdatedAt: base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339),
			Messages:  []openai.ChatCompletionMessage{{Role: openai.ChatMessageRoleUser, Content: "hello"}},
		}
		writeEnvelope(t, st, id, env)
	}

	// The oldest file belongs to a live session: it must survive even
	// beyond the limit; the newer non-live file counts against the limit.
	if err := st.prune(1, map[string]bool{oldID: true}); err != nil {
		t.Fatalf("prune error: %v", err)
	}

	infos, err := st.list()
	if err != nil {
		t.Fatalf("list error: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("after prune: %d files, want 2 (live exempt + 1 kept)", len(infos))
	}
}

func TestSaveTriggersPrune(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	m.SetMaxSessions(2)
	cwd := canonicalTempDir(t)

	ids := make([]string, 0, 3)
	base := time.Now().UTC().Truncate(time.Second)

	for i := range 3 {
		id, err := m.NewSession(context.Background(), cwd)
		if err != nil {
			t.Fatalf("NewSession error: %v", err)
		}
		ids = append(ids, id)

		if reason, perr := m.Prompt(context.Background(), id, "hello", nil); perr != nil || reason != StopEndTurn {
			t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
		}

		// Close the session so its file is prunable (live files are exempt),
		// and pin a strictly increasing updatedAt.
		if cerr := m.CloseSession(id); cerr != nil {
			t.Fatalf("CloseSession error: %v", cerr)
		}

		env := readEnvelope(t, sessionFilePath(dir, id))
		env.UpdatedAt = base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
		writeEnvelope(t, m.store, id, env)
	}

	// One more save triggers the prune to 2 files.
	id, err := m.NewSession(context.Background(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}
	if reason, perr := m.Prompt(context.Background(), id, "hello", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read sessions dir: %v", err)
	}

	jsonCount := 0
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			jsonCount++
		}
	}

	// 2 most recent closed sessions + 1 live session file.
	if jsonCount != 3 {
		t.Errorf("history files after prune = %d, want 3", jsonCount)
	}

	if _, serr := os.Stat(sessionFilePath(dir, ids[0])); !os.IsNotExist(serr) {
		t.Errorf("oldest history file not pruned (stat err = %v)", serr)
	}
}

// writeEnvelope rewrites a persisted session file with the given envelope.
func writeEnvelope(t *testing.T, st *store, id string, env sessionEnvelope) {
	t.Helper()

	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}

	if err := os.MkdirAll(st.dir, sessionsDirMode); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(st.path(id), data, sessionFileMode); err != nil {
		t.Fatalf("write envelope: %v", err)
	}
}
