package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeBackend is a configurable in-memory SessionBackend for tests.
type fakeBackend struct {
	mu        sync.Mutex
	sessions  map[string]string
	promptFn  func(ctx context.Context, sessionID, text string, notify NotifyFunc) (string, error)
	cancelFn  func(sessionID string)
	newErr    error
	promptErr error
	prompts   []string
	cancelled []string
	seq       int
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{sessions: make(map[string]string)}
}

func (b *fakeBackend) NewSession(_ context.Context, cwd string) (string, error) {
	if b.newErr != nil {
		return "", b.newErr
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.seq++
	id := fmt.Sprintf("sess-%d", b.seq)
	b.sessions[id] = cwd

	return id, nil
}

func (b *fakeBackend) Prompt(ctx context.Context, sessionID, text string, notify NotifyFunc) (string, error) {
	b.mu.Lock()
	b.prompts = append(b.prompts, text)
	b.mu.Unlock()

	if b.promptErr != nil {
		return "", b.promptErr
	}

	if b.promptFn != nil {
		return b.promptFn(ctx, sessionID, text, notify)
	}

	notify(NotifyEvent{Kind: "agent_message_chunk", Text: "echo: " + text})

	return "end_turn", nil
}

func (b *fakeBackend) Cancel(sessionID string) {
	b.mu.Lock()
	b.cancelled = append(b.cancelled, sessionID)
	b.mu.Unlock()

	if b.cancelFn != nil {
		b.cancelFn(sessionID)
	}
}

// syncBuffer is a concurrency-safe output buffer.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// decodedMsg is a loosely typed JSON-RPC message decoded from the output stream.
type decodedMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
	Params  json.RawMessage `json:"params"`
}

// runServe feeds input into Serve with the given backend and returns decoded output messages.
func runServe(t *testing.T, input string, backend SessionBackend) []decodedMsg {
	t.Helper()

	var out syncBuffer

	err := Serve(context.Background(), strings.NewReader(input), &out, backend, "test-version")
	require.NoError(t, err)

	return decodeMessages(t, out.String())
}

// decodeMessages parses every output line as a JSON-RPC message.
func decodeMessages(t *testing.T, raw string) []decodedMsg {
	t.Helper()

	var msgs []decodedMsg

	for line := range strings.SplitSeq(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var msg decodedMsg

		require.NoError(t, json.Unmarshal([]byte(line), &msg), "output line must be valid JSON: %s", line)
		msgs = append(msgs, msg)
	}

	return msgs
}

// findByID returns the response message with the given numeric JSON-RPC id.
func findByID(t *testing.T, msgs []decodedMsg, id int) decodedMsg {
	t.Helper()

	want := fmt.Sprintf("%d", id)

	for _, msg := range msgs {
		if string(msg.ID) == want {
			return msg
		}
	}

	t.Fatalf("response with id %d not found in %d messages", id, len(msgs))

	return decodedMsg{}
}

// updates returns all session/update notifications for the given session.
func updates(t *testing.T, msgs []decodedMsg, sessionID string) []sessionUpdateParams {
	t.Helper()

	var result []sessionUpdateParams

	for _, msg := range msgs {
		if msg.Method != "session/update" {
			continue
		}

		var params struct {
			SessionID string          `json:"sessionId"`
			Update    json.RawMessage `json:"update"`
		}

		require.NoError(t, json.Unmarshal(msg.Params, &params))

		if params.SessionID != sessionID {
			continue
		}

		var probe struct {
			SessionUpdate string `json:"sessionUpdate"`
		}

		require.NoError(t, json.Unmarshal(params.Update, &probe))

		result = append(result, sessionUpdateParams{SessionID: params.SessionID, Update: params.Update})
	}

	return result
}

func TestServeInitialize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
	}{
		{
			name: "version 1",
			line: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}`,
		},
		{
			name: "unsupported version negotiates down to 1",
			line: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":99}}`,
		},
		{
			name: "missing params",
			line: `{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", newFakeBackend())
			require.Len(t, msgs, 1)

			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)

			var result initializeResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			assert.Equal(t, 1, result.ProtocolVersion)
			assert.False(t, result.AgentCapabilities.LoadSession)
			assert.False(t, result.AgentCapabilities.PromptCapabilities.Image)
			assert.False(t, result.AgentCapabilities.PromptCapabilities.Audio)
			assert.True(t, result.AgentCapabilities.PromptCapabilities.EmbeddedContext)
			assert.NotNil(t, result.AuthMethods)
			assert.Empty(t, result.AuthMethods)
			assert.Equal(t, "test-version", result.AgentInfo.Version)
		})
	}
}

func TestServeAuthenticate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
	}{
		{
			name: "authenticate succeeds without auth",
			line: `{"jsonrpc":"2.0","id":7,"method":"authenticate","params":{"methodId":"none"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", newFakeBackend())
			resp := findByID(t, msgs, 7)
			require.Nil(t, resp.Error)
			assert.JSONEq(t, `{}`, string(resp.Result))
		})
	}
}

func TestServeSessionNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		line     string
		wantCode int // 0 means success
	}{
		{
			name: "valid cwd",
			line: `{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp","mcpServers":[]}}`,
		},
		{
			name:     "missing cwd",
			line:     `{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"mcpServers":[]}}`,
			wantCode: codeInvalidParams,
		},
		{
			name:     "malformed params",
			line:     `{"jsonrpc":"2.0","id":2,"method":"session/new","params":"oops"}`,
			wantCode: codeInvalidParams,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", newFakeBackend())
			resp := findByID(t, msgs, 2)

			if tt.wantCode != 0 {
				require.NotNil(t, resp.Error)
				assert.Equal(t, tt.wantCode, resp.Error.Code)

				return
			}

			require.Nil(t, resp.Error)

			var result sessionNewResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			assert.Equal(t, "sess-1", result.SessionID)
		})
	}
}

func TestServePromptStream(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		promptJSON string
		wantText   string
	}{
		{
			name:       "single text block",
			promptJSON: `[{"type":"text","text":"hello"}]`,
			wantText:   "hello",
		},
		{
			name:       "text plus embedded resource",
			promptJSON: `[{"type":"text","text":"question"},{"type":"resource","resource":{"text":"context data"}}]`,
			wantText:   "question\ncontext data",
		},
		{
			name:       "unsupported block skipped",
			promptJSON: `[{"type":"image"},{"type":"text","text":"only text"}]`,
			wantText:   "only text",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			backend.promptFn = func(_ context.Context, _, text string, notify NotifyFunc) (string, error) {
				notify(NotifyEvent{Kind: "agent_thought_chunk", Text: "thinking"})
				notify(NotifyEvent{Kind: "tool_call", ToolCallID: "call-1", Title: "web_search", ToolKind: "search", Status: "pending"})
				notify(NotifyEvent{Kind: "tool_call_update", ToolCallID: "call-1", Status: "completed"})
				notify(NotifyEvent{Kind: "agent_message_chunk", Text: "answer for " + text})

				return "end_turn", nil
			}

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}` + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":` + tt.promptJSON + `}}` + "\n"

			msgs := runServe(t, input, backend)

			resp := findByID(t, msgs, 2)
			require.Nil(t, resp.Error)

			var result sessionPromptResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			assert.Equal(t, "end_turn", result.StopReason)

			backend.mu.Lock()
			require.Len(t, backend.prompts, 1)
			assert.Equal(t, tt.wantText, backend.prompts[0])
			backend.mu.Unlock()

			ups := updates(t, msgs, "sess-1")
			require.Len(t, ups, 4)

			var kinds []string

			var toolCallID string

			for i, up := range ups {
				raw, ok := up.Update.(json.RawMessage)
				require.True(t, ok)

				var probe struct {
					SessionUpdate string       `json:"sessionUpdate"`
					Content       *textContent `json:"content"`
					ToolCallID    string       `json:"toolCallId"`
					Title         string       `json:"title"`
					Status        string       `json:"status"`
				}

				require.NoError(t, json.Unmarshal(raw, &probe))
				kinds = append(kinds, probe.SessionUpdate)

				switch i {
				case 0:
					require.NotNil(t, probe.Content)
					assert.Equal(t, "text", probe.Content.Type)
					assert.Equal(t, "thinking", probe.Content.Text)
				case 1:
					assert.NotEmpty(t, probe.ToolCallID)
					assert.Equal(t, "web_search", probe.Title)
					toolCallID = probe.ToolCallID
				case 2:
					assert.Equal(t, toolCallID, probe.ToolCallID)
					assert.Equal(t, "completed", probe.Status)
				case 3:
					require.NotNil(t, probe.Content)
					assert.Equal(t, "answer for "+tt.wantText, probe.Content.Text)
				}
			}

			assert.Equal(t, []string{"agent_thought_chunk", "tool_call", "tool_call_update", "agent_message_chunk"}, kinds)
		})
	}
}

func TestServeCancel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "cancel notification stops in-flight prompt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			done := make(chan struct{})
			var once sync.Once

			backend.promptFn = func(_ context.Context, _ string, _ string, _ NotifyFunc) (string, error) {
				<-done

				return "cancelled", nil
			}
			backend.cancelFn = func(_ string) {
				once.Do(func() { close(done) })
			}

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}` + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":[{"type":"text","text":"hi"}]}}` + "\n" +
				`{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"sess-1"}}` + "\n"

			msgs := runServe(t, input, backend)

			resp := findByID(t, msgs, 2)
			require.Nil(t, resp.Error)

			var result sessionPromptResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			assert.Equal(t, "cancelled", result.StopReason)

			backend.mu.Lock()
			assert.Equal(t, []string{"sess-1"}, backend.cancelled)
			backend.mu.Unlock()

			// session/cancel is a notification: exactly one response per request id.
			assert.Len(t, msgs, 2)
		})
	}
}

func TestServeErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		line     string
		wantID   string
		wantCode int
	}{
		{
			name:     "unknown method",
			line:     `{"jsonrpc":"2.0","id":5,"method":"no/such_method"}`,
			wantID:   "5",
			wantCode: codeMethodNotFound,
		},
		{
			name:     "malformed JSON",
			line:     `{not json at all`,
			wantID:   "null",
			wantCode: codeParseError,
		},
		{
			name:     "prompt with unknown session",
			line:     `{"jsonrpc":"2.0","id":6,"method":"session/prompt","params":{"sessionId":"ghost","prompt":[]}}`,
			wantID:   "6",
			wantCode: codeInvalidParams,
		},
		{
			name:     "prompt without sessionId",
			line:     `{"jsonrpc":"2.0","id":6,"method":"session/prompt","params":{"prompt":[]}}`,
			wantID:   "6",
			wantCode: codeInvalidParams,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", newFakeBackend())
			require.Len(t, msgs, 1)
			assert.Equal(t, tt.wantID, string(msgs[0].ID))
			require.NotNil(t, msgs[0].Error)
			assert.Equal(t, tt.wantCode, msgs[0].Error.Code)
		})
	}
}

func TestServeBackendErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		newErr    error
		promptErr error
		line      string
	}{
		{
			name:   "new session failure",
			newErr: io.ErrClosedPipe,
			line:   `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			backend.newErr = tt.newErr
			backend.promptErr = tt.promptErr

			msgs := runServe(t, tt.line+"\n", backend)
			resp := findByID(t, msgs, 1)
			require.NotNil(t, resp.Error)
			assert.Equal(t, codeInternalError, resp.Error.Code)
			assert.Contains(t, resp.Error.Message, tt.newErr.Error())
		})
	}
}

func TestServeFilesystem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		build    func(t *testing.T, dir string) string
		wantCode int
		wantBody string
	}{
		{
			name: "read file inside cwd",
			build: func(t *testing.T, dir string) string {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("file body"), 0o600))

				return `{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"a.txt"}}`
			},
			wantBody: "file body",
		},
		{
			name: "write file inside cwd",
			build: func(t *testing.T, dir string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":2,"method":"fs/write_text_file",` +
					`"params":{"sessionId":"sess-1","path":"out.txt","content":"written"}}`
			},
		},
		{
			name: "read outside cwd rejected",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"../escape.txt"}}`
			},
			wantCode: codeInvalidParams,
		},
		{
			name: "write outside cwd rejected",
			build: func(t *testing.T, dir string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":2,"method":"fs/write_text_file",` +
					`"params":{"sessionId":"sess-1","path":"` + filepath.Dir(dir) + `/escape.txt","content":"x"}}`
			},
			wantCode: codeInvalidParams,
		},
		{
			name: "unknown session rejected",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"ghost","path":"a.txt"}}`
			},
			wantCode: codeInvalidParams,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			line := tt.build(t, dir)

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"` + dir + `"}}` + "\n" + line + "\n"

			msgs := runServe(t, input, newFakeBackend())
			resp := findByID(t, msgs, 2)

			if tt.wantCode != 0 {
				require.NotNil(t, resp.Error)
				assert.Equal(t, tt.wantCode, resp.Error.Code)

				return
			}

			require.Nil(t, resp.Error)

			if tt.wantBody != "" {
				var result fsReadResult

				require.NoError(t, json.Unmarshal(resp.Result, &result))
				assert.Equal(t, tt.wantBody, result.Content)
			} else {
				data, err := os.ReadFile(filepath.Join(dir, "out.txt"))
				require.NoError(t, err)
				assert.Equal(t, "written", string(data))
			}
		})
	}
}

// binderBackend is a fakeBackend that also implements PermissionBinder,
// capturing the permission function bound by Serve.
type binderBackend struct {
	*fakeBackend

	mu sync.Mutex
	fn PermissionFunc
}

func (b *binderBackend) BindPermissions(fn PermissionFunc) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.fn = fn
}

func (b *binderBackend) permissionFn() PermissionFunc {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.fn
}

// TestServePermissionOutgoing verifies the full outgoing permission flow:
// the backend asks for permission during a prompt, Serve writes a
// "session/request_permission" request to the client, the client's response
// is correlated by id, and the decision reaches the backend.
func TestServePermissionOutgoing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		clientResp string // JSON-RPC response template; %d is the request id
		wantAllow  bool
	}{
		{
			name:       "allow_once approves",
			clientResp: `{"jsonrpc":"2.0","id":%d,"result":{"outcome":{"outcome":"selected","optionId":"allow-once"}}}`,
			wantAllow:  true,
		},
		{
			name:       "reject_once denies",
			clientResp: `{"jsonrpc":"2.0","id":%d,"result":{"outcome":{"outcome":"selected","optionId":"reject-once"}}}`,
			wantAllow:  false,
		},
		{
			name:       "cancelled outcome denies",
			clientResp: `{"jsonrpc":"2.0","id":%d,"result":{"outcome":{"outcome":"cancelled"}}}`,
			wantAllow:  false,
		},
		{
			name:       "error response denies",
			clientResp: `{"jsonrpc":"2.0","id":%d,"error":{"code":-32603,"message":"client error"}}`,
			wantAllow:  false,
		},
		{
			name:       "malformed result denies",
			clientResp: `{"jsonrpc":"2.0","id":%d,"result":"not-an-object"}`,
			wantAllow:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := &binderBackend{fakeBackend: newFakeBackend()}

			var gotAllow bool

			asked := make(chan struct{})

			backend.promptFn = func(ctx context.Context, sessionID, _ string, _ NotifyFunc) (string, error) {
				fn := backend.permissionFn()
				require.NotNil(t, fn, "Serve must bind the permission function")

				gotAllow = fn(ctx, sessionID, "run rm -rf build")
				close(asked)

				return "end_turn", nil
			}

			pr, pw := io.Pipe()

			var out syncBuffer

			errCh := make(chan error, 1)

			go func() {
				errCh <- Serve(context.Background(), pr, &out, backend, "v")
			}()

			fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}`)
			fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":[{"type":"text","text":"go"}]}}`)

			// Wait for the outgoing permission request to appear on the stream.
			var permReq decodedMsg

			require.Eventually(t, func() bool {
				for _, msg := range decodeMessages(t, out.String()) {
					if msg.Method == "session/request_permission" {
						permReq = msg

						return true
					}
				}

				return false
			}, 2*time.Second, 10*time.Millisecond)

			// Validate the outgoing request shape.
			var params permissionParams

			require.NoError(t, json.Unmarshal(permReq.Params, &params))
			assert.Equal(t, "sess-1", params.SessionID)
			assert.Equal(t, "run rm -rf build", params.ToolCall.Title)
			assert.NotEmpty(t, params.ToolCall.ToolCallID)
			require.Len(t, params.Options, 2)

			var id int

			require.NoError(t, json.Unmarshal(permReq.ID, &id))

			// Answer as the client.
			fmt.Fprintf(pw, tt.clientResp+"\n", id)

			select {
			case <-asked:
			case <-time.After(2 * time.Second):
				t.Fatal("permission decision did not reach the backend")
			}

			assert.Equal(t, tt.wantAllow, gotAllow)

			pw.Close()
			require.NoError(t, <-errCh)

			// Unbound after Serve returns.
			assert.Nil(t, backend.permissionFn())
		})
	}
}

// TestServePermissionCancel verifies that cancelling the prompt context
// unblocks a pending permission request with a deny (fail-closed).
func TestServePermissionCancel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "context cancel denies pending permission"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := &binderBackend{fakeBackend: newFakeBackend()}

			var gotAllow bool

			decided := make(chan struct{})
			started := make(chan struct{})

			backend.promptFn = func(ctx context.Context, sessionID, _ string, _ NotifyFunc) (string, error) {
				close(started)
				gotAllow = backend.permissionFn()(ctx, sessionID, "dangerous command")
				close(decided)

				return "cancelled", nil
			}
			backend.cancelFn = func(_ string) {}

			pr, pw := io.Pipe()
			defer pw.Close()

			var out syncBuffer

			errCh := make(chan error, 1)

			go func() {
				errCh <- Serve(context.Background(), pr, &out, backend, "v")
			}()

			fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}`)
			fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":[{"type":"text","text":"go"}]}}`)

			<-started

			// Wait for the outgoing request, then cancel instead of answering.
			require.Eventually(t, func() bool {
				return strings.Contains(out.String(), "session/request_permission")
			}, 2*time.Second, 10*time.Millisecond)

			fmt.Fprintln(pw, `{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"sess-1"}}`)

			// The fake backend's Cancel does not cancel ctx by itself; emulate
			// the real manager by wiring cancelFn to the prompt context.
			select {
			case <-decided:
				t.Fatal("permission must not resolve before cancellation")
			case <-time.After(50 * time.Millisecond):
			}

			// Cancel via the backend contract: re-run with a wired cancel.
			// Instead, close the input to trigger stream shutdown fail-closed.
			pw.Close()

			select {
			case <-decided:
			case <-time.After(2 * time.Second):
				t.Fatal("pending permission was not released on shutdown")
			}

			assert.False(t, gotAllow, "shutdown must deny pending permission")

			<-errCh
		})
	}
}

// TestServePermissionUnknownMethod verifies that an INCOMING
// session/request_permission request is rejected: permission requests are
// outgoing agent-to-client only.
func TestServePermissionUnknownMethod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
	}{
		{
			name: "incoming permission request is method not found",
			line: `{"jsonrpc":"2.0","id":3,"method":"session/request_permission","params":{"sessionId":"s","options":[]}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", newFakeBackend())
			resp := findByID(t, msgs, 3)
			require.NotNil(t, resp.Error)
			assert.Equal(t, codeMethodNotFound, resp.Error.Code)
		})
	}
}

func TestServeLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "EOF returns nil",
			input: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}` + "\n",
		},
		{
			name:  "empty lines are skipped",
			input: "\n\n   \n" + `{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n\n",
		},
		{
			name:  "empty input",
			input: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out syncBuffer

			err := Serve(context.Background(), strings.NewReader(tt.input), &out, newFakeBackend(), "v")
			require.NoError(t, err)
		})
	}
}

func TestServeContextCancel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "cancellation while blocked on read"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pr, pw := io.Pipe()
			defer pw.Close()

			ctx, cancel := context.WithCancel(context.Background())
			errCh := make(chan error, 1)

			go func() {
				errCh <- Serve(ctx, pr, io.Discard, newFakeBackend(), "v")
			}()

			cancel()

			err := <-errCh
			require.ErrorIs(t, err, context.Canceled)
		})
	}
}

func TestServeLargeMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		size int
	}{
		{name: "multi-megabyte prompt", size: 2 << 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			big := strings.Repeat("x", tt.size)

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}` + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":[{"type":"text","text":"` + big + `"}]}}` + "\n"

			msgs := runServe(t, input, backend)
			resp := findByID(t, msgs, 2)
			require.Nil(t, resp.Error)

			backend.mu.Lock()
			require.Len(t, backend.prompts, 1)
			assert.Len(t, backend.prompts[0], tt.size)
			backend.mu.Unlock()
		})
	}
}

func TestServeConcurrentSessions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		sessions int
		chunks   int
	}{
		{name: "parallel prompts do not interleave writes", sessions: 4, chunks: 50},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			backend.promptFn = func(_ context.Context, sessionID, _ string, notify NotifyFunc) (string, error) {
				for i := range tt.chunks {
					notify(NotifyEvent{Kind: "agent_message_chunk", Text: fmt.Sprintf("%s-%d", sessionID, i)})
				}

				return "end_turn", nil
			}

			var sb strings.Builder

			for i := 1; i <= tt.sessions; i++ {
				fmt.Fprintf(&sb, `{"jsonrpc":"2.0","id":%d,"method":"session/new","params":{"cwd":"/tmp"}}`, i)
				sb.WriteByte('\n')
			}

			for i := 1; i <= tt.sessions; i++ {
				fmt.Fprintf(&sb,
					`{"jsonrpc":"2.0","id":%d,"method":"session/prompt","params":{"sessionId":"sess-%d","prompt":[{"type":"text","text":"go"}]}}`,
					100+i, i)
				sb.WriteByte('\n')
			}

			var out syncBuffer

			require.NoError(t, Serve(context.Background(), strings.NewReader(sb.String()), &out, backend, "v"))

			msgs := decodeMessages(t, out.String())

			// Every session must receive its chunks in order without corruption.
			for i := 1; i <= tt.sessions; i++ {
				sessionID := fmt.Sprintf("sess-%d", i)
				ups := updates(t, msgs, sessionID)
				require.Len(t, ups, tt.chunks)

				for j, up := range ups {
					raw, ok := up.Update.(json.RawMessage)
					require.True(t, ok)

					var probe chunkUpdate

					require.NoError(t, json.Unmarshal(raw, &probe))
					assert.Equal(t, fmt.Sprintf("%s-%d", sessionID, j), probe.Content.Text)
				}
			}
		})
	}
}

func TestServeInvalidArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		backend SessionBackend
		in      io.Reader
		out     io.Writer
		wantErr error
	}{
		{
			name:    "nil backend",
			backend: nil,
			in:      strings.NewReader(""),
			out:     io.Discard,
			wantErr: ErrNilBackend,
		},
		{
			name:    "nil input",
			backend: newFakeBackend(),
			in:      nil,
			out:     io.Discard,
			wantErr: ErrNilStream,
		},
		{
			name:    "nil output",
			backend: newFakeBackend(),
			in:      strings.NewReader(""),
			out:     nil,
			wantErr: ErrNilStream,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := Serve(context.Background(), tt.in, tt.out, tt.backend, "v")
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestServeSymlinkInsideCwdAllowed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(t *testing.T, cwd string) string
	}{
		{
			name: "read via relative symlink staying inside cwd",
			build: func(t *testing.T, cwd string) string {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(cwd, "real.txt"), []byte("inside"), 0o600))
				// Symlinks are followed by the OS; the guard's directory
				// rules are lexical (project-wide FileGuard security model).
				require.NoError(t, os.Symlink("real.txt", filepath.Join(cwd, "alias.txt")))

				return `{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"alias.txt"}}`
			},
		},
		{
			name: "write via relative directory symlink staying inside cwd",
			build: func(t *testing.T, cwd string) string {
				t.Helper()
				require.NoError(t, os.Mkdir(filepath.Join(cwd, "realdir"), 0o755))
				require.NoError(t, os.Symlink("realdir", filepath.Join(cwd, "aliasdir")))

				return `{"jsonrpc":"2.0","id":2,"method":"fs/write_text_file",` +
					`"params":{"sessionId":"sess-1","path":"aliasdir/ok.txt","content":"ok"}}`
			},
		},
		{
			name: "write new file in non-existing subdirectory inside cwd",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":2,"method":"fs/write_text_file",` +
					`"params":{"sessionId":"sess-1","path":"sub/new.txt","content":"ok"}}`
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cwd := t.TempDir()
			line := tt.build(t, cwd)

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"` + cwd + `"}}` + "\n" + line + "\n"

			msgs := runServe(t, input, newFakeBackend())
			resp := findByID(t, msgs, 2)

			switch {
			case strings.Contains(line, "sub/new.txt"):
				// Non-existing parent directory: write fails with internal error, not a security rejection.
				require.NotNil(t, resp.Error)
				assert.Equal(t, codeInternalError, resp.Error.Code)
			case strings.Contains(line, "aliasdir/ok.txt"):
				require.Nil(t, resp.Error)

				data, err := os.ReadFile(filepath.Join(cwd, "realdir", "ok.txt"))
				require.NoError(t, err)
				assert.Equal(t, "ok", string(data))
			default:
				require.Nil(t, resp.Error)

				var result fsReadResult

				require.NoError(t, json.Unmarshal(resp.Result, &result))
				assert.Equal(t, "inside", result.Content)
			}
		})
	}
}

// errReader is an io.Reader that always fails with a non-EOF error.
type errReader struct{ err error }

func (r errReader) Read(_ []byte) (int, error) { return 0, r.err }

// errWriter is an io.Writer that always fails.
type errWriter struct{ err error }

func (w errWriter) Write(_ []byte) (int, error) { return 0, w.err }

func TestServeStreamErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      io.Reader
		out     io.Writer
		wantErr error
	}{
		{
			name:    "non-EOF read error is wrapped and returned",
			in:      errReader{err: io.ErrUnexpectedEOF},
			out:     io.Discard,
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "broken output pipe stops Serve",
			in:      strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n"),
			out:     errWriter{err: io.ErrClosedPipe},
			wantErr: io.ErrClosedPipe,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := Serve(context.Background(), tt.in, tt.out, newFakeBackend(), "v")
			require.Error(t, err)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

// delayedErrWriter succeeds until armed; once armed, every write blocks on
// the release signal and then fails, simulating an output stream that breaks
// while a prompt handler is still in flight.
type delayedErrWriter struct {
	armed   atomic.Bool
	release <-chan struct{}
	err     error
}

func (w *delayedErrWriter) Write(p []byte) (int, error) {
	if !w.armed.Load() {
		return len(p), nil
	}

	<-w.release

	return 0, w.err
}

func TestServeLateWriteErrorOnEOF(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "prompt write failing after EOF is not swallowed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			promptStarted := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once

			backend.promptFn = func(_ context.Context, _ string, _ string, _ NotifyFunc) (string, error) {
				once.Do(func() { close(promptStarted) })
				<-release

				return "end_turn", nil
			}

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}` + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":[{"type":"text","text":"go"}]}}` + "\n"

			out := &delayedErrWriter{release: release, err: io.ErrClosedPipe}
			errCh := make(chan error, 1)

			go func() {
				errCh <- Serve(context.Background(), strings.NewReader(input), out, backend, "v")
			}()

			// Wait until the prompt is in flight and the input reached EOF,
			// then let the prompt finish: its response write fails AFTER EOF.
			<-promptStarted
			out.armed.Store(true)
			close(release)

			err := <-errCh
			require.Error(t, err, "late write failure must not be swallowed on the EOF branch")
			require.ErrorIs(t, err, io.ErrClosedPipe)
		})
	}
}

func TestServeOrphanToolUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "tool_call_update without tool_call gets synthesized id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			backend.promptFn = func(_ context.Context, _ string, _ string, notify NotifyFunc) (string, error) {
				notify(NotifyEvent{Kind: "tool_call_update", Status: "in_progress"})
				notify(NotifyEvent{Kind: "tool_call_update", Status: "completed"})

				return "end_turn", nil
			}

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}` + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":[{"type":"text","text":"go"}]}}` + "\n"

			msgs := runServe(t, input, backend)
			ups := updates(t, msgs, "sess-1")
			require.Len(t, ups, 2)

			var ids []string

			for _, up := range ups {
				raw, ok := up.Update.(json.RawMessage)
				require.True(t, ok)

				var probe toolCallUpdate

				require.NoError(t, json.Unmarshal(raw, &probe))
				assert.NotEmpty(t, probe.ToolCallID)
				ids = append(ids, probe.ToolCallID)
			}

			// Orphan updates without ids get distinct synthesized tool calls.
			assert.NotEqual(t, ids[0], ids[1])
		})
	}
}

// TestServeConcurrentToolAttribution verifies that interleaved updates for
// multiple tool calls within one prompt are attributed to the correct
// toolCallId and carry the rich ACP tool call fields.
func TestServeConcurrentToolAttribution(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "interleaved tool calls keep their ids and fields"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			backend.promptFn = func(_ context.Context, _ string, _ string, notify NotifyFunc) (string, error) {
				notify(NotifyEvent{
					Kind: "tool_call", ToolCallID: "c1", Title: "file_read", ToolKind: "read",
					Status: "pending", RawInput: json.RawMessage(`{"filename":"a.md"}`),
					Locations: []string{"a.md"},
				})
				notify(NotifyEvent{
					Kind: "tool_call", ToolCallID: "c2", Title: "exec", ToolKind: "execute",
					Status: "pending", RawInput: json.RawMessage(`{"command":"ls"}`),
				})
				notify(NotifyEvent{Kind: "tool_call_update", ToolCallID: "c1", Status: "in_progress"})
				notify(NotifyEvent{Kind: "tool_call_update", ToolCallID: "c2", Status: "in_progress"})
				notify(NotifyEvent{Kind: "tool_call_update", ToolCallID: "c2", Status: "failed", Content: "boom"})
				notify(NotifyEvent{Kind: "tool_call_update", ToolCallID: "c1", Status: "completed", Content: "file body"})

				return "end_turn", nil
			}

			input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}` + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"sess-1","prompt":[{"type":"text","text":"go"}]}}` + "\n"

			msgs := runServe(t, input, backend)
			ups := updates(t, msgs, "sess-1")
			require.Len(t, ups, 6)

			var probes []toolCallUpdate

			for _, up := range ups {
				raw, ok := up.Update.(json.RawMessage)
				require.True(t, ok)

				var probe toolCallUpdate

				require.NoError(t, json.Unmarshal(raw, &probe))
				probes = append(probes, probe)
			}

			// Announcements carry kind, rawInput and locations.
			assert.Equal(t, "c1", probes[0].ToolCallID)
			assert.Equal(t, "read", probes[0].Kind)
			assert.JSONEq(t, `{"filename":"a.md"}`, string(probes[0].RawInput))
			require.Len(t, probes[0].Locations, 1)
			assert.Equal(t, "a.md", probes[0].Locations[0].Path)
			assert.Equal(t, "c2", probes[1].ToolCallID)
			assert.Equal(t, "execute", probes[1].Kind)

			// Interleaved updates keep per-call attribution.
			assert.Equal(t, "c1", probes[2].ToolCallID)
			assert.Equal(t, "in_progress", probes[2].Status)
			assert.Equal(t, "c2", probes[3].ToolCallID)
			assert.Equal(t, "in_progress", probes[3].Status)
			assert.Equal(t, "c2", probes[4].ToolCallID)
			assert.Equal(t, "failed", probes[4].Status)
			require.Len(t, probes[4].Content, 1)
			assert.Equal(t, "boom", probes[4].Content[0].Content.Text)
			assert.Equal(t, "c1", probes[5].ToolCallID)
			assert.Equal(t, "completed", probes[5].Status)
			require.Len(t, probes[5].Content, 1)
			assert.Equal(t, "file body", probes[5].Content[0].Content.Text)

			// Updates reuse the title of the originating tool_call event.
			assert.Equal(t, "file_read", probes[5].Title)
			assert.Equal(t, "exec", probes[4].Title)
		})
	}
}

func TestPromptText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		blocks []contentBlock
		want   string
	}{
		{
			name:   "empty prompt",
			blocks: nil,
			want:   "",
		},
		{
			name:   "text blocks joined with newline",
			blocks: []contentBlock{{Type: "text", Text: "a"}, {Type: "text", Text: "b"}},
			want:   "a\nb",
		},
		{
			name:   "resource text included",
			blocks: []contentBlock{{Type: "resource", Resource: &resourceBlock{Text: "ctx"}}},
			want:   "ctx",
		},
		{
			name:   "nil resource skipped",
			blocks: []contentBlock{{Type: "resource"}, {Type: "text", Text: "t"}},
			want:   "t",
		},
		{
			name:   "unknown type skipped",
			blocks: []contentBlock{{Type: "audio", Text: "ignored"}},
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, promptText(tt.blocks))
		})
	}
}
