package session

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
)

// writeSessionFile writes raw payload bytes as the persisted file for id.
func writeSessionFile(t *testing.T, dir, id, payload string) {
	t.Helper()

	if err := os.MkdirAll(dir, sessionsDirMode); err != nil {
		t.Fatalf("create sessions dir: %v", err)
	}
	if err := os.WriteFile(sessionFilePath(dir, id), []byte(payload), sessionFileMode); err != nil {
		t.Fatalf("write session file: %v", err)
	}
}

// writeEnvelopeFile writes a versioned envelope file for id.
func writeEnvelopeFile(t *testing.T, dir, id, cwd string, msgs []openai.ChatCompletionMessage) {
	t.Helper()

	data, err := json.Marshal(sessionEnvelope{Version: storeVersion, Cwd: cwd, Messages: msgs})
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}
	writeSessionFile(t, dir, id, string(data))
}

// sampleMessages returns a small valid history for load tests.
func sampleMessages() []openai.ChatCompletionMessage {
	return []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleSystem, Content: "system prompt"},
		{Role: openai.ChatMessageRoleUser, Content: "earlier question"},
		{Role: openai.ChatMessageRoleAssistant, Content: "earlier answer"},
	}
}

func TestLoadSessionValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		id       string // "live" is replaced with a live session ID
		nilState bool
		noStore  bool
		wantErr  error
	}{
		{name: "path traversal id", id: "../evil", wantErr: ErrInvalidSessionID},
		{name: "empty id", id: "", wantErr: ErrInvalidSessionID},
		{name: "non-uuid id", id: "abc", wantErr: ErrInvalidSessionID},
		{name: "non-canonical uuid", id: "123E4567E89B12D3A456426614174000", wantErr: ErrInvalidSessionID},
		{name: "urn uuid form", id: "urn:uuid:123e4567-e89b-12d3-a456-426614174000", wantErr: ErrInvalidSessionID},
		{name: "collision with live session", id: "live", wantErr: ErrSessionExists},
		{name: "nil state", id: "valid", nilState: true, wantErr: ErrNilState},
		{name: "no store configured", id: "valid", noStore: true, wantErr: ErrNoStore},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, _ := newStoreTestManager(t)

			id := tt.id
			switch tt.id {
			case "live":
				live, err := m.NewSession(t.Context(), t.TempDir())
				if err != nil {
					t.Fatalf("NewSession error: %v", err)
				}
				id = live
			case "valid":
				id = uuid.NewString()
			}

			if tt.nilState {
				m.state = nil
			}
			if tt.noStore {
				m.store = nil
			}

			err := m.LoadSession(t.Context(), id, t.TempDir())
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("LoadSession error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantErr == ErrInvalidSessionID || tt.wantErr == ErrSessionExists {
				m.mu.Lock()
				_, registered := m.sessions[id]
				m.mu.Unlock()
				if tt.wantErr == ErrInvalidSessionID && registered {
					t.Error("invalid id was registered as a session")
				}
			}
		})
	}
}

func TestLoadSessionMissingFile(t *testing.T) {
	t.Parallel()

	m, _, _ := newStoreTestManager(t)

	err := m.LoadSession(t.Context(), uuid.NewString(), t.TempDir())
	if !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("LoadSession error = %v, want ErrSessionNotFound", err)
	}
}

func TestLoadSessionCorruptFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		payload string
	}{
		{name: "truncated json", payload: `{"version":1,"messages":`},
		{name: "garbage", payload: `not json at all`},
		{name: "wrong message type", payload: `{"version":1,"messages":[42]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, dir := newStoreTestManager(t)
			id := uuid.NewString()
			writeSessionFile(t, dir, id, tt.payload)

			err := m.LoadSession(t.Context(), id, t.TempDir())
			if err == nil {
				t.Fatal("LoadSession error = nil, want parse error")
			}
			if errors.Is(err, ErrSessionNotFound) || errors.Is(err, ErrInvalidSessionID) {
				t.Errorf("LoadSession error = %v, want wrapped parse error", err)
			}

			m.mu.Lock()
			_, registered := m.sessions[id]
			m.mu.Unlock()
			if registered {
				t.Error("session registered despite corrupt file")
			}
		})
	}
}

func TestLoadSessionCwdMismatch(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	id := uuid.NewString()
	writeEnvelopeFile(t, dir, id, t.TempDir(), sampleMessages())

	err := m.LoadSession(t.Context(), id, t.TempDir())
	if !errors.Is(err, ErrSessionCwdMismatch) {
		t.Errorf("LoadSession error = %v, want ErrSessionCwdMismatch", err)
	}

	m.mu.Lock()
	_, registered := m.sessions[id]
	m.mu.Unlock()
	if registered {
		t.Error("session registered despite cwd mismatch")
	}
}

func TestLoadSessionRestoresHistory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		legacy bool // write a bare array instead of an envelope
	}{
		{name: "versioned envelope"},
		{name: "legacy bare array from /session.save", legacy: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, dir := newStoreTestManager(t)
			id := uuid.NewString()
			// Canonicalize like handleSessionNew: on macOS t.TempDir lives
			// under the symlinked /var.
			cwd, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatalf("eval symlinks: %v", err)
			}
			msgs := sampleMessages()

			if tt.legacy {
				data, err := json.MarshalIndent(msgs, "", "  ")
				if err != nil {
					t.Fatalf("marshal messages: %v", err)
				}
				writeSessionFile(t, dir, id, string(data))
			} else {
				writeEnvelopeFile(t, dir, id, cwd, msgs)
			}

			if err := m.LoadSession(t.Context(), id, cwd); err != nil {
				t.Fatalf("LoadSession error: %v", err)
			}

			m.mu.Lock()
			s, ok := m.sessions[id]
			m.mu.Unlock()
			if !ok {
				t.Fatal("session not registered under requested id")
			}

			got := s.agent.Messages()
			if len(got) != len(msgs) {
				t.Fatalf("restored messages length = %d, want %d", len(got), len(msgs))
			}
			for i, want := range msgs {
				if got[i].Role != want.Role || got[i].Content != want.Content {
					t.Errorf("restored message %d = %+v, want %+v", i, got[i], want)
				}
			}

			// The loaded session must be sandboxed to the requested cwd.
			if s.guard == nil {
				t.Fatal("loaded session guard is nil")
			}
			if s.guard.Name() != cwd {
				t.Errorf("guard root = %q, want %q", s.guard.Name(), cwd)
			}

			// A subsequent prompt must see the restored history and behave
			// like a fresh session.
			reason, err := m.Prompt(t.Context(), id, "follow-up", nil)
			if err != nil || reason != StopEndTurn {
				t.Fatalf("Prompt after load = (%q, %v), want (%q, nil)", reason, err, StopEndTurn)
			}

			after := s.agent.Messages()
			// restored 3 + user + assistant
			if len(after) != len(msgs)+2 {
				t.Fatalf("messages after prompt = %d, want %d", len(after), len(msgs)+2)
			}
			if after[1].Content != "earlier question" {
				t.Errorf("restored history lost after prompt: message 1 = %+v", after[1])
			}

			// Auto-save must persist the extended history under the same id.
			env := readEnvelope(t, sessionFilePath(dir, id))
			if len(env.Messages) != len(msgs)+2 {
				t.Errorf("saved messages after prompt = %d, want %d", len(env.Messages), len(msgs)+2)
			}
		})
	}
}

func TestLoadSessionCanonicalizesCwd(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)

	base := t.TempDir()
	cwd := filepath.Join(base, "project")
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatalf("mkdir cwd: %v", err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(cwd, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	// Canonicalize the expected cwd the same way the loader does (on macOS
	// t.TempDir itself lives under a symlinked /var).
	canonical, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatalf("eval symlinks: %v", err)
	}

	id := uuid.NewString()
	writeEnvelopeFile(t, dir, id, canonical, sampleMessages())

	// Request the cwd through a symlink: it must canonicalize and match.
	if err := m.LoadSession(t.Context(), id, link); err != nil {
		t.Fatalf("LoadSession via symlink error: %v", err)
	}

	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()

	if s.guard.Name() != canonical {
		t.Errorf("guard root = %q, want canonical %q", s.guard.Name(), canonical)
	}
}

// closeTrackingGuard wraps a real FileGuard and records Close calls.
type closeTrackingGuard struct {
	plugin.FileGuard

	mu     sync.Mutex
	closed int
}

func (g *closeTrackingGuard) Close() error {
	g.mu.Lock()
	g.closed++
	g.mu.Unlock()
	return g.FileGuard.Close()
}

func (g *closeTrackingGuard) closeCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closed
}

func TestLoadSessionClosesGuardOnAgentFailure(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	id := uuid.NewString()
	// Empty stored cwd + empty requested cwd: buildSession keeps the cloned
	// state Root, so a tracking guard installed there lets us assert that
	// the load path closes the guard when chat.New fails.
	writeEnvelopeFile(t, dir, id, "", sampleMessages())

	inner, err := security.NewFileGuard(t.TempDir(), sessionGuardConfig{})
	if err != nil {
		t.Fatalf("NewFileGuard error: %v", err)
	}
	tracking := &closeTrackingGuard{FileGuard: inner}
	m.state.Root = tracking

	// Force chat.New to fail after the session state has been prepared.
	m.agentName = "missing-agent"

	lerr := m.LoadSession(t.Context(), id, "")
	if !errors.Is(lerr, plugin.ErrAgentNotFound) {
		t.Fatalf("LoadSession error = %v, want ErrAgentNotFound", lerr)
	}
	if got := tracking.closeCount(); got != 1 {
		t.Errorf("guard Close calls on failed load = %d, want 1", got)
	}

	m.mu.Lock()
	_, registered := m.sessions[id]
	m.mu.Unlock()
	if registered {
		t.Error("session registered despite agent creation failure")
	}
}

func TestCreateSessionClosesGuardOnAgentFailure(t *testing.T) {
	t.Parallel()

	m, _, _ := newStoreTestManager(t)
	m.agentName = "missing-agent"

	// Install a tracking guard as the shared state Root. createSession
	// clones the state; with an empty cwd the clone keeps this Root and
	// must close it when chat.New fails.
	inner, err := security.NewFileGuard(t.TempDir(), sessionGuardConfig{})
	if err != nil {
		t.Fatalf("NewFileGuard error: %v", err)
	}
	tracking := &closeTrackingGuard{FileGuard: inner}
	m.state.Root = tracking

	if _, cerr := m.createSession(uuid.NewString(), ""); !errors.Is(cerr, plugin.ErrAgentNotFound) {
		t.Fatalf("createSession error = %v, want ErrAgentNotFound", cerr)
	}
	if got := tracking.closeCount(); got != 1 {
		t.Errorf("guard Close calls = %d, want 1", got)
	}
}

func TestLoadSessionCancelAndPromptSerialization(t *testing.T) {
	t.Parallel()

	m, client, dir := newStoreTestManager(t)
	id := uuid.NewString()
	cwd := t.TempDir()
	writeEnvelopeFile(t, dir, id, cwd, sampleMessages())

	if err := m.LoadSession(t.Context(), id, cwd); err != nil {
		t.Fatalf("LoadSession error: %v", err)
	}

	// Cancel on the idle loaded session is a no-op, like for fresh ones.
	m.Cancel(id)
	m.Cancel(id)

	started := make(chan struct{})
	client.mu.Lock()
	client.resp = func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	client.mu.Unlock()

	type result struct {
		reason string
		err    error
	}
	done := make(chan result, 1)
	go func() {
		reason, perr := m.Prompt(t.Context(), id, "hello", nil)
		done <- result{reason: reason, err: perr}
	}()

	<-started
	m.Cancel(id)

	res := <-done
	if res.reason != StopCancelled || res.err != nil {
		t.Fatalf("Prompt after Cancel = (%q, %v), want (%q, nil)", res.reason, res.err, StopCancelled)
	}

	// Partial progress of the cancelled prompt must be persisted.
	env := readEnvelope(t, sessionFilePath(dir, id))
	if len(env.Messages) != len(sampleMessages())+1 {
		t.Errorf("saved messages after cancelled prompt = %d, want %d", len(env.Messages), len(sampleMessages())+1)
	}
}

// TestConcurrentLoadSessionSameID verifies that concurrent LoadSession calls
// with the same ID cannot both succeed: exactly one registration wins and
// every loser gets ErrSessionExists (the check-and-register is atomic).
func TestConcurrentLoadSessionSameID(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	id := uuid.NewString()
	cwd := t.TempDir()
	writeEnvelopeFile(t, dir, id, cwd, sampleMessages())

	const callers = 8
	errs := make(chan error, callers)

	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- m.LoadSession(context.Background(), id, cwd)
		}()
	}
	wg.Wait()
	close(errs)

	var successes, collisions int
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrSessionExists):
			collisions++
		default:
			t.Errorf("LoadSession error = %v, want nil or ErrSessionExists", err)
		}
	}
	if successes != 1 {
		t.Errorf("successful LoadSession calls = %d, want exactly 1", successes)
	}
	if collisions != callers-1 {
		t.Errorf("ErrSessionExists calls = %d, want %d", collisions, callers-1)
	}

	m.mu.Lock()
	s, ok := m.sessions[id]
	m.mu.Unlock()
	if !ok {
		t.Fatal("winning session not registered")
	}

	// The winning session must be fully functional with restored history.
	got := s.agent.Messages()
	if len(got) != len(sampleMessages()) {
		t.Fatalf("winning session messages = %d, want %d", len(got), len(sampleMessages()))
	}
	if reason, perr := m.Prompt(t.Context(), id, "next", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt on winning session = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	env := readEnvelope(t, sessionFilePath(dir, id))
	if len(env.Messages) != len(sampleMessages())+2 {
		t.Errorf("saved messages after prompt = %d, want %d", len(env.Messages), len(sampleMessages())+2)
	}
}

// TestLoadSessionCollisionClosesGuard verifies the collision handling of the
// load path: registerSession rejects a duplicate ID atomically and the
// caller closes the freshly built guard instead of leaking it or
// overwriting the live session. This exercises the exact build → register →
// closeGuard sequence LoadSession performs when it loses a registration
// race (the end-to-end race itself is covered by
// TestConcurrentLoadSessionSameID).
func TestLoadSessionCollisionClosesGuard(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	id := uuid.NewString()
	// Empty cwd keeps the cloned state Root so the tracking guard observes
	// the close of the rejected session's guard.
	writeEnvelopeFile(t, dir, id, "", sampleMessages())

	inner, err := security.NewFileGuard(t.TempDir(), sessionGuardConfig{})
	if err != nil {
		t.Fatalf("NewFileGuard error: %v", err)
	}
	tracking := &closeTrackingGuard{FileGuard: inner}
	m.state.Root = tracking

	// Register a live session under the requested ID, simulating a
	// concurrent LoadSession that won the race.
	winner, err := m.buildSession("")
	if err != nil {
		t.Fatalf("buildSession error: %v", err)
	}
	if err := m.registerSession(id, winner); err != nil {
		t.Fatalf("registerSession error: %v", err)
	}

	// The loser path, exactly as executed by LoadSession after its
	// fast-path check has passed: build, fail to register, close guard.
	loser, err := m.buildSession("")
	if err != nil {
		t.Fatalf("buildSession error: %v", err)
	}
	if rerr := m.registerSession(id, loser); !errors.Is(rerr, ErrSessionExists) {
		t.Fatalf("registerSession error = %v, want ErrSessionExists", rerr)
	}
	loser.closeGuard()

	if got := tracking.closeCount(); got != 1 {
		t.Errorf("guard Close calls for rejected session = %d, want 1", got)
	}

	m.mu.Lock()
	registered := m.sessions[id]
	m.mu.Unlock()
	if registered != winner {
		t.Error("live session was overwritten by the rejected registration")
	}
}

func TestConcurrentLoadAndPromptDifferentSessions(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)

	// One live session prompting concurrently with several loads.
	liveID, err := m.NewSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	const loads = 4
	loadIDs := make([]string, 0, loads)
	cwd := t.TempDir()
	for range loads {
		id := uuid.NewString()
		writeEnvelopeFile(t, dir, id, cwd, sampleMessages())
		loadIDs = append(loadIDs, id)
	}

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 3 {
			if reason, perr := m.Prompt(t.Context(), liveID, "hello", nil); perr != nil || reason != StopEndTurn {
				t.Errorf("live Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
				return
			}
		}
	}()

	for _, id := range loadIDs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if lerr := m.LoadSession(context.Background(), id, cwd); lerr != nil {
				t.Errorf("LoadSession(%s) error: %v", id, lerr)
				return
			}
			if reason, perr := m.Prompt(context.Background(), id, "next", nil); perr != nil || reason != StopEndTurn {
				t.Errorf("loaded Prompt(%s) = (%q, %v), want (%q, nil)", id, reason, perr, StopEndTurn)
			}
		}()
	}

	wg.Wait()

	for _, id := range loadIDs {
		env := readEnvelope(t, sessionFilePath(dir, id))
		// restored 3 + user + assistant
		if len(env.Messages) != len(sampleMessages())+2 {
			t.Errorf("session %s saved messages = %d, want %d", id, len(env.Messages), len(sampleMessages())+2)
		}
	}
}
