package acp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
)

// countingGuard wraps a plugin.FileGuard and counts Close calls so tests can
// verify guards are closed exactly once.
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

// TestSessionRegistryReplacesGuardOnce verifies that re-registering a
// session ID closes the previous guard exactly once and never leaks it.
func TestSessionRegistryReplacesGuardOnce(t *testing.T) {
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
			reg := newSessionRegistry()

			oldGuard := newCountingGuard(t, dir)
			reg.set("sess-1", &sessionState{cwd: dir, guard: oldGuard})

			newGuard := newCountingGuard(t, dir)
			reg.set("sess-1", &sessionState{cwd: dir, guard: newGuard})

			assert.Equal(t, 1, oldGuard.closeCount())
			assert.Equal(t, 0, newGuard.closeCount())

			reg.CloseAll()
			reg.CloseAll() // idempotent: no double close

			assert.Equal(t, 1, oldGuard.closeCount())
			assert.Equal(t, 1, newGuard.closeCount())
		})
	}
}

// TestSessionRegistryCloseOnce verifies that Close removes the registration
// and closes the guard exactly once; unknown IDs are an idempotent no-op.
func TestSessionRegistryCloseOnce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "Close closes guard once, repeated Close is a no-op"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			reg := newSessionRegistry()
			guard := newCountingGuard(t, dir)
			reg.set("sess-1", &sessionState{cwd: dir, guard: guard})

			reg.Close("sess-1")
			reg.Close("sess-1") // idempotent: no double close
			reg.Close("ghost")  // unknown ID: no-op

			assert.Equal(t, 1, guard.closeCount())

			_, ok := reg.get("sess-1")
			assert.False(t, ok)
		})
	}
}

// TestServeRegistryIsolated verifies that sessions do NOT survive across
// Serve calls: each connection has its own private registry (stdio
// semantics).
func TestServeRegistryIsolated(t *testing.T) {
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

// TestServeFsSandbox verifies fs read/write inside the session cwd and
// rejection of paths outside it on the same connection.
func TestServeFsSandbox(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		build    func(t *testing.T, dir string) string
		wantCode int    // 0 means success
		wantBody string // expected fs read content, if any
	}{
		{
			name: "fs read resolves session cwd",
			build: func(t *testing.T, dir string) string {
				t.Helper()

				require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("file body"), 0o600))

				return `{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"a.txt"}}`
			},
			wantBody: "file body",
		},
		{
			name: "fs write resolves session cwd",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":2,"method":"fs/write_text_file",` +
					`"params":{"sessionId":"sess-1","path":"out.txt","content":"written"}}`
			},
		},
		{
			name: "fs read outside cwd rejected",
			build: func(t *testing.T, _ string) string {
				t.Helper()

				return `{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"../escape.txt"}}`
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
			backend := newFakeBackend()

			input := sessionNewLine(1, dir) + "\n" + tt.build(t, dir) + "\n"
			msgs := runServe(t, input, backend)
			require.Nil(t, findByID(t, msgs, 1).Error)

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
			}
		})
	}
}
