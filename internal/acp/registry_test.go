package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
)

// countingGuard wraps a plugin.FileGuard and counts Close calls so tests can
// verify guards are closed exactly once (never per POST in shared mode).
type countingGuard struct {
	plugin.FileGuard

	mu     sync.Mutex
	closes int
}

func (g *countingGuard) Close() error {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.closes++

	return g.FileGuard.Close()
}

func (g *countingGuard) closeCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.closes
}

// newCountingGuard builds a counting guard rooted at dir with the standard
// session sandbox rules (cwd as the only "rw" rule).
func newCountingGuard(t *testing.T, dir string) *countingGuard {
	t.Helper()

	inner, err := security.NewFileGuard(dir, sessionGuardConfig{})
	require.NoError(t, err)

	return &countingGuard{FileGuard: inner}
}

// runServeRegistry feeds input into ServeWithRegistry with the given shared
// registry and returns decoded output messages.
func runServeRegistry(t *testing.T, input string, backend SessionBackend, reg *SessionRegistry) []decodedMsg {
	t.Helper()

	var out syncBuffer

	err := ServeWithRegistry(context.Background(), strings.NewReader(input), &out, backend, "test-version", nil, reg)
	require.NoError(t, err)

	return decodeMessages(t, out.String())
}

// sessionNewLine builds a session/new request line for the given cwd.
func sessionNewLine(rpcID int, cwd string) string {
	data, _ := json.Marshal(cwd)

	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"session/new","params":{"cwd":%s}}`, rpcID, data)
}

// promptLine builds a session/prompt request line.
func promptLine(rpcID int, sessionID, text string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"session/prompt",`+
		`"params":{"sessionId":%q,"prompt":[{"type":"text","text":%q}]}}`, rpcID, sessionID, text)
}

// TestServeSharedRegistryCrossConnection is the regression test for the HTTP
// cross-POST bug: a session created on one Serve call must be usable on a
// later Serve call sharing the same registry (prompt, fs read/write), while
// unknown sessions stay rejected.
func TestServeSharedRegistryCrossConnection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		build    func(t *testing.T, dir string) string // second-connection request line
		wantCode int                                   // 0 means success
		wantBody string                                // expected fs read content, if any
	}{
		{
			name: "prompt on second connection succeeds",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return promptLine(1, "sess-1", "hello again")
			},
		},
		{
			name: "fs read on second connection resolves session cwd",
			build: func(t *testing.T, dir string) string {
				t.Helper()

				require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("file body"), 0o600))

				return `{"jsonrpc":"2.0","id":1,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"a.txt"}}`
			},
			wantBody: "file body",
		},
		{
			name: "fs write on second connection resolves session cwd",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":1,"method":"fs/write_text_file",` +
					`"params":{"sessionId":"sess-1","path":"out.txt","content":"written"}}`
			},
		},
		{
			name: "fs read outside cwd rejected on second connection",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":1,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"../escape.txt"}}`
			},
			wantCode: codeInvalidParams,
		},
		{
			name: "fs write outside cwd rejected on second connection",
			build: func(t *testing.T, dir string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":1,"method":"fs/write_text_file",` +
					`"params":{"sessionId":"sess-1","path":"` + filepath.Dir(dir) + `/escape.txt","content":"x"}}`
			},
			wantCode: codeInvalidParams,
		},
		{
			name: "unknown session still rejected",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return promptLine(1, "ghost", "hello")
			},
			wantCode: codeInvalidParams,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			backend := newFakeBackend()
			reg := NewSessionRegistry()

			// Connection #1: create the session, then end the stream.
			msgs := runServeRegistry(t, sessionNewLine(1, dir)+"\n", backend, reg)
			require.Nil(t, findByID(t, msgs, 1).Error)

			// Connection #2: reuse the session ID on a fresh Serve call.
			msgs = runServeRegistry(t, tt.build(t, dir)+"\n", backend, reg)
			resp := findByID(t, msgs, 1)

			if tt.wantCode != 0 {
				require.NotNil(t, resp.Error)
				assert.Equal(t, tt.wantCode, resp.Error.Code)

				return
			}

			require.Nil(t, resp.Error)

			switch {
			case tt.wantBody != "":
				var result fsReadResult

				require.NoError(t, json.Unmarshal(resp.Result, &result))
				assert.Equal(t, tt.wantBody, result.Content)
			case strings.Contains(tt.build(t, dir), "fs/write_text_file"):
				data, err := os.ReadFile(filepath.Join(dir, "out.txt"))
				require.NoError(t, err)
				assert.Equal(t, "written", string(data))
			default:
				var result sessionPromptResult

				require.NoError(t, json.Unmarshal(resp.Result, &result))
				assert.Equal(t, "end_turn", result.StopReason)

				backend.mu.Lock()
				assert.Contains(t, backend.prompts, "hello again")
				backend.mu.Unlock()
			}
		})
	}
}

// TestServeSharedRegistryCancelCrossConnection verifies that session/cancel
// issued on a second Serve call reaches the backend for a session created on
// the first call.
func TestServeSharedRegistryCancelCrossConnection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "cancel on second connection reaches backend"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			reg := NewSessionRegistry()

			msgs := runServeRegistry(t, sessionNewLine(1, t.TempDir())+"\n", backend, reg)
			require.Nil(t, findByID(t, msgs, 1).Error)

			cancel := `{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"sess-1"}}` + "\n"
			runServeRegistry(t, cancel, backend, reg)

			backend.mu.Lock()
			assert.Equal(t, []string{"sess-1"}, backend.cancelled)
			backend.mu.Unlock()
		})
	}
}

// TestServeSharedRegistryConcurrentConnections verifies that parallel Serve
// calls sharing one registry (concurrent POSTs prompting different sessions)
// are race-free and every prompt succeeds.
func TestServeSharedRegistryConcurrentConnections(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		sessions int
	}{
		{name: "parallel prompts in different sessions", sessions: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			reg := NewSessionRegistry()

			var sb strings.Builder

			for i := 1; i <= tt.sessions; i++ {
				fmt.Fprintln(&sb, sessionNewLine(i, t.TempDir()))
			}

			msgs := runServeRegistry(t, sb.String(), backend, reg)

			for i := 1; i <= tt.sessions; i++ {
				require.Nil(t, findByID(t, msgs, i).Error)
			}

			var wg sync.WaitGroup

			for i := 1; i <= tt.sessions; i++ {
				wg.Go(func() {
					line := promptLine(1, fmt.Sprintf("sess-%d", i), "go")
					out := runServeRegistry(t, line+"\n", backend, reg)
					resp := findByID(t, out, 1)
					require.Nil(t, resp.Error)

					var result sessionPromptResult

					require.NoError(t, json.Unmarshal(resp.Result, &result))
					assert.Equal(t, "end_turn", result.StopReason)
				})
			}

			wg.Wait()
		})
	}
}

// TestServeGuardLifecycle verifies guard ownership: private registries close
// guards when Serve returns (stdio semantics), shared registries keep guards
// alive across Serve calls and close them exactly once via CloseAll/Close.
func TestServeGuardLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		shared     bool
		closeAll   bool // call reg.CloseAll after the Serve calls (shared only)
		closeOne   bool // call reg.Close("sess-1") instead of CloseAll
		wantCloses int
	}{
		{name: "private registry closes guard on Serve return", shared: false, wantCloses: 1},
		{name: "shared registry keeps guard across Serve calls", shared: true, wantCloses: 0},
		{name: "shared registry CloseAll closes guard once", shared: true, closeAll: true, wantCloses: 1},
		{name: "shared registry Close closes guard once", shared: true, closeOne: true, wantCloses: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			backend := newFakeBackend()

			// Always pass a registry instance; shared vs private behavior is
			// selected by the Serve variant, not by nil.
			reg := NewSessionRegistry()

			if tt.shared {
				msgs := runServeRegistry(t, sessionNewLine(1, dir)+"\n", backend, reg)
				require.Nil(t, findByID(t, msgs, 1).Error)
			} else {
				msgs := runServe(t, sessionNewLine(1, dir)+"\n", backend)
				require.Nil(t, findByID(t, msgs, 1).Error)
			}

			guard := newCountingGuard(t, dir)
			_, ok := reg.get("sess-1")

			if tt.shared {
				require.True(t, ok, "shared registry must keep the session after Serve returns")
			} else {
				require.False(t, ok, "private registry must not touch the caller's registry")
			}

			// Swap in a counting guard to observe close calls. The original
			// guard is a stateless security.FileGuard whose Close is a no-op.
			reg.set("sess-1", &sessionState{cwd: dir, guard: guard})

			if tt.shared {
				// A second Serve call must not close the shared guard.
				runServeRegistry(t, promptLine(1, "sess-1", "hi")+"\n", backend, reg)
				assert.Equal(t, 0, guard.closeCount(), "guard must not be closed at the end of a POST")
			}

			switch {
			case tt.closeAll:
				reg.CloseAll()
				reg.CloseAll() // idempotent: no double close
			case tt.closeOne:
				reg.Close("sess-1")
				reg.Close("sess-1") // idempotent: no double close
			case !tt.shared:
				reg.CloseAll()
			}

			assert.Equal(t, tt.wantCloses, guard.closeCount())
		})
	}
}

// TestServeSharedRegistryReplacesGuardOnce verifies that re-registering a
// session ID closes the previous guard exactly once and never leaks it.
func TestServeSharedRegistryReplacesGuardOnce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "replaced guard closed once, new guard survives"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			reg := NewSessionRegistry()

			oldGuard := newCountingGuard(t, dir)
			reg.set("sess-1", &sessionState{cwd: dir, guard: oldGuard})

			newGuard := newCountingGuard(t, dir)
			reg.set("sess-1", &sessionState{cwd: dir, guard: newGuard})

			assert.Equal(t, 1, oldGuard.closeCount())
			assert.Equal(t, 0, newGuard.closeCount())

			reg.CloseAll()

			assert.Equal(t, 1, oldGuard.closeCount())
			assert.Equal(t, 1, newGuard.closeCount())
		})
	}
}

// TestServePrivateRegistryIsolated verifies that without a shared registry
// (nil reg / plain Serve) sessions do NOT survive across Serve calls: the
// stdio per-connection semantics are unchanged.
func TestServePrivateRegistryIsolated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "session from previous Serve call is unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()

			msgs := runServe(t, sessionNewLine(1, t.TempDir())+"\n", backend)
			require.Nil(t, findByID(t, msgs, 1).Error)

			msgs = runServe(t, promptLine(1, "sess-1", "hello")+"\n", backend)
			resp := findByID(t, msgs, 1)
			require.NotNil(t, resp.Error)
			assert.Equal(t, codeInvalidParams, resp.Error.Code)
			assert.Contains(t, resp.Error.Message, ErrUnknownSession.Error())
		})
	}
}

// TestServeSharedRegistryInFlightCancel verifies that a prompt started on
// one Serve call can be cancelled from another Serve call sharing the
// registry while the first prompt is still in flight.
func TestServeSharedRegistryInFlightCancel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "cancel from second connection stops in-flight prompt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newFakeBackend()
			reg := NewSessionRegistry()

			started := make(chan struct{})
			var once sync.Once

			backend.promptFn = func(ctx context.Context, _, _ string, _ NotifyFunc) (string, error) {
				once.Do(func() { close(started) })
				<-ctx.Done()

				return "cancelled", nil
			}

			// Simulate the backend Cancel contract: cancel the in-flight
			// prompt context of the session.
			var cancelMu sync.Mutex
			var promptCancel context.CancelFunc

			backend.cancelFn = func(_ string) {
				cancelMu.Lock()
				defer cancelMu.Unlock()

				if promptCancel != nil {
					promptCancel()
				}
			}

			msgs := runServeRegistry(t, sessionNewLine(1, t.TempDir())+"\n", backend, reg)
			require.Nil(t, findByID(t, msgs, 1).Error)

			promptCtx, cancel := context.WithCancel(context.Background())
			defer cancel()

			cancelMu.Lock()
			promptCancel = cancel
			cancelMu.Unlock()

			// Connection #1: long-running prompt via a pipe kept open.
			pr, pw := io.Pipe()

			var out syncBuffer

			errCh := make(chan error, 1)

			go func() {
				errCh <- ServeWithRegistry(promptCtx, pr, &out, backend, "v", nil, reg)
			}()

			fmt.Fprintln(pw, promptLine(2, "sess-1", "long task"))

			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("prompt did not start")
			}

			// Connection #2: cancel notification on a separate stream.
			cancelLine := `{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"sess-1"}}` + "\n"
			runServeRegistry(t, cancelLine, backend, reg)

			// The in-flight prompt must observe the cancellation.
			require.Eventually(t, func() bool {
				for _, msg := range decodeMessages(t, out.String()) {
					if string(msg.ID) == "2" {
						return true
					}
				}

				return false
			}, 2*time.Second, 10*time.Millisecond)

			resp := findByID(t, decodeMessages(t, out.String()), 2)
			require.Nil(t, resp.Error)

			var result sessionPromptResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			assert.Equal(t, "cancelled", result.StopReason)

			require.NoError(t, pw.Close())
			// The prompt context was cancelled by the backend Cancel, so
			// Serve returns context.Canceled after awaiting the handler.
			assert.ErrorIs(t, <-errCh, context.Canceled)
		})
	}
}
