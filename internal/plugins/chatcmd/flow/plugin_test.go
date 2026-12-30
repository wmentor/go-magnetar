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

type mockFlowStore struct {
	flows []plugin.FlowInfo
}

func (m *mockFlowStore) List() []plugin.FlowInfo {
	return m.flows
}

func (m *mockFlowStore) Exec(ctx context.Context, flowName string, input string) error {
	return nil
}

func (m *mockFlowStore) Restore(ctx context.Context, checkpointPath string) error {
	return nil
}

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

func TestExecute_ListFlows_HideCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		flows          []plugin.FlowInfo
		wantContains   []string
		wantNotContain []string
	}{
		{
			name: "flow with hide.command true is not listed",
			flows: []plugin.FlowInfo{
				{Name: "visible-flow", Description: "Visible flow", HideCommand: false},
				{Name: "hidden-flow", Description: "Hidden flow", HideCommand: true},
			},
			wantContains:   []string{"visible-flow"},
			wantNotContain: []string{"hidden-flow"},
		},
		{
			name: "all flows visible",
			flows: []plugin.FlowInfo{
				{Name: "flow1", Description: "Flow 1", HideCommand: false},
				{Name: "flow2", Description: "Flow 2", HideCommand: false},
			},
			wantContains:   []string{"flow1", "flow2"},
			wantNotContain: []string{},
		},
		{
			name: "all flows hidden",
			flows: []plugin.FlowInfo{
				{Name: "flow1", Description: "Flow 1", HideCommand: true},
				{Name: "flow2", Description: "Flow 2", HideCommand: true},
			},
			wantContains:   []string{},
			wantNotContain: []string{"flow1", "flow2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			flowStore := &mockFlowStore{flows: tt.flows}
			state := &plugin.State{FlowStore: flowStore}

			hub := &mockHub{}
			p := &Plugin{}
			require.NoError(t, p.Init(state, hub))
			require.Len(t, hub.commands, 1)

			cmd := hub.commands[0]
			resp, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: ""})
			require.NoError(t, err)
			require.NotNil(t, resp)

			output := resp.Stdout

			for _, want := range tt.wantContains {
				assert.Contains(t, output, want, "expected output to contain %q", want)
			}

			for _, notWant := range tt.wantNotContain {
				assert.NotContains(t, output, notWant, "expected output to NOT contain %q", notWant)
			}
		})
	}
}
