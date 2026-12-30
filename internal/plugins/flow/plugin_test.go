package flowplugin

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/mask"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/plugin/testdata"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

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

type mockHub struct{}

func (h *mockHub) RegisterChatCommand(cmd plugin.ChatCommand)      {}
func (h *mockHub) RegisterPreprocessor(fn plugin.PreprocessorFunc) {}
func (h *mockHub) Go(f func(ctx context.Context))                  {}
func (h *mockHub) Stop()                                           {}

func createTestState(t *testing.T, flowStore plugin.FlowStore) *plugin.State {
	t.Helper()

	tmpDir := t.TempDir()
	configPath := tmpDir + "/config.yml"
	cfg := `version: "1.0"`
	require.NoError(t, os.WriteFile(configPath, []byte(cfg), 0o644))

	cfgLoaded, err := config.Load(configPath)
	require.NoError(t, err)

	p := printer.GetDefault()
	clientFactory := testdata.NewClientFactory(t)
	maskService := mask.NewService(cfgLoaded)

	return &plugin.State{
		Config:           cfgLoaded,
		Printer:          p,
		ToolStore:        tools.NewStore(maskService),
		RequesterFactory: clientFactory,
		FlowStore:        flowStore,
	}
}

func TestPlugin_Init_HideTool(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		flows             []plugin.FlowInfo
		wantRegistered    []string
		wantNotRegistered []string
	}{
		{
			name: "flow with hide.tool true is not registered",
			flows: []plugin.FlowInfo{
				{Name: "visible-flow", Description: "Visible", HideTool: false},
				{Name: "hidden-flow", Description: "Hidden", HideTool: true},
			},
			wantRegistered:    []string{"flow_visible_flow"},
			wantNotRegistered: []string{"flow_hidden_flow"},
		},
		{
			name: "all flows visible",
			flows: []plugin.FlowInfo{
				{Name: "flow1", Description: "Flow 1", HideTool: false},
				{Name: "flow2", Description: "Flow 2", HideTool: false},
			},
			wantRegistered:    []string{"flow_flow1", "flow_flow2"},
			wantNotRegistered: []string{},
		},
		{
			name: "all flows hidden",
			flows: []plugin.FlowInfo{
				{Name: "flow1", Description: "Flow 1", HideTool: true},
				{Name: "flow2", Description: "Flow 2", HideTool: true},
			},
			wantRegistered:    []string{},
			wantNotRegistered: []string{"flow_flow1", "flow_flow2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			flowStore := &mockFlowStore{flows: tt.flows}
			state := createTestState(t, flowStore)

			p := &Plugin{}
			err := p.Init(state, &mockHub{})
			require.NoError(t, err)

			// Check that expected tools are registered
			registeredTools := state.ToolStore.Tools()
			registeredNames := make([]string, 0, len(registeredTools))
			for _, tool := range registeredTools {
				registeredNames = append(registeredNames, tool.Definition().Function.Name)
			}

			for _, wantTool := range tt.wantRegistered {
				assert.Contains(t, registeredNames, wantTool, "expected tool %s to be registered", wantTool)
			}

			for _, notWantTool := range tt.wantNotRegistered {
				assert.NotContains(t, registeredNames, notWantTool, "expected tool %s to NOT be registered", notWantTool)
			}
		})
	}
}
