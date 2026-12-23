package session

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"
)

// newStoreTestManager builds a persistence-enabled Manager whose store lives
// under a temporary config directory. It returns the manager, the fake LLM
// client and the sessions directory (<configDir>/acp-sessions).
func newStoreTestManager(t *testing.T) (*Manager, *fakeClient, string) {
	t.Helper()

	m, client, configDir := newTestManagerWithConfigDir(t)
	m.store = newStore(filepath.Join(configDir, sessionsDirName))

	return m, client, filepath.Join(configDir, sessionsDirName)
}

// sessionFilePath returns the persisted file path for a session ID.
func sessionFilePath(dir, id string) string {
	return filepath.Join(dir, id+".json")
}

// readEnvelope reads and decodes a persisted session envelope file.
func readEnvelope(t *testing.T, path string) sessionEnvelope {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read session file: %v", err)
	}

	var env sessionEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatalf("decode session envelope: %v", err)
	}

	return env
}

func TestStoreSaveLoadRoundtrip(t *testing.T) {
	t.Parallel()

	st := newStore(filepath.Join(t.TempDir(), sessionsDirName))
	id := uuid.NewString()
	cwd := t.TempDir()

	msgs := []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleSystem, Content: "system prompt"},
		{Role: openai.ChatMessageRoleUser, Content: "hello"},
		{Role: openai.ChatMessageRoleAssistant, Content: "final answer"},
	}

	if err := st.save(id, cwd, "My title", msgs); err != nil {
		t.Fatalf("save error: %v", err)
	}

	parsed, err := st.load(id)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if parsed.cwd != cwd {
		t.Errorf("loaded cwd = %q, want %q", parsed.cwd, cwd)
	}
	if parsed.title != "My title" {
		t.Errorf("loaded title = %q, want %q", parsed.title, "My title")
	}
	if len(parsed.messages) != len(msgs) {
		t.Fatalf("loaded messages length = %d, want %d", len(parsed.messages), len(msgs))
	}
	for i, want := range msgs {
		if parsed.messages[i].Role != want.Role || parsed.messages[i].Content != want.Content {
			t.Errorf("message %d = %+v, want %+v", i, parsed.messages[i], want)
		}
	}

	env := readEnvelope(t, sessionFilePath(st.dir, id))
	if env.Version != storeVersion {
		t.Errorf("envelope version = %d, want %d", env.Version, storeVersion)
	}
}

func TestStoreSavePermissions(t *testing.T) {
	t.Parallel()

	st := newStore(filepath.Join(t.TempDir(), sessionsDirName))
	id := uuid.NewString()

	if err := st.save(id, t.TempDir(), "", []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleUser, Content: "hello"},
	}); err != nil {
		t.Fatalf("save error: %v", err)
	}

	fileInfo, err := os.Stat(sessionFilePath(st.dir, id))
	if err != nil {
		t.Fatalf("stat session file: %v", err)
	}
	if got := fileInfo.Mode().Perm(); got != sessionFileMode {
		t.Errorf("session file mode = %o, want %o", got, sessionFileMode)
	}

	dirInfo, err := os.Stat(st.dir)
	if err != nil {
		t.Fatalf("stat sessions dir: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != sessionsDirMode {
		t.Errorf("sessions dir mode = %o, want %o", got, sessionsDirMode)
	}
}

func TestStoreLoadMissingFile(t *testing.T) {
	t.Parallel()

	st := newStore(filepath.Join(t.TempDir(), sessionsDirName))

	_, err := st.load(uuid.NewString())
	if !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("load error = %v, want ErrSessionNotFound", err)
	}
}

func TestParseSessionData(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		data      string
		wantLen   int
		wantCwd   string
		wantErr   bool
		wantErrIs error
	}{
		{
			name:    "versioned envelope",
			data:    `{"version":1,"cwd":"/tmp/project","messages":[{"role":"user","content":"hi"}]}`,
			wantLen: 1,
			wantCwd: "/tmp/project",
		},
		{
			name:    "legacy bare array from /session.save",
			data:    `[{"role":"system","content":"sys"},{"role":"user","content":"hi"}]`,
			wantLen: 2,
			wantCwd: "",
		},
		{
			name:    "empty bare array",
			data:    `[]`,
			wantLen: 0,
			wantCwd: "",
		},
		{
			name:    "corrupt json",
			data:    `{"version":1,"messages":`,
			wantErr: true,
		},
		{
			name:    "wrong message type",
			data:    `{"version":1,"messages":[42]}`,
			wantErr: true,
		},
		{
			name:    "not json at all",
			data:    `garbage`,
			wantErr: true,
		},
		{
			name:      "unsupported envelope version",
			data:      `{"version":2,"messages":[{"role":"user","content":"hi"}]}`,
			wantErr:   true,
			wantErrIs: ErrUnsupportedVersion,
		},
		{
			name:      "envelope without version",
			data:      `{"messages":[{"role":"user","content":"hi"}]}`,
			wantErr:   true,
			wantErrIs: ErrUnsupportedVersion,
		},
		{
			name:      "envelope with null messages",
			data:      `{"version":1,"cwd":"/tmp/project","messages":null}`,
			wantErr:   true,
			wantErrIs: ErrInvalidSessionData,
		},
		{
			name:      "envelope without messages field",
			data:      `{"version":1,"cwd":"/tmp/project"}`,
			wantErr:   true,
			wantErrIs: ErrInvalidSessionData,
		},
		{
			name:      "scalar payload",
			data:      `42`,
			wantErr:   true,
			wantErrIs: ErrInvalidSessionData,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parsed, err := parseSessionData([]byte(tt.data))
			if tt.wantErr {
				if err == nil {
					t.Fatal("parseSessionData error = nil, want error")
				}
				if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
					t.Errorf("parseSessionData error = %v, want %v", err, tt.wantErrIs)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseSessionData error: %v", err)
			}
			if len(parsed.messages) != tt.wantLen {
				t.Errorf("messages length = %d, want %d", len(parsed.messages), tt.wantLen)
			}
			if parsed.cwd != tt.wantCwd {
				t.Errorf("cwd = %q, want %q", parsed.cwd, tt.wantCwd)
			}
		})
	}
}

func TestStoreSaveAtomicFailureKeepsExistingFile(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	st := newStore(filepath.Join(base, sessionsDirName))
	id := uuid.NewString()
	cwd := t.TempDir()

	original := []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleUser, Content: "original"},
	}
	if err := st.save(id, cwd, "", original); err != nil {
		t.Fatalf("initial save error: %v", err)
	}

	path := sessionFilePath(st.dir, id)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read original file: %v", err)
	}

	// Simulate a rename failure: replace the target file with a non-empty
	// directory so os.Rename cannot overwrite it.
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove target: %v", err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	if err := os.WriteFile(filepath.Join(path, "blocker"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	err = st.save(id, cwd, "", []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleUser, Content: "updated"},
	})
	if err == nil {
		t.Fatal("save error = nil, want failure")
	}

	// No partial or temp files must be left behind: the directory contains
	// only the blocking target directory.
	entries, err := os.ReadDir(st.dir)
	if err != nil {
		t.Fatalf("read sessions dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != id+".json" || !entries[0].IsDir() {
		t.Errorf("sessions dir entries after failed save = %v, want only the blocking directory", entries)
	}

	// Restore the original file and verify it was never touched by the
	// failed save (the payload written before the rename never landed).
	if err := os.Remove(filepath.Join(path, "blocker")); err != nil {
		t.Fatalf("remove blocker: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove blocking dir: %v", err)
	}
	if err := os.WriteFile(path, before, sessionFileMode); err != nil {
		t.Fatalf("restore original: %v", err)
	}

	parsed, err := st.load(id)
	if err != nil {
		t.Fatalf("load after restore: %v", err)
	}
	if len(parsed.messages) != 1 || parsed.messages[0].Content != "original" {
		t.Errorf("messages after failed save = %+v, want original payload", parsed.messages)
	}
}

func TestPromptAutoSave(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		cancelCtx  bool
		resp       func(req *http.Request) (*http.Response, error)
		wantReason string
		wantSaved  bool
	}{
		{
			name:       "end_turn saves history",
			wantReason: StopEndTurn,
			wantSaved:  true,
		},
		{
			name:       "cancelled saves partial progress",
			cancelCtx:  true,
			wantReason: StopCancelled,
			wantSaved:  true,
		},
		{
			name: "refusal does not save",
			resp: func(_ *http.Request) (*http.Response, error) {
				return nil, errors.New("llm unavailable")
			},
			wantReason: StopRefusal,
			wantSaved:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, client, dir := newStoreTestManager(t)
			if tt.resp != nil {
				client.resp = tt.resp
			}

			cwd := t.TempDir()
			id, err := m.NewSession(t.Context(), cwd)
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancelCtx {
				cancel()
			}

			reason, _ := m.Prompt(ctx, id, "hello", nil)
			if reason != tt.wantReason {
				t.Fatalf("Prompt reason = %q, want %q", reason, tt.wantReason)
			}

			path := sessionFilePath(dir, id)
			if !tt.wantSaved {
				if _, serr := os.Stat(path); !os.IsNotExist(serr) {
					t.Errorf("session file exists after %s, want none", tt.wantReason)
				}
				return
			}

			env := readEnvelope(t, path)
			// NewSession canonicalizes cwd (symlinks resolved), so compare
			// against the resolved directory (e.g. /var -> /private/var).
			wantCwd, cerr := filepath.EvalSymlinks(cwd)
			if cerr != nil {
				t.Fatalf("resolve cwd: %v", cerr)
			}
			if env.Cwd != wantCwd {
				t.Errorf("saved cwd = %q, want %q", env.Cwd, wantCwd)
			}
			if len(env.Messages) == 0 {
				t.Fatal("saved messages are empty")
			}

			m.mu.Lock()
			s := m.sessions[id]
			m.mu.Unlock()

			live := s.agent.Messages()
			if len(env.Messages) != len(live) {
				t.Fatalf("saved messages length = %d, want %d", len(env.Messages), len(live))
			}
			for i, want := range live {
				if env.Messages[i].Role != want.Role || env.Messages[i].Content != want.Content {
					t.Errorf("saved message %d = %+v, want %+v", i, env.Messages[i], want)
				}
			}
		})
	}
}

func TestPromptSaveFailureDoesNotFailPrompt(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)

	// Make the sessions directory path a regular file so MkdirAll fails.
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write blocking file: %v", err)
	}

	id, err := m.NewSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	reason, err := m.Prompt(t.Context(), id, "hello", nil)
	if err != nil {
		t.Errorf("Prompt error = %v, want nil despite save failure", err)
	}
	if reason != StopEndTurn {
		t.Errorf("Prompt reason = %q, want %q", reason, StopEndTurn)
	}
}

func TestPromptWithoutStoreDoesNotPersist(t *testing.T) {
	t.Parallel()

	m, _, configDir := newTestManagerWithConfigDir(t)

	id, err := m.NewSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	if reason, perr := m.Prompt(t.Context(), id, "hello", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	if _, serr := os.Stat(filepath.Join(configDir, sessionsDirName)); !os.IsNotExist(serr) {
		t.Errorf("sessions dir created without store, want none (stat err = %v)", serr)
	}
}

func TestNewManagerWithStore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		emptyDir  bool
		wantStore bool
	}{
		{name: "with dir enables persistence", wantStore: true},
		{name: "empty dir disables persistence", emptyDir: true, wantStore: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, configDir := newTestManagerWithConfigDir(t)

			dir := configDir
			if tt.emptyDir {
				dir = ""
			}
			mgr := NewManagerWithStore(m.state, "test-agent", dir)

			if (mgr.store != nil) != tt.wantStore {
				t.Fatalf("store presence = %v, want %v", mgr.store != nil, tt.wantStore)
			}
			if tt.wantStore && mgr.store.dir != filepath.Join(configDir, sessionsDirName) {
				t.Errorf("store dir = %q, want %q", mgr.store.dir, filepath.Join(configDir, sessionsDirName))
			}

			// The manager must remain fully usable for regular sessions.
			id, err := mgr.NewSession(t.Context(), t.TempDir())
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}
			if reason, perr := mgr.Prompt(t.Context(), id, "hello", nil); perr != nil || reason != StopEndTurn {
				t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
			}

			_, serr := os.Stat(sessionFilePath(filepath.Join(configDir, sessionsDirName), id))
			if tt.wantStore && serr != nil {
				t.Errorf("session file missing with store enabled: %v", serr)
			}
			if !tt.wantStore && !os.IsNotExist(serr) {
				t.Errorf("session file exists with store disabled (stat err = %v)", serr)
			}
		})
	}
}

func TestConcurrentPromptsDifferentSessions(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)

	const sessions = 4
	ids := make([]string, 0, sessions)
	for range sessions {
		id, err := m.NewSession(t.Context(), t.TempDir())
		if err != nil {
			t.Fatalf("NewSession error: %v", err)
		}
		ids = append(ids, id)
	}

	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			for range 3 {
				if reason, err := m.Prompt(t.Context(), id, "hello", nil); err != nil || reason != StopEndTurn {
					t.Errorf("Prompt(%s) = (%q, %v), want (%q, nil)", id, reason, err, StopEndTurn)
					return
				}
			}
		})
	}
	wg.Wait()

	for _, id := range ids {
		env := readEnvelope(t, sessionFilePath(dir, id))
		// system + (user + assistant) * 3
		if len(env.Messages) != 7 {
			t.Errorf("session %s saved messages length = %d, want 7", id, len(env.Messages))
		}
		if !strings.HasPrefix(env.Messages[0].Role, "system") {
			t.Errorf("session %s first saved message role = %q, want system", id, env.Messages[0].Role)
		}
	}
}
