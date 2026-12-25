package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// newACPTestState builds a plugin.State with only Config set from YAML content.
func newACPTestState(t *testing.T, yaml string) *plugin.State {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yml")

	content := "version: \"1.0\"\n" + yaml
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	return &plugin.State{Config: cfg}
}

func TestACPSessionMaxSessions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		yaml string
		want int
	}{
		{name: "default 30", yaml: "", want: 30},
		{
			name: "explicit limit",
			yaml: "acp:\n  session:\n    max_sessions: 10\n",
			want: 10,
		},
		{
			name: "zero disables retention",
			yaml: "acp:\n  session:\n    max_sessions: 0\n",
			want: 0,
		},
		{
			name: "negative disables retention",
			yaml: "acp:\n  session:\n    max_sessions: -1\n",
			want: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := newACPTestState(t, tt.yaml)

			if got := acpSessionMaxSessions(state); got != tt.want {
				t.Fatalf("acpSessionMaxSessions() = %v, want %v", got, tt.want)
			}
		})
	}
}
