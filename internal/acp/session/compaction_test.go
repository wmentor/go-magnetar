package session

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/config"
)

// newCompactionTestManager builds a store-backed Manager whose config forces
// compaction on every prompt after the first (compact.threshold: 1) and whose
// fake LLM answers summarization requests with a canned summary.
func newCompactionTestManager(t *testing.T) (*Manager, string) {
	t.Helper()

	// newStoreTestManager returns the sessions dir (<configDir>/acp-sessions).
	m, client, sessionsDir := newStoreTestManager(t)

	cfgPath := filepath.Join(filepath.Dir(sessionsDir), "config.yml")
	yaml := "version: \"1.0\"\nprofile: default\nprofiles:\n  default:\n    llm:\n      model: gpt-test\ncompact:\n  mode: soft\n  threshold: 1\n  save_tail: 1\n"
	if err := os.WriteFile(cfgPath, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	m.state.Config = cfg

	client.mu.Lock()
	client.resp = func(req *http.Request) (*http.Response, error) {
		var payload openai.ChatCompletionRequest
		if err := json.NewDecoder(req.Body).Decode(&payload); err == nil &&
			len(payload.Messages) > 0 &&
			strings.Contains(payload.Messages[0].Content, "conversation summarizer") {
			return jsonResponse(`{"choices":[{"message":{"role":"assistant","content":"condensed summary"}}]}`), nil
		}
		return jsonResponse(finalAnswerJSON), nil
	}
	client.mu.Unlock()

	return m, sessionsDir
}

// TestCompactionKeepsPersistedFullHistory verifies that automatic compaction
// shrinks only the agent working context while the persisted session file
// keeps the complete conversation, and that the client is notified.
func TestCompactionKeepsPersistedFullHistory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		withNotify bool
	}{
		{name: "with notify callback", withNotify: true},
		{name: "nil notify tolerated", withNotify: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, dir := newCompactionTestManager(t)

			id, err := m.NewSession(t.Context(), t.TempDir())
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}

			var (
				mu       sync.Mutex
				compacts []acp.NotifyEvent
			)
			var notify acp.NotifyFunc
			if tt.withNotify {
				notify = func(ev acp.NotifyEvent) {
					if ev.Kind == acp.KindCompaction {
						mu.Lock()
						compacts = append(compacts, ev)
						mu.Unlock()
					}
				}
			}

			// Three prompts: with threshold 1 and save_tail 1 the third
			// prompt compacts [user, assistant, user] into a summary while
			// preserving the trailing assistant message.
			for _, text := range []string{"first question", "second question", "third question"} {
				if reason, perr := m.Prompt(t.Context(), id, text, notify); perr != nil || reason != StopEndTurn {
					t.Fatalf("Prompt(%q) = (%q, %v)", text, reason, perr)
				}
			}

			m.mu.Lock()
			s := m.sessions[id]
			m.mu.Unlock()

			working := s.agent.Messages()
			full := s.agent.FullMessages()

			// Working context: [system, summary, assistant, user("third
			// question"), assistant] = 5 — compacted.
			if len(working) != 5 {
				t.Fatalf("working context length = %d, want 5 (compacted)", len(working))
			}
			if working[1].Content != "condensed summary" {
				t.Errorf("working[1] = %q, want the compaction summary", working[1].Content)
			}

			// Full log: system + (user + assistant) * 3 = 7, uncompacted.
			if len(full) != 7 {
				t.Fatalf("full log length = %d, want 7", len(full))
			}
			if full[1].Content != "first question" || full[3].Content != "second question" || full[5].Content != "third question" {
				t.Errorf("full log lost user messages: %+v", full)
			}

			// Persisted file must mirror the full log, not the working context.
			env := readEnvelope(t, sessionFilePath(dir, id))
			if len(env.Messages) != len(full) {
				t.Fatalf("persisted messages = %d, want %d", len(env.Messages), len(full))
			}
			for i, want := range full {
				if env.Messages[i].Role != want.Role || env.Messages[i].Content != want.Content {
					t.Errorf("persisted message %d = %+v, want %+v", i, env.Messages[i], want)
				}
			}

			mu.Lock()
			gotCompacts := len(compacts)
			var ev acp.NotifyEvent
			if gotCompacts > 0 {
				ev = compacts[0]
			}
			mu.Unlock()

			if tt.withNotify {
				// Compaction may fire on both prompts: the estimate-based
				// fallback can already trigger on prompt 1 (system prompt
				// tokens count towards the threshold of 1).
				if gotCompacts < 1 {
					t.Fatalf("compaction notifications = %d, want at least 1", gotCompacts)
				}
				if ev.Text == "" || ev.Meta["compaction"] == nil {
					t.Errorf("compaction event missing text/meta: %+v", ev)
				}
			}
		})
	}
}

// TestReplayUsesFullLogAfterCompaction verifies that session/load replay
// reads the archival full log so no orphan tool_call_update can be emitted
// for a tool call swallowed by compaction.
func TestReplayUsesFullLogAfterCompaction(t *testing.T) {
	t.Parallel()

	m, dir := newCompactionTestManager(t)

	cwd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("eval symlinks: %v", err)
	}

	id, err := m.NewSession(t.Context(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	for _, text := range []string{"first question", "second question"} {
		if reason, perr := m.Prompt(t.Context(), id, text, nil); perr != nil || reason != StopEndTurn {
			t.Fatalf("Prompt(%q) = (%q, %v)", text, reason, perr)
		}
	}

	// Evict the live session by loading it under a fresh manager from disk.
	m2, _ := newCompactionTestManager(t)
	// Point the second manager's store at the first manager's sessions dir.
	m2.store = newStore(dir)

	if err := m2.LoadSession(t.Context(), id, cwd); err != nil {
		t.Fatalf("LoadSession error: %v", err)
	}

	replay, err := m2.SessionMessages(id)
	if err != nil {
		t.Fatalf("SessionMessages error: %v", err)
	}

	// The replay must contain both original user questions, not the summary.
	var users []string
	for _, rm := range replay {
		if rm.Role == openai.ChatMessageRoleUser {
			users = append(users, rm.Content)
		}
	}
	if len(users) != 2 || users[0] != "first question" || users[1] != "second question" {
		t.Errorf("replayed user messages = %v, want both original questions", users)
	}
	for _, rm := range replay {
		if strings.Contains(rm.Content, "condensed summary") {
			t.Errorf("replay contains the compaction summary, want the full history")
		}
	}
}

// TestCompactionNotifyKindConstant guards the public contract string.
func TestCompactionNotifyKindConstant(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "compaction kind", got: acp.KindCompaction, want: "compaction"},
		{name: "session info kind", got: acp.KindSessionInfoUpdate, want: "session_info_update"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.got != tt.want {
				t.Errorf("kind = %q, want %q", tt.got, tt.want)
			}
		})
	}
}
