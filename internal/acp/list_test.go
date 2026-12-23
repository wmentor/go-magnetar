package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeListerBackend is a fakeBackend that also implements SessionLister
// and SessionDeleter.
type fakeListerBackend struct {
	*fakeBackend
	infos   []SessionInfo
	listErr error

	deleteErr error
	deleted   []string

	titleErr error
	titled   []string
}

func (b *fakeListerBackend) ListSessions() ([]SessionInfo, error) {
	if b.listErr != nil {
		return nil, b.listErr
	}

	return b.infos, nil
}

func (b *fakeListerBackend) DeleteSession(sessionID string) error {
	if b.deleteErr != nil {
		return b.deleteErr
	}

	b.deleted = append(b.deleted, sessionID)

	return nil
}

// LoadSession and SessionMessages make the fake a SessionLoader too, so
// tests can register a protocol-layer guard via session/load.
func (b *fakeListerBackend) LoadSession(_ context.Context, _, _ string) error {
	return nil
}

func (b *fakeListerBackend) SessionMessages(_ string) ([]ReplayMessage, error) {
	return nil, nil
}

// SetTitle makes the fake a SessionTitler.
func (b *fakeListerBackend) SetTitle(sessionID, title string) error {
	if b.titleErr != nil {
		return b.titleErr
	}

	b.titled = append(b.titled, sessionID+"="+title)

	return nil
}

// canonicalTempDir returns a temporary directory with symlinks resolved,
// matching the canonical cwd comparison of the session/list handler (on
// macOS t.TempDir lives under the /var -> /private/var symlink).
func canonicalTempDir(t *testing.T) string {
	t.Helper()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir symlinks: %v", err)
	}

	return dir
}

// newListerBackend builds a lister backend with three sessions in two cwds.
// Timestamps are ordered so "ccc" is the most recently updated.
func newListerBackend(t *testing.T, cwdA, cwdB string) *fakeListerBackend {
	t.Helper()

	return &fakeListerBackend{
		fakeBackend: newFakeBackend(),
		infos: []SessionInfo{
			{SessionID: "aaa", Cwd: cwdA, UpdatedAt: "2026-01-01T00:00:00Z", Live: true, Persisted: true},
			{SessionID: "bbb", Cwd: cwdB, UpdatedAt: "2026-01-02T00:00:00Z", Persisted: true},
			{SessionID: "ccc", Cwd: cwdA, UpdatedAt: "2026-01-03T00:00:00Z", Live: true, Busy: true},
		},
	}
}

func TestServeInitializeSessionCapabilities(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		backend    func(t *testing.T) SessionBackend
		wantList   bool
		wantDelete bool
		wantTitle  bool
	}{
		{
			name:    "plain backend keeps capabilities off",
			backend: func(_ *testing.T) SessionBackend { return newFakeBackend() },
		},
		{
			name: "lister backend advertises list, delete and title",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			wantList:   true,
			wantDelete: true,
			wantTitle:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			line := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}` + "\n"
			msgs := runServe(t, line, tt.backend(t))

			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)

			var result initializeResult
			require.NoError(t, json.Unmarshal(resp.Result, &result))

			caps := result.AgentCapabilities.SessionCapabilities
			assert.Equal(t, tt.wantList, caps.List != nil)
			assert.Equal(t, tt.wantDelete, caps.Delete != nil)
			assert.Equal(t, tt.wantTitle, caps.Title != nil)

			// Supported capabilities marshal as empty objects, unsupported
			// ones are omitted entirely.
			var raw struct {
				AgentCapabilities struct {
					SessionCapabilities map[string]json.RawMessage `json:"sessionCapabilities"`
				} `json:"agentCapabilities"`
			}
			require.NoError(t, json.Unmarshal(resp.Result, &raw))

			if tt.wantList {
				assert.JSONEq(t, `{}`, string(raw.AgentCapabilities.SessionCapabilities["list"]))
			} else {
				assert.NotContains(t, raw.AgentCapabilities.SessionCapabilities, "list")
			}
		})
	}
}

func TestServeSessionList(t *testing.T) {
	t.Parallel()

	cwdA := canonicalTempDir(t)
	cwdB := canonicalTempDir(t)

	tests := []struct {
		name       string
		params     string
		wantIDs    []string
		wantCursor bool
	}{
		{
			name:    "no params returns all, most recent first",
			params:  `{}`,
			wantIDs: []string{"ccc", "bbb", "aaa"},
		},
		{
			name:    "cwd filter",
			params:  `{"cwd":"` + cwdA + `"}`,
			wantIDs: []string{"ccc", "aaa"},
		},
		{
			name:    "cwd filter without matches",
			params:  `{"cwd":"` + cwdB + `"}`,
			wantIDs: []string{"bbb"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			line := `{"jsonrpc":"2.0","id":5,"method":"session/list","params":` + tt.params + `}` + "\n"
			msgs := runServe(t, line, newListerBackend(t, cwdA, cwdB))
			require.Len(t, msgs, 1)

			resp := findByID(t, msgs, 5)
			require.Nil(t, resp.Error)

			var result sessionListResult
			require.NoError(t, json.Unmarshal(resp.Result, &result))

			gotIDs := make([]string, 0, len(result.Sessions))
			for _, item := range result.Sessions {
				gotIDs = append(gotIDs, item.SessionID)
			}

			assert.Equal(t, tt.wantIDs, gotIDs)
			assert.Equal(t, tt.wantCursor, result.NextCursor != "")
		})
	}
}

func TestServeSessionListPagination(t *testing.T) {
	t.Parallel()

	cwd := canonicalTempDir(t)
	backend := &fakeListerBackend{fakeBackend: newFakeBackend()}

	// More sessions than the internal page size.
	for i := range defaultListPageSize + 5 {
		backend.infos = append(backend.infos, SessionInfo{
			SessionID: uuidString(t, i),
			Cwd:       cwd,
			UpdatedAt: "2026-01-01T00:00:00Z",
			Persisted: true,
		})
	}

	first := `{"jsonrpc":"2.0","id":1,"method":"session/list"}` + "\n"
	msgs := runServe(t, first, backend)

	resp := findByID(t, msgs, 1)
	require.Nil(t, resp.Error)

	var page1 sessionListResult
	require.NoError(t, json.Unmarshal(resp.Result, &page1))
	require.Len(t, page1.Sessions, defaultListPageSize)
	require.NotEmpty(t, page1.NextCursor)

	second := `{"jsonrpc":"2.0","id":2,"method":"session/list","params":{"cursor":"` + page1.NextCursor + `"}}` + "\n"
	msgs = runServe(t, second, backend)

	resp = findByID(t, msgs, 2)
	require.Nil(t, resp.Error)

	var page2 sessionListResult
	require.NoError(t, json.Unmarshal(resp.Result, &page2))
	assert.Len(t, page2.Sessions, 5)
	assert.Empty(t, page2.NextCursor)

	// Pages must not overlap.
	seen := make(map[string]bool)
	for _, item := range page1.Sessions {
		seen[item.SessionID] = true
	}
	for _, item := range page2.Sessions {
		assert.False(t, seen[item.SessionID], "session %s appears on both pages", item.SessionID)
	}
}

// uuidString builds a deterministic sortable pseudo-UUID for pagination tests.
func uuidString(t *testing.T, i int) string {
	t.Helper()

	return fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
}

func TestServeSessionListFields(t *testing.T) {
	t.Parallel()

	cwd := canonicalTempDir(t)
	backend := newListerBackend(t, cwd, cwd)
	backend.infos[0].Title = "My session"

	line := `{"jsonrpc":"2.0","id":1,"method":"session/list"}` + "\n"
	msgs := runServe(t, line, backend)

	resp := findByID(t, msgs, 1)
	require.Nil(t, resp.Error)

	var result sessionListResult
	require.NoError(t, json.Unmarshal(resp.Result, &result))
	require.Len(t, result.Sessions, 3)

	// Most recently updated first: "ccc".
	first := result.Sessions[0]
	assert.Equal(t, "ccc", first.SessionID)
	assert.Equal(t, cwd, first.Cwd)
	assert.Equal(t, "2026-01-03T00:00:00Z", first.UpdatedAt)
	assert.Equal(t, true, first.Meta["live"])
	assert.Equal(t, true, first.Meta["busy"])
	assert.Equal(t, false, first.Meta["persisted"])

	last := result.Sessions[2]
	assert.Equal(t, "aaa", last.SessionID)
	assert.Equal(t, "My session", last.Title)

	// The wire shape uses the spec field names.
	assert.Contains(t, string(resp.Result), `"updatedAt"`)
	assert.Contains(t, string(resp.Result), `"_meta"`)
	assert.NotContains(t, string(resp.Result), `"lastActivity"`)
}

func TestServeSessionListSkipsEmptyCwd(t *testing.T) {
	t.Parallel()

	backend := &fakeListerBackend{
		fakeBackend: newFakeBackend(),
		infos: []SessionInfo{
			{SessionID: "aaa", Cwd: "", Persisted: true}, // legacy file without cwd
			{SessionID: "bbb", Cwd: canonicalTempDir(t), Persisted: true},
		},
	}

	line := `{"jsonrpc":"2.0","id":1,"method":"session/list"}` + "\n"
	msgs := runServe(t, line, backend)

	resp := findByID(t, msgs, 1)
	require.Nil(t, resp.Error)

	var result sessionListResult
	require.NoError(t, json.Unmarshal(resp.Result, &result))
	require.Len(t, result.Sessions, 1)
	assert.Equal(t, "bbb", result.Sessions[0].SessionID)
}

func TestServeSessionListErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		backend  func(t *testing.T) SessionBackend
		line     string
		wantCode int
	}{
		{
			name:     "backend without lister extension",
			backend:  func(_ *testing.T) SessionBackend { return newFakeBackend() },
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/list"}`,
			wantCode: codeMethodNotFound,
		},
		{
			name: "invalid params JSON",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/list","params":{"cwd":42}}`,
			wantCode: codeInvalidParams,
		},
		{
			name: "relative cwd",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/list","params":{"cwd":"relative/path"}}`,
			wantCode: codeInvalidParams,
		},
		{
			name: "invalid cursor",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/list","params":{"cursor":"!!!not-base64!!!"}}`,
			wantCode: codeInvalidParams,
		},
		{
			name: "nonexistent cwd",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/list","params":{"cwd":"/no/such/dir/anywhere"}}`,
			wantCode: codeInvalidParams,
		},
		{
			name: "backend listing failure",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				b := newListerBackend(t, t.TempDir(), t.TempDir())
				b.listErr = errors.New("disk on fire")
				return b
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/list"}`,
			wantCode: codeInternalError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", tt.backend(t))
			resp := findByID(t, msgs, 1)
			require.NotNil(t, resp.Error)
			assert.Equal(t, tt.wantCode, resp.Error.Code)
		})
	}
}

func TestServeSessionListEmpty(t *testing.T) {
	t.Parallel()

	backend := &fakeListerBackend{fakeBackend: newFakeBackend()}

	line := `{"jsonrpc":"2.0","id":1,"method":"session/list"}` + "\n"
	msgs := runServe(t, line, backend)

	resp := findByID(t, msgs, 1)
	require.Nil(t, resp.Error)

	var result sessionListResult
	require.NoError(t, json.Unmarshal(resp.Result, &result))
	assert.NotNil(t, result.Sessions)
	assert.Empty(t, result.Sessions)
	assert.Empty(t, result.NextCursor)
}

func TestServeSessionDelete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		deleteErr   error
		wantCode    int
		wantDeleted bool
	}{
		{name: "delete succeeds", wantDeleted: true},
		{name: "unknown session succeeds silently", wantDeleted: true},
		{name: "busy session is invalid params", deleteErr: ErrSessionBusy, wantCode: codeInvalidParams},
		{name: "invalid session id is invalid params", deleteErr: ErrInvalidSessionID, wantCode: codeInvalidParams},
		{name: "other failure is internal error", deleteErr: errors.New("disk on fire"), wantCode: codeInternalError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newListerBackend(t, t.TempDir(), t.TempDir())
			backend.deleteErr = tt.deleteErr
			sessionID := "11111111-1111-4111-8111-111111111111"

			line := `{"jsonrpc":"2.0","id":1,"method":"session/delete","params":{"sessionId":"` + sessionID + `"}}` + "\n"
			msgs := runServe(t, line, backend)

			resp := findByID(t, msgs, 1)

			if tt.wantCode != 0 {
				require.NotNil(t, resp.Error)
				assert.Equal(t, tt.wantCode, resp.Error.Code)
				assert.Empty(t, backend.deleted)

				return
			}

			require.Nil(t, resp.Error)
			assert.JSONEq(t, `{}`, string(resp.Result))
			assert.Equal(t, []string{sessionID}, backend.deleted)
		})
	}
}

func TestServeSessionDeleteDropsGuard(t *testing.T) {
	t.Parallel()

	backend := newListerBackend(t, t.TempDir(), t.TempDir())
	cwd := canonicalTempDir(t)
	sessionID := "22222222-2222-4222-8222-222222222222"

	// Load registers the protocol guard; delete must drop it so fs/*
	// requests are rejected as unknown afterwards.
	input := loadLine(t, 1, sessionID, cwd) + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"session/delete","params":{"sessionId":"` + sessionID + `"}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"fs/read_text_file","params":{"sessionId":"` + sessionID + `","path":"a.txt"}}` + "\n"

	msgs := runServe(t, input, backend)

	require.Nil(t, findByID(t, msgs, 1).Error)
	require.Nil(t, findByID(t, msgs, 2).Error)

	fsResp := findByID(t, msgs, 3)
	require.NotNil(t, fsResp.Error)
	assert.Equal(t, codeInvalidParams, fsResp.Error.Code)
}

func TestServeSessionDeleteErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		backend  func(t *testing.T) SessionBackend
		line     string
		wantCode int
	}{
		{
			name:     "backend without deleter extension",
			backend:  func(_ *testing.T) SessionBackend { return newFakeBackend() },
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/delete","params":{"sessionId":"x"}}`,
			wantCode: codeMethodNotFound,
		},
		{
			name: "missing sessionId",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/delete","params":{}}`,
			wantCode: codeInvalidParams,
		},
		{
			name: "invalid params JSON",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/delete","params":{"sessionId":42}}`,
			wantCode: codeInvalidParams,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", tt.backend(t))
			resp := findByID(t, msgs, 1)
			require.NotNil(t, resp.Error)
			assert.Equal(t, tt.wantCode, resp.Error.Code)
		})
	}
}
