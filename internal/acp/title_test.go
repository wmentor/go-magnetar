package acp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServeSessionSetTitle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		titleErr  error
		title     string
		wantCode  int
		wantTited bool
	}{
		{name: "set title succeeds", title: "My session", wantTited: true},
		{name: "empty title clears override", title: "", wantTited: true},
		{name: "unknown session is invalid params", titleErr: ErrUnknownSession, title: "x", wantCode: codeInvalidParams},
		{name: "invalid session id is invalid params", titleErr: ErrInvalidSessionID, title: "x", wantCode: codeInvalidParams},
		{name: "other failure is internal error", titleErr: errors.New("disk on fire"), title: "x", wantCode: codeInternalError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newListerBackend(t, t.TempDir(), t.TempDir())
			backend.titleErr = tt.titleErr
			sessionID := "33333333-3333-4333-8333-333333333333"

			params, err := json.Marshal(sessionSetTitleParams{SessionID: sessionID, Title: tt.title})
			require.NoError(t, err)

			line := `{"jsonrpc":"2.0","id":1,"method":"session/set_title","params":` + string(params) + `}` + "\n"
			msgs := runServe(t, line, backend)

			resp := findByID(t, msgs, 1)

			if tt.wantCode != 0 {
				require.NotNil(t, resp.Error)
				assert.Equal(t, tt.wantCode, resp.Error.Code)
				assert.Empty(t, backend.titled)
				assert.Empty(t, updates(t, msgs, sessionID))

				return
			}

			require.Nil(t, resp.Error)
			assert.JSONEq(t, `{}`, string(resp.Result))
			assert.Equal(t, []string{sessionID + "=" + tt.title}, backend.titled)

			// The change is announced as a session_info_update notification.
			ups := updates(t, msgs, sessionID)
			require.Len(t, ups, 1)

			raw, ok := ups[0].Update.(json.RawMessage)
			require.True(t, ok)

			var probe struct {
				SessionUpdate string `json:"sessionUpdate"`
				Title         string `json:"title"`
			}
			require.NoError(t, json.Unmarshal(raw, &probe))
			assert.Equal(t, "session_info_update", probe.SessionUpdate)
			assert.Equal(t, tt.title, probe.Title)
		})
	}
}

func TestServeSessionSetTitleErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		backend  func(t *testing.T) SessionBackend
		line     string
		wantCode int
	}{
		{
			name:     "backend without titler extension",
			backend:  func(_ *testing.T) SessionBackend { return newFakeBackend() },
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/set_title","params":{"sessionId":"x","title":"y"}}`,
			wantCode: codeMethodNotFound,
		},
		{
			name: "missing sessionId",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/set_title","params":{"title":"y"}}`,
			wantCode: codeInvalidParams,
		},
		{
			name: "invalid params JSON",
			backend: func(t *testing.T) SessionBackend {
				t.Helper()
				return newListerBackend(t, t.TempDir(), t.TempDir())
			},
			line:     `{"jsonrpc":"2.0","id":1,"method":"session/set_title","params":{"sessionId":42}}`,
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

// titledPromptBackend emits a session_info_update notify event during a
// prompt, mirroring the manager's first-save title announcement.
type titledPromptBackend struct {
	*fakeBackend
}

func (b *titledPromptBackend) Prompt(ctx context.Context, sessionID, text string, notify NotifyFunc) (string, error) {
	notify(NotifyEvent{Kind: KindSessionInfoUpdate, Title: "auto title"})

	return b.fakeBackend.Prompt(ctx, sessionID, text, notify)
}

func TestServeSessionInfoUpdateForwarded(t *testing.T) {
	t.Parallel()

	backend := &titledPromptBackend{fakeBackend: newFakeBackend()}
	cwd := canonicalTempDir(t)

	sessionID := "sess-1"

	input := `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"` + cwd + `"}}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{"sessionId":"` + sessionID +
		`","prompt":[{"type":"text","text":"hello"}]}}` + "\n"
	msgs := runServe(t, input, backend)

	ups := updates(t, msgs, sessionID)

	var found bool
	for _, up := range ups {
		raw, ok := up.Update.(json.RawMessage)
		require.True(t, ok)

		var probe struct {
			SessionUpdate string `json:"sessionUpdate"`
			Title         string `json:"title"`
		}
		require.NoError(t, json.Unmarshal(raw, &probe))

		if probe.SessionUpdate == "session_info_update" {
			found = true
			assert.Equal(t, "auto title", probe.Title)
		}
	}

	assert.True(t, found, "session_info_update notification not forwarded")
}
