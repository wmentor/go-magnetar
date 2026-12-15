package flowcmdplugin

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

type mockHub struct {
	commands []plugin.ChatCommand
}

func (h *mockHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	h.commands = append(h.commands, cmd)
}

func (h *mockHub) RegisterPreprocessor(fn plugin.PreprocessorFunc) {}

func (h *mockHub) Go(f func(ctx context.Context)) {}

func (h *mockHub) Stop() {}

func TestCommandAliases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		checkName string
		wantMatch bool
	}{
		{"primary name", "flow", true},
		{"removed alias", "fl", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			hub := &mockHub{}
			require.NoError(t, (&Plugin{}).Init(&plugin.State{}, hub))
			require.Len(t, hub.commands, 1)

			cmd := hub.commands[0]
			assert.Equal(t, "flow", cmd.Name)
			assert.Empty(t, cmd.Aliases)

			// Mirrors matchCommand: name or alias, case-insensitive.
			name := strings.ToLower(tt.checkName)
			matched := cmd.Name == name || slices.Contains(cmd.Aliases, name)
			assert.Equal(t, tt.wantMatch, matched, "match for %q", tt.checkName)
		})
	}
}
