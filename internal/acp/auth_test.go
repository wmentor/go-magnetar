package acp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// authBackend is a fakeBackend extended with the optional AuthProvider
// interface. required and methods are configurable per test.
type authBackend struct {
	*fakeBackend

	required      bool
	methods       []TerminalAuthDescriptor
	authErr       error
	authenticated []string
}

func newAuthBackend(required bool) *authBackend {
	return &authBackend{
		fakeBackend: newFakeBackend(),
		required:    required,
		methods:     []TerminalAuthDescriptor{NewTerminalSetupDescriptor()},
	}
}

func (b *authBackend) AuthMethods() []TerminalAuthDescriptor {
	return b.methods
}

func (b *authBackend) AuthRequired() bool {
	return b.required
}

func (b *authBackend) Authenticate(_ context.Context, methodID string) error {
	b.authenticated = append(b.authenticated, methodID)

	return b.authErr
}

// terminalInitLine builds an initialize request with the given terminal
// auth client capability.
func terminalInitLine(t *testing.T, terminal bool) string {
	t.Helper()

	line, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion":    1,
			"clientCapabilities": map[string]any{"auth": map[string]any{"terminal": terminal}},
		},
	})
	require.NoError(t, err)

	return string(line)
}

func TestServeInitializeAuthMethods(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		backend      func() SessionBackend
		terminalCap  bool
		withCapField bool
		wantMethods  int
	}{
		{
			name:         "plain backend advertises no methods",
			backend:      func() SessionBackend { return newFakeBackend() },
			terminalCap:  true,
			withCapField: true,
			wantMethods:  0,
		},
		{
			name:         "auth backend without client capability advertises nothing",
			backend:      func() SessionBackend { return newAuthBackend(true) },
			terminalCap:  false,
			withCapField: true,
			wantMethods:  0,
		},
		{
			name:         "auth backend without capabilities field advertises nothing",
			backend:      func() SessionBackend { return newAuthBackend(true) },
			withCapField: false,
			wantMethods:  0,
		},
		{
			name:         "auth backend with terminal capability advertises terminal method",
			backend:      func() SessionBackend { return newAuthBackend(true) },
			terminalCap:  true,
			withCapField: true,
			wantMethods:  1,
		},
		{
			name:         "configured auth backend still advertises the method",
			backend:      func() SessionBackend { return newAuthBackend(false) },
			terminalCap:  true,
			withCapField: true,
			wantMethods:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			line := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}`
			if tt.withCapField {
				line = terminalInitLine(t, tt.terminalCap)
			}

			msgs := runServe(t, line+"\n", tt.backend())
			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)

			var result initializeResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			require.Len(t, result.AuthMethods, tt.wantMethods)

			if tt.wantMethods == 0 {
				return
			}

			raw, err := json.Marshal(result.AuthMethods[0])
			require.NoError(t, err)

			var desc TerminalAuthDescriptor

			require.NoError(t, json.Unmarshal(raw, &desc))
			assert.Equal(t, AuthMethodIDTerminalSetup, desc.ID)
			assert.Equal(t, "terminal", desc.Type)
			assert.Equal(t, []string{"--setup"}, desc.Args)
			assert.NotEmpty(t, desc.Name)
		})
	}
}

func TestServeAuthRequiredGatesSessions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		line     string
		required bool
		wantCode int // 0 means success
	}{
		{
			name:     "session/new rejected while auth required",
			line:     `{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp"}}`,
			required: true,
			wantCode: codeAuthRequired,
		},
		{
			name:     "session/new succeeds when configured",
			line:     `{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp"}}`,
			required: false,
			wantCode: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msgs := runServe(t, tt.line+"\n", newAuthBackend(tt.required))
			resp := findByID(t, msgs, 2)

			if tt.wantCode == 0 {
				require.Nil(t, resp.Error)

				return
			}

			require.NotNil(t, resp.Error)
			assert.Equal(t, tt.wantCode, resp.Error.Code)
			assert.Contains(t, resp.Error.Message, "authentication required")

			// The error data must carry the available auth methods so the
			// client can start the terminal setup flow.
			data, err := json.Marshal(resp.Error.Data)
			require.NoError(t, err)

			var payload struct {
				AuthMethods []TerminalAuthDescriptor `json:"authMethods"`
			}

			require.NoError(t, json.Unmarshal(data, &payload))
			require.Len(t, payload.AuthMethods, 1)
			assert.Equal(t, "terminal", payload.AuthMethods[0].Type)
			assert.Equal(t, []string{"--setup"}, payload.AuthMethods[0].Args)
		})
	}
}

func TestServeAuthenticateAuthProvider(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		line     string
		authErr  error
		wantCode int // 0 means success
	}{
		{
			name:     "terminal method rejected as out-of-band",
			line:     `{"jsonrpc":"2.0","id":7,"method":"authenticate","params":{"methodId":"terminal-setup"}}`,
			authErr:  ErrInvalidAuthMethod,
			wantCode: codeInvalidParams,
		},
		{
			name:     "unknown method rejected",
			line:     `{"jsonrpc":"2.0","id":7,"method":"authenticate","params":{"methodId":"oauth"}}`,
			authErr:  ErrInvalidAuthMethod,
			wantCode: codeInvalidParams,
		},
		{
			name:     "malformed params rejected",
			line:     `{"jsonrpc":"2.0","id":7,"method":"authenticate","params":"oops"}`,
			wantCode: codeInvalidParams,
		},
		{
			name:     "backend authenticate success",
			line:     `{"jsonrpc":"2.0","id":7,"method":"authenticate","params":{"methodId":"agent"}}`,
			wantCode: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newAuthBackend(true)
			backend.authErr = tt.authErr

			msgs := runServe(t, tt.line+"\n", backend)
			resp := findByID(t, msgs, 7)

			if tt.wantCode == 0 {
				require.Nil(t, resp.Error)
				assert.JSONEq(t, `{}`, string(resp.Result))

				return
			}

			require.NotNil(t, resp.Error)
			assert.Equal(t, tt.wantCode, resp.Error.Code)
		})
	}
}

func TestServeInitializeAuthCapabilityShapes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		capabilities string
		wantMethods  int
	}{
		{
			name:         "spec shape auth.terminal",
			capabilities: `{"auth":{"terminal":true}}`,
			wantMethods:  1,
		},
		{
			name:         "auth nested inside fs is not the spec shape and is ignored",
			capabilities: `{"fs":{"readTextFile":true,"writeTextFile":true,"auth":{"terminal":true}},"terminal":true}`,
			wantMethods:  0,
		},
		{
			name:         "top-level terminal without auth section is ignored",
			capabilities: `{"terminal":true}`,
			wantMethods:  0,
		},
		{
			name:         "fs capabilities without auth",
			capabilities: `{"fs":{"readTextFile":true,"writeTextFile":true}}`,
			wantMethods:  0,
		},
		{
			name:         "auth.terminal false",
			capabilities: `{"auth":{"terminal":false}}`,
			wantMethods:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			line := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,` +
				`"clientCapabilities":` + tt.capabilities + `}}`

			msgs := runServe(t, line+"\n", newAuthBackend(true))
			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)

			var result initializeResult

			require.NoError(t, json.Unmarshal(resp.Result, &result))
			assert.Len(t, result.AuthMethods, tt.wantMethods)
		})
	}
}

func TestNewTerminalSetupDescriptor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "descriptor shape"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			desc := NewTerminalSetupDescriptor()
			assert.Equal(t, AuthMethodIDTerminalSetup, desc.ID)
			assert.Equal(t, "terminal", desc.Type)
			assert.Equal(t, []string{"--setup"}, desc.Args)
			assert.NotEmpty(t, desc.Name)
			assert.NotEmpty(t, desc.Description)
			assert.Empty(t, desc.Env)
		})
	}
}
