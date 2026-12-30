package flow

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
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

func TestFlowTool_Name(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		flowName string
		want     string
	}{
		{
			name:     "simple name",
			flowName: "scan",
			want:     "flow_scan",
		},
		{
			name:     "name with hyphens",
			flowName: "code-review",
			want:     "flow_code_review",
		},
		{
			name:     "complex name",
			flowName: "my-complex-flow",
			want:     "flow_my_complex_flow",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			state := &plugin.State{
				Printer: printer.New(io.Discard, false),
			}
			tool := NewFlowTool(tt.flowName, state)
			assert.Equal(t, tt.want, tool.Name())
		})
	}
}

func TestFlowTool_Description(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		flowName    string
		flowStore   plugin.FlowStore
		wantContain string
	}{
		{
			name:        "with flow store and description",
			flowName:    "test-flow",
			flowStore:   &mockFlowStore{flows: []plugin.FlowInfo{{Name: "test-flow", Description: "Test flow description"}}},
			wantContain: "Test flow description",
		},
		{
			name:        "with flow store but no matching flow",
			flowName:    "test-flow",
			flowStore:   &mockFlowStore{flows: []plugin.FlowInfo{{Name: "other-flow", Description: "Other flow"}}},
			wantContain: "Execute flow test-flow",
		},
		{
			name:        "without flow store",
			flowName:    "test-flow",
			flowStore:   nil,
			wantContain: "Execute flow test-flow",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			state := &plugin.State{
				Printer:   printer.New(io.Discard, false),
				FlowStore: tt.flowStore,
			}
			tool := NewFlowTool(tt.flowName, state)
			desc := tool.Description()
			assert.Contains(t, desc, tt.wantContain)
		})
	}
}

func TestFlowTool_Exec_NilParams(t *testing.T) {
	t.Parallel()

	state := &plugin.State{
		Printer: printer.New(io.Discard, false),
	}
	tool := NewFlowTool("test-flow", state)

	_, err := tool.Exec(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid params")
}

func TestFlowTool_Exec_EmptyMessage(t *testing.T) {
	t.Parallel()

	state := &plugin.State{
		Printer: printer.New(io.Discard, false),
	}
	tool := NewFlowTool("test-flow", state)

	params := &FlowParams{Message: ""}
	_, err := tool.Exec(context.Background(), params)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "message is required")
}

func TestFlowTool_Exec_NoFlowStore(t *testing.T) {
	t.Parallel()

	state := &plugin.State{
		Printer:   printer.New(io.Discard, false),
		FlowStore: nil,
	}
	tool := NewFlowTool("test-flow", state)

	params := &FlowParams{Message: "test message"}
	_, err := tool.Exec(context.Background(), params)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "flow store is not available")
}

func TestFlowTool_Exec_Success(t *testing.T) {
	t.Parallel()

	execCalled := false
	var capturedFlowName, capturedInput string

	flowStore := &mockFlowStore{
		flows: []plugin.FlowInfo{{Name: "test-flow", Description: "Test flow"}},
		execFunc: func(ctx context.Context, flowName string, input string) error {
			execCalled = true
			capturedFlowName = flowName
			capturedInput = input
			return nil
		},
	}

	state := &plugin.State{
		Printer:   printer.New(io.Discard, false),
		FlowStore: flowStore,
	}
	tool := NewFlowTool("test-flow", state)

	params := &FlowParams{Message: "test message"}
	result, err := tool.Exec(context.Background(), params)

	require.NoError(t, err)
	assert.True(t, execCalled, "Exec should have been called")
	assert.Equal(t, "test-flow", capturedFlowName)
	assert.Equal(t, "test message", capturedInput)

	resp, ok := result.(*tools.Response)
	require.True(t, ok)
	assert.Equal(t, tools.StatusOK, resp.Status)
	assert.Contains(t, resp.Result, "test-flow")
	assert.Contains(t, resp.Result, "executed successfully")
}

func TestFlowTool_Exec_Error(t *testing.T) {
	t.Parallel()

	expectedErr := errors.New("flow execution failed")
	flowStore := &mockFlowStore{
		flows: []plugin.FlowInfo{{Name: "test-flow", Description: "Test flow"}},
		execFunc: func(ctx context.Context, flowName string, input string) error {
			return expectedErr
		},
	}

	state := &plugin.State{
		Printer:   printer.New(io.Discard, false),
		FlowStore: flowStore,
	}
	tool := NewFlowTool("test-flow", state)

	params := &FlowParams{Message: "test message"}
	_, err := tool.Exec(context.Background(), params)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to execute flow")
	assert.Contains(t, err.Error(), "test-flow")
}
