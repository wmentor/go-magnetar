package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loaderBackend is a fakeBackend that also implements the optional
// SessionLoader extension with configurable behavior.
type loaderBackend struct {
	*fakeBackend

	mu         sync.Mutex
	msgs       []ReplayMessage
	loadErr    error
	msgsErr    error
	loaded     []string // sessionIDs passed to LoadSession
	loadedCwds []string // canonical cwds passed to LoadSession
}

func newLoaderBackend() *loaderBackend {
	return &loaderBackend{fakeBackend: newFakeBackend()}
}

func (b *loaderBackend) LoadSession(_ context.Context, sessionID, cwd string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.loaded = append(b.loaded, sessionID)
	b.loadedCwds = append(b.loadedCwds, cwd)

	return b.loadErr
}

func (b *loaderBackend) SessionMessages(sessionID string) ([]ReplayMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.msgsErr != nil {
		return nil, b.msgsErr
	}

	// Mirror the real backend contract: only loaded sessions have history.
	for _, id := range b.loaded {
		if id == sessionID && b.loadErr == nil {
			return b.msgs, nil
		}
	}

	return nil, ErrUnknownSession
}

// loadLine builds a session/load request line with the given id and params.
func loadLine(t *testing.T, rpcID int, sessionID, cwd string) string {
	t.Helper()

	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"session/load","params":{"sessionId":%q,"cwd":%q,"mcpServers":[]}}`,
		rpcID, sessionID, cwd)
}

// updateProbe is a loosely typed session/update payload for assertions.
// Content stays raw because chunk updates carry an object while tool call
// updates carry an array of content blocks.
type updateProbe struct {
	SessionUpdate string          `json:"sessionUpdate"`
	Content       json.RawMessage `json:"content"`
	ToolCallID    string          `json:"toolCallId"`
	Title         string          `json:"title"`
	Kind          string          `json:"kind"`
	Status        string          `json:"status"`
	RawInput      json.RawMessage `json:"rawInput"`
}

// chunkText decodes the text of a chunk update's content object.
func chunkText(t *testing.T, probe updateProbe) string {
	t.Helper()

	require.NotEmpty(t, probe.Content)

	var content textContent

	require.NoError(t, json.Unmarshal(probe.Content, &content))

	return content.Text
}

// probeUpdates decodes every session/update notification for the session
// into updateProbe values, preserving stream order.
func probeUpdates(t *testing.T, msgs []decodedMsg, sessionID string) []updateProbe {
	t.Helper()

	var probes []updateProbe

	for _, up := range updates(t, msgs, sessionID) {
		raw, ok := up.Update.(json.RawMessage)
		require.True(t, ok)

		var probe updateProbe

		require.NoError(t, json.Unmarshal(raw, &probe))
		probes = append(probes, probe)
	}

	return probes
}

func TestServeLoadCapability(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		backend func() SessionBackend
		want    bool
	}{
		{
			name:    "plain backend keeps loadSession false",
			backend: func() SessionBackend { return newFakeBackend() },
			want:    false,
		},
		{
			name:    "loader backend advertises loadSession true",
			backend: func() SessionBackend { return newLoaderBackend() },
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}`+"\n", tt.backend())
			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)

			var result initializeResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			assert.Equal(t, tt.want, result.AgentCapabilities.LoadSession)
		})
	}
}

func TestServeLoadUnsupportedBackend(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "session/load on plain backend is method not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			line := loadLine(t, 1, uuid.NewString(), t.TempDir())
			msgs := runServe(t, line+"\n", newFakeBackend())
			resp := findByID(t, msgs, 1)
			require.NotNil(t, resp.Error)
			assert.Equal(t, codeMethodNotFound, resp.Error.Code)
		})
	}
}

func TestServeLoadValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		sessionID string // "valid" is replaced with a fresh UUID
		cwd       string // "tmp" is replaced with t.TempDir()
		rawParams string // when set, replaces the whole params object
		wantCode  int
	}{
		{
			name:      "empty sessionId",
			sessionID: "",
			cwd:       "tmp",
			wantCode:  codeInvalidParams,
		},
		{
			name:      "non-uuid sessionId",
			sessionID: "not-a-uuid",
			cwd:       "tmp",
			wantCode:  codeInvalidParams,
		},
		{
			name:      "path traversal sessionId",
			sessionID: "../evil",
			cwd:       "tmp",
			wantCode:  codeInvalidParams,
		},
		{
			name:      "non-canonical uuid sessionId",
			sessionID: "123E4567E89B12D3A456426614174000",
			cwd:       "tmp",
			wantCode:  codeInvalidParams,
		},
		{
			name:      "urn uuid form rejected",
			sessionID: "urn:uuid:123e4567-e89b-12d3-a456-426614174000",
			cwd:       "tmp",
			wantCode:  codeInvalidParams,
		},
		{
			name:      "missing cwd",
			sessionID: "valid",
			cwd:       "",
			wantCode:  codeInvalidParams,
		},
		{
			name:      "non-existent cwd",
			sessionID: "valid",
			cwd:       "no-such-dir",
			wantCode:  codeInvalidParams,
		},
		{
			name:      "malformed params",
			rawParams: `"oops"`,
			wantCode:  codeInvalidParams,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			cwd := tt.cwd

			switch cwd {
			case "tmp":
				cwd = t.TempDir()
			case "no-such-dir":
				cwd = filepath.Join(t.TempDir(), "missing")
			}

			sessionID := tt.sessionID
			if sessionID == "valid" {
				sessionID = uuid.NewString()
			}

			line := loadLine(t, 1, sessionID, cwd)
			if tt.rawParams != "" {
				line = `{"jsonrpc":"2.0","id":1,"method":"session/load","params":` + tt.rawParams + `}`
			}

			msgs := runServe(t, line+"\n", backend)
			resp := findByID(t, msgs, 1)
			require.NotNil(t, resp.Error)
			assert.Equal(t, tt.wantCode, resp.Error.Code)

			// Invalid params must never reach the backend loader.
			backend.mu.Lock()
			assert.Empty(t, backend.loaded)
			backend.mu.Unlock()

			// No replay notifications on validation failure.
			assert.Empty(t, updates(t, msgs, sessionID))
		})
	}
}

func TestServeLoadReplayOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msgs []ReplayMessage
		want []string // expected sessionUpdate kinds in stream order
	}{
		{
			name: "user and assistant chunks replayed in order",
			msgs: []ReplayMessage{
				{Role: "user", Content: "question"},
				{Role: "assistant", Content: "answer"},
				{Role: "user", Content: "follow-up"},
				{Role: "assistant", Content: "final"},
			},
			want: []string{"user_message_chunk", "agent_message_chunk", "user_message_chunk", "agent_message_chunk"},
		},
		{
			name: "system messages skipped",
			msgs: []ReplayMessage{
				{Role: "system", Content: "system prompt"},
				{Role: "user", Content: "question"},
				{Role: "system", Content: "ignored"},
				{Role: "assistant", Content: "answer"},
			},
			want: []string{"user_message_chunk", "agent_message_chunk"},
		},
		{
			name: "empty content chunks skipped",
			msgs: []ReplayMessage{
				{Role: "user", Content: ""},
				{Role: "assistant", Content: ""},
				{Role: "user", Content: "only text"},
			},
			want: []string{"user_message_chunk"},
		},
		{
			name: "empty history replays nothing",
			msgs: nil,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			backend.msgs = tt.msgs
			sessionID := uuid.NewString()

			msgs := runServe(t, loadLine(t, 1, sessionID, t.TempDir())+"\n", backend)
			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)
			assert.JSONEq(t, `{}`, string(resp.Result))

			probes := probeUpdates(t, msgs, sessionID)

			var kinds []string

			for _, probe := range probes {
				kinds = append(kinds, probe.SessionUpdate)
			}

			assert.Equal(t, tt.want, kinds)

			// All replay notifications must precede the session/load response.
			respIdx := -1

			for i, msg := range msgs {
				if string(msg.ID) == "1" {
					respIdx = i
				}
			}

			require.GreaterOrEqual(t, respIdx, 0)

			for i, msg := range msgs {
				if msg.Method == "session/update" {
					assert.Less(t, i, respIdx, "replay notification must precede the response")
				}
			}

			// Chunk texts match the stored content in order.
			var texts []string

			for _, probe := range probes {
				if probe.SessionUpdate == "user_message_chunk" || probe.SessionUpdate == "agent_message_chunk" {
					texts = append(texts, chunkText(t, probe))
				}
			}

			var wantTexts []string

			for _, msg := range tt.msgs {
				if msg.Role != "system" && msg.Content != "" {
					wantTexts = append(wantTexts, msg.Content)
				}
			}

			assert.Equal(t, wantTexts, texts)
		})
	}
}

func TestServeLoadToolReplay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "tool calls replayed as completed pairs with tool results"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			backend.msgs = []ReplayMessage{
				{Role: "user", Content: "read the file"},
				{
					Role: "assistant",
					ToolCalls: []ReplayToolCall{
						{ID: "call-1", Name: "file_read", Arguments: `{"filename":"a.md"}`},
					},
				},
				{Role: "tool", ToolCallID: "call-1", Content: `{"status":"OK","result":"file body"}`},
				{Role: "assistant", Content: "here is the file"},
			}

			sessionID := uuid.NewString()
			msgs := runServe(t, loadLine(t, 1, sessionID, t.TempDir())+"\n", backend)
			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)

			probes := probeUpdates(t, msgs, sessionID)
			require.Len(t, probes, 5)

			assert.Equal(t, "user_message_chunk", probes[0].SessionUpdate)

			// tool_call announcement: completed, titled, with raw input and kind.
			assert.Equal(t, "tool_call", probes[1].SessionUpdate)
			assert.Equal(t, "call-1", probes[1].ToolCallID)
			assert.Equal(t, "file_read", probes[1].Title)
			assert.Equal(t, "read", probes[1].Kind)
			assert.Equal(t, "completed", probes[1].Status)
			assert.JSONEq(t, `{"filename":"a.md"}`, string(probes[1].RawInput))

			// Immediate completed update reuses id and title.
			assert.Equal(t, "tool_call_update", probes[2].SessionUpdate)
			assert.Equal(t, "call-1", probes[2].ToolCallID)
			assert.Equal(t, "file_read", probes[2].Title)
			assert.Equal(t, "completed", probes[2].Status)

			// Tool result correlated by ToolCallID with extracted output text.
			assert.Equal(t, "tool_call_update", probes[3].SessionUpdate)
			assert.Equal(t, "call-1", probes[3].ToolCallID)
			assert.Equal(t, "completed", probes[3].Status)

			var toolContent []toolCallContent

			require.NoError(t, json.Unmarshal(probes[3].Content, &toolContent))
			require.Len(t, toolContent, 1)
			assert.Equal(t, "file body", toolContent[0].Content.Text)

			assert.Equal(t, "agent_message_chunk", probes[4].SessionUpdate)
			assert.Equal(t, "here is the file", chunkText(t, probes[4]))
		})
	}
}

func TestServeLoadBackendErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		loadErr  error
		msgsErr  error
		wantCode int
	}{
		{
			name:     "unknown session is invalid params",
			loadErr:  fmt.Errorf("backend: %w", ErrUnknownSession),
			wantCode: codeInvalidParams,
		},
		{
			name:     "busy session is invalid params",
			loadErr:  fmt.Errorf("backend: %w", ErrSessionBusy),
			wantCode: codeInvalidParams,
		},
		{
			name:     "invalid session id is invalid params",
			loadErr:  fmt.Errorf("backend: %w", ErrInvalidSessionID),
			wantCode: codeInvalidParams,
		},
		{
			name:     "other load failure is internal error",
			loadErr:  io.ErrClosedPipe,
			wantCode: codeInternalError,
		},
		{
			name:     "history read failure is internal error",
			msgsErr:  io.ErrUnexpectedEOF,
			wantCode: codeInternalError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			backend.loadErr = tt.loadErr
			backend.msgsErr = tt.msgsErr
			sessionID := uuid.NewString()
			cwd := t.TempDir()

			// A failed load must leave no guard behind: a subsequent fs read
			// for the same session must be rejected as unknown.
			input := loadLine(t, 1, sessionID, cwd) + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"` + sessionID + `","path":"a.txt"}}` + "\n"

			msgs := runServe(t, input, backend)
			resp := findByID(t, msgs, 1)
			require.NotNil(t, resp.Error)
			assert.Equal(t, tt.wantCode, resp.Error.Code)

			fsResp := findByID(t, msgs, 2)
			require.NotNil(t, fsResp.Error, "failed load must not register a session guard")
			assert.Equal(t, codeInvalidParams, fsResp.Error.Code)

			// No replay notifications on failure.
			assert.Empty(t, updates(t, msgs, sessionID))
		})
	}
}

func TestServeLoadLiveSessionReplaysAgain(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "idle live session is re-replayed without backend reload"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			backend.msgs = []ReplayMessage{{Role: "user", Content: "hello"}}
			cwd := t.TempDir()
			sessionID := uuid.NewString()

			input := loadLine(t, 1, sessionID, cwd) + "\n" + loadLine(t, 2, sessionID, cwd) + "\n"
			msgs := runServe(t, input, backend)

			require.Nil(t, findByID(t, msgs, 1).Error)

			// The second load succeeds: session/load is idempotent for an
			// idle live session and replays the history again.
			resp := findByID(t, msgs, 2)
			require.Nil(t, resp.Error)
			assert.JSONEq(t, `{}`, string(resp.Result))

			// The backend loader was invoked exactly once (the initial
			// load); the re-replay reads history without reloading.
			backend.mu.Lock()
			assert.Equal(t, []string{sessionID}, backend.loaded)
			backend.mu.Unlock()

			// Both loads replayed the full history: two user chunks.
			ups := updates(t, msgs, sessionID)
			assert.Len(t, ups, 2)

			// The session stays usable after the re-load.
			input = loadLine(t, 1, sessionID, cwd) + "\n" +
				loadLine(t, 2, sessionID, cwd) + "\n" +
				`{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"` + sessionID +
				`","prompt":[{"type":"text","text":"again"}]}}` + "\n"
			msgs = runServe(t, input, backend)
			require.Nil(t, findByID(t, msgs, 3).Error)
		})
	}
}

func TestServeLoadLiveSessionHistoryError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "history read failure on re-load is internal error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			backend.msgs = []ReplayMessage{{Role: "user", Content: "hello"}}
			cwd := t.TempDir()
			sessionID := uuid.NewString()

			// The first load succeeds; history reads fail afterwards, so
			// the re-load of the live session fails without touching it.
			input := loadLine(t, 1, sessionID, cwd) + "\n"

			pr, pw := io.Pipe()

			var out syncBuffer

			errCh := make(chan error, 1)

			go func() {
				errCh <- Serve(context.Background(), pr, &out, backend, "v")
			}()

			fmt.Fprintln(pw, input)

			require.Eventually(t, func() bool {
				for _, msg := range decodeMessages(t, out.String()) {
					if string(msg.ID) == "1" {
						return true
					}
				}

				return false
			}, 2*time.Second, 10*time.Millisecond)

			backend.mu.Lock()
			backend.msgsErr = io.ErrUnexpectedEOF
			backend.mu.Unlock()

			fmt.Fprintln(pw, loadLine(t, 2, sessionID, cwd))
			pw.Close()
			require.NoError(t, <-errCh)

			msgs := decodeMessages(t, out.String())
			resp := findByID(t, msgs, 2)
			require.NotNil(t, resp.Error)
			assert.Equal(t, codeInternalError, resp.Error.Code)

			// No second replay on failure.
			assert.Len(t, updates(t, msgs, sessionID), 1)
		})
	}
}

func TestServeLoadRegistersGuard(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "prompt and fs work after load"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			backend.msgs = []ReplayMessage{
				{Role: "user", Content: "old question"},
				{Role: "assistant", Content: "old answer"},
			}

			cwd := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(cwd, "a.txt"), []byte("file body"), 0o600))
			sessionID := uuid.NewString()

			input := loadLine(t, 1, sessionID, cwd) + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"` + sessionID +
				`","prompt":[{"type":"text","text":"new question"}]}}` + "\n" +
				`{"jsonrpc":"2.0","id":3,"method":"fs/read_text_file","params":{"sessionId":"` + sessionID + `","path":"a.txt"}}` + "\n"

			msgs := runServe(t, input, backend)

			require.Nil(t, findByID(t, msgs, 1).Error)

			promptResp := findByID(t, msgs, 2)
			require.Nil(t, promptResp.Error, "prompt must reach the backend after load")

			var promptResult sessionPromptResult

			require.NoError(t, json.Unmarshal(promptResp.Result, &promptResult))
			assert.Equal(t, "end_turn", promptResult.StopReason)

			backend.mu.Lock()
			assert.Equal(t, []string{"new question"}, backend.prompts)
			backend.mu.Unlock()

			fsResp := findByID(t, msgs, 3)
			require.Nil(t, fsResp.Error)

			var fsResult fsReadResult

			require.NoError(t, json.Unmarshal(fsResp.Result, &fsResult))
			assert.Equal(t, "file body", fsResult.Content)
		})
	}
}

func TestServeLoadCwdCanonicalization(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "symlinked cwd is resolved before reaching the backend"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base := t.TempDir()
			realDir := filepath.Join(base, "real")
			require.NoError(t, os.Mkdir(realDir, 0o755))

			link := filepath.Join(base, "link")
			require.NoError(t, os.Symlink(realDir, link))

			backend := newLoaderBackend()
			sessionID := uuid.NewString()

			msgs := runServe(t, loadLine(t, 1, sessionID, link)+"\n", backend)
			require.Nil(t, findByID(t, msgs, 1).Error)

			// EvalSymlinks may also resolve platform prefixes (e.g. /var ->
			// /private/var on macOS), so compare against the resolved real dir.
			wantCwd, err := filepath.EvalSymlinks(realDir)
			require.NoError(t, err)

			backend.mu.Lock()
			require.Len(t, backend.loadedCwds, 1)
			assert.Equal(t, wantCwd, backend.loadedCwds[0])
			backend.mu.Unlock()
		})
	}
}

func TestReplayToolKind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tool string
		want string
	}{
		{name: "file_read is read", tool: "file_read", want: "read"},
		{name: "edit is edit", tool: "edit", want: "edit"},
		{name: "exec is execute", tool: "exec", want: "execute"},
		{name: "web_search is search", tool: "web_search", want: "search"},
		{name: "gopls prefix is search", tool: "gopls_go_definition", want: "search"},
		{name: "github prefix is fetch", tool: "github_repo", want: "fetch"},
		{name: "agent prefix is think", tool: "agent_explorer", want: "think"},
		{name: "unknown tool is other", tool: "mystery", want: "other"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, replayToolKind(tt.tool))
		})
	}
}

func TestReplayToolOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		output string
		want   string
	}{
		{name: "tool response result extracted", output: `{"status":"OK","result":"body"}`, want: "body"},
		{name: "plain text forwarded as-is", output: "sub-agent answer", want: "sub-agent answer"},
		{name: "json without status forwarded as-is", output: `{"foo":"bar"}`, want: `{"foo":"bar"}`},
		{name: "empty output", output: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, replayToolOutput(tt.output))
		})
	}
}

func TestReplayRawInputAndLocations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		args          string
		wantRawNil    bool
		wantLocations []string
	}{
		{name: "valid json with filename", args: `{"filename":"a.md"}`, wantLocations: []string{"a.md"}},
		{name: "valid json without paths", args: `{"query":"x"}`},
		{name: "invalid json", args: `{oops`, wantRawNil: true},
		{name: "empty args", args: "", wantRawNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			raw := replayRawInput(tt.args)
			if tt.wantRawNil {
				assert.Nil(t, raw)
			} else {
				assert.JSONEq(t, tt.args, string(raw))
			}

			assert.Equal(t, tt.wantLocations, replayToolLocations(tt.args))
		})
	}
}

// TestServeLoadInFlightPromptRejected verifies that session/load cannot
// replace a session while its prompt is in flight.
func TestServeLoadInFlightPromptRejected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "load during in-flight prompt is rejected"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			sessionID := uuid.NewString()
			cwd := t.TempDir()

			started := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once

			backend.promptFn = func(_ context.Context, _ string, _ string, _ NotifyFunc) (string, error) {
				once.Do(func() { close(started) })
				<-release

				return "end_turn", nil
			}

			pr, pw := io.Pipe()

			var out syncBuffer

			errCh := make(chan error, 1)

			go func() {
				errCh <- Serve(context.Background(), pr, &out, backend, "v")
			}()

			fmt.Fprintln(pw, loadLine(t, 1, sessionID, cwd))
			fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"`+sessionID+
				`","prompt":[{"type":"text","text":"go"}]}}`)

			<-started

			fmt.Fprintln(pw, loadLine(t, 3, sessionID, cwd))

			// Wait for the load rejection to appear while the prompt is blocked.
			require.Eventually(t, func() bool {
				for _, msg := range decodeMessages(t, out.String()) {
					if string(msg.ID) == "3" {
						return true
					}
				}

				return false
			}, 2*time.Second, 10*time.Millisecond)

			resp := findByID(t, decodeMessages(t, out.String()), 3)
			require.NotNil(t, resp.Error)
			assert.Equal(t, codeInvalidParams, resp.Error.Code)
			assert.Contains(t, resp.Error.Message, ErrSessionBusy.Error())

			close(release)
			pw.Close()
			require.NoError(t, <-errCh)

			// The backend loader was invoked exactly once (the initial load).
			backend.mu.Lock()
			assert.Equal(t, []string{sessionID}, backend.loaded)
			backend.mu.Unlock()
		})
	}
}
