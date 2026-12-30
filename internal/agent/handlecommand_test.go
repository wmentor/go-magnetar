package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// mockFlowStore implements plugin.FlowStore for testing
type mockFlowStore struct {
	flows    []plugin.FlowInfo
	execFunc func(ctx context.Context, flowName string, input string) error
}

func (m *mockFlowStore) List() []plugin.FlowInfo {
	return m.flows
}

func (m *mockFlowStore) Exec(ctx context.Context, flowName string, input string) error {
	if m.execFunc != nil {
		return m.execFunc(ctx, flowName, input)
	}
	return nil
}

func (m *mockFlowStore) Restore(ctx context.Context, checkpointPath string) error {
	return nil
}

func TestHandleCommand_DirectFlowInvocation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		input          string
		flows          []plugin.FlowInfo
		execCalled     bool
		expectedFlow   string
		expectedInput  string
		expectError    bool
		expectedOutput string
	}{
		{
			name:          "flow with message",
			input:         "/dev-feature implement login",
			flows:         []plugin.FlowInfo{{Name: "dev-feature", Description: "Development workflow"}},
			execCalled:    true,
			expectedFlow:  "dev-feature",
			expectedInput: "implement login",
		},
		{
			name:          "flow without message",
			input:         "/scan-flow",
			flows:         []plugin.FlowInfo{{Name: "scan-flow", Description: "Security scan"}},
			execCalled:    true,
			expectedFlow:  "scan-flow",
			expectedInput: "",
		},
		{
			name:          "flow case insensitive",
			input:         "/DEV-FEATURE test",
			flows:         []plugin.FlowInfo{{Name: "dev-feature", Description: "Development workflow"}},
			execCalled:    true,
			expectedFlow:  "dev-feature",
			expectedInput: "test",
		},
		{
			name:        "unknown flow returns error",
			input:       "/unknown-flow test",
			flows:       []plugin.FlowInfo{{Name: "dev-feature", Description: "Development workflow"}},
			execCalled:  false,
			expectError: true,
		},
		{
			name:           "flow execution failure",
			input:          "/dev-feature test",
			flows:          []plugin.FlowInfo{{Name: "dev-feature", Description: "Development workflow"}},
			execCalled:     true,
			expectedFlow:   "dev-feature",
			expectedInput:  "test",
			expectedOutput: "Flow execution failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			execCalled := false
			var executedFlow, executedInput string

			flowStore := &mockFlowStore{
				flows: tt.flows,
				execFunc: func(ctx context.Context, flowName string, input string) error {
					execCalled = true
					executedFlow = flowName
					executedInput = input
					if tt.expectedOutput == "Flow execution failed" {
						return assert.AnError
					}
					return nil
				},
			}

			state := &plugin.State{
				FlowStore: flowStore,
			}

			agent := &Agent{}
			resp, err := agent.HandleCommand(context.Background(), tt.input, nil, state)

			if tt.expectError {
				require.Error(t, err)
				assert.Equal(t, plugin.ErrNoCommand, err)
				assert.False(t, execCalled)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.True(t, execCalled, "Exec should have been called")
			assert.Equal(t, tt.expectedFlow, executedFlow)
			assert.Equal(t, tt.expectedInput, executedInput)

			if tt.expectedOutput == "Flow execution failed" {
				assert.Contains(t, resp.Stdout, "Flow execution failed")
			} else {
				assert.Contains(t, resp.Stdout, "completed successfully")
			}
		})
	}
}

func TestHandleCommand_FlowVsCommand(t *testing.T) {
	t.Parallel()

	// Test that registered commands take precedence over flows
	flowStore := &mockFlowStore{
		flows: []plugin.FlowInfo{{Name: "help", Description: "A flow named help"}},
		execFunc: func(ctx context.Context, flowName string, input string) error {
			t.Error("Flow Exec should not be called when command exists")
			return nil
		},
	}

	state := &plugin.State{
		FlowStore: flowStore,
	}

	// Register a "help" command
	commands := []plugin.ChatCommand{
		{
			Name: "help",
			Help: "Show help",
			Execute: func(ctx context.Context, input *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
				return &plugin.ChatCommandResponse{
					Stdout: "Help from command",
				}, nil
			},
		},
	}

	agent := &Agent{}
	resp, err := agent.HandleCommand(context.Background(), "/help", commands, state)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "Help from command", resp.Stdout)
}
