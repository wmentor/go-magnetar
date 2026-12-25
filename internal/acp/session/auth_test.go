package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/config"
)

// newAuthTestManager builds a Manager whose config comes from the given
// YAML fragment appended to the minimal valid config header.
func newAuthTestManager(t *testing.T, yaml string) *Manager {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yml")

	content := "version: \"1.0\"\n" + yaml
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	m, _ := newTestManager(t)
	m.state.Config = cfg

	return m
}

func TestManagerAuthRequired(t *testing.T) {
	// No t.Parallel: the env-resolution cases use t.Setenv, which forbids
	// parallel execution for this test and its subtests.
	tests := []struct {
		name     string
		yaml     string
		envKey   string // optional OPENAI key env for $env: resolution
		nilState bool
		want     bool
	}{
		{
			name: "missing api key requires auth",
			yaml: "",
			want: true,
		},
		{
			name: "placeholder api key requires auth",
			yaml: "profile: default\nprofiles:\n  default:\n    llm:\n      api_key: YOUR_API_KEY\n",
			want: true,
		},
		{
			name: "configured api key passes",
			yaml: "profile: default\nprofiles:\n  default:\n    llm:\n      api_key: sk-real-key\n",
			want: false,
		},
		{
			name:   "env-referenced key resolved",
			yaml:   "profile: default\nprofiles:\n  default:\n    llm:\n      api_key: $env:TEST_ACP_AUTH_KEY\n",
			envKey: "sk-from-env",
			want:   false,
		},
		{
			name:   "env-referenced key unset requires auth",
			yaml:   "profile: default\nprofiles:\n  default:\n    llm:\n      api_key: $env:TEST_ACP_AUTH_KEY_UNSET\n",
			envKey: "",
			want:   true,
		},
		{
			name:     "nil state requires auth",
			nilState: true,
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv forbids t.Parallel in this subtest; the parent test
			// runs in parallel with other tests.
			if tt.envKey != "" {
				t.Setenv("TEST_ACP_AUTH_KEY", tt.envKey)
			}

			m := newAuthTestManager(t, tt.yaml)
			if tt.nilState {
				m.state = nil
			}

			if got := m.AuthRequired(); got != tt.want {
				t.Fatalf("AuthRequired() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestManagerAuthMethods(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "terminal setup descriptor"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := newTestManager(t)

			methods := m.AuthMethods()
			if len(methods) != 1 {
				t.Fatalf("AuthMethods() returned %d methods, want 1", len(methods))
			}

			m0 := methods[0]
			if m0.ID != acp.AuthMethodIDTerminalSetup || m0.Type != "terminal" {
				t.Fatalf("AuthMethods()[0] = %+v, want terminal-setup/terminal", m0)
			}

			if len(m0.Args) != 1 || m0.Args[0] != "--setup" {
				t.Fatalf("AuthMethods()[0].Args = %v, want [--setup]", m0.Args)
			}
		})
	}
}

func TestManagerAuthenticate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		methodID string
	}{
		{name: "terminal method rejected", methodID: acp.AuthMethodIDTerminalSetup},
		{name: "unknown method rejected", methodID: "oauth"},
		{name: "empty method rejected", methodID: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := newTestManager(t)

			err := m.Authenticate(context.Background(), tt.methodID)
			if !errors.Is(err, acp.ErrInvalidAuthMethod) {
				t.Fatalf("Authenticate(%q) error = %v, want ErrInvalidAuthMethod", tt.methodID, err)
			}
		})
	}
}
