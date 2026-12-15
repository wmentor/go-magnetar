package flow

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// mockAgent implements flow.Agent for testing
type mockAgent struct {
	askFunc func(ctx context.Context, input string) (string, error)
}

func (m *mockAgent) Ask(ctx context.Context, input string) (string, error) {
	if m.askFunc != nil {
		return m.askFunc(ctx, input)
	}
	return "mock response", nil
}

// mockAgentStore implements flow.AgentAdapter for testing
type mockAgentStore struct {
	agents map[string]*mockAgent
}

func (m *mockAgentStore) Get(name string) (flow.Agent, error) {
	if agent, ok := m.agents[name]; ok {
		return agent, nil
	}
	return nil, errors.New("agent not found: " + name)
}

func TestTaskStateTool_Name(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskStateTool(p)

	assert.Equal(t, "task_state", tool.Name())
}

func TestTaskStateTool_Description(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskStateTool(p)

	assert.NotEmpty(t, tool.Description())
}

func TestTaskStateTool_Exec_NilParams(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskStateTool(p)

	_, err := tool.Exec(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid params")
}

func TestTaskStateTool_Exec_NoActiveFlow(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskStateTool(p)

	params := &TaskStateParams{
		State:   "done",
		Context: "test context",
	}

	_, err := tool.Exec(context.Background(), params)
	assert.ErrorIs(t, err, flow.ErrNoActiveFlow)
}

func TestTaskStateTool_Exec_Integration(t *testing.T) {
	t.Parallel()

	// This test verifies the tool works when called from within an agent during flow execution
	f := &flow.Flow{
		Name: "test-flow",
		Transitions: []flow.Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Process: {{task.description}}",
			},
			{
				TaskType: "test-flow",
				State:    "review",
				Agent:    "agent2",
				Prompt:   "Review the work",
			},
		},
	}

	agent1Called := false
	agent2Called := false

	// Create a mock agent store
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agent1Called = true

					// Simulate agent calling task_state tool
					eng := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)

					// Create tool and call it
					p := printer.New(io.Discard, false)
					tool := NewTaskStateTool(p)
					params := &TaskStateParams{
						State:   "review",
						Context: "Work completed, ready for review",
					}

					result, err := tool.Exec(ctx, params)
					if err != nil {
						return "", err
					}

					// Verify result
					resp, ok := result.(*tools.Response)
					if !ok || resp.Status != tools.StatusOK {
						return "", assert.AnError
					}

					// Verify state was changed by checking if we can find a transition for "review"
					// This indirectly verifies the state change worked
					assert.NotNil(t, eng)
					assert.NotEmpty(t, taskID)

					return "processed", nil
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agent2Called = true

					// Verify we're in the review state (this transition only matches review state)
					eng := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)

					assert.NotNil(t, eng)
					assert.NotEmpty(t, taskID)

					// Change state to completed to terminate the flow
					p := printer.New(io.Discard, false)
					tool := NewTaskStateTool(p)
					params := &TaskStateParams{
						State:   "completed",
						Context: "Review finished",
					}
					_, err := tool.Exec(ctx, params)
					if err != nil {
						return "", err
					}

					return "reviewed", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	assert.True(t, agent1Called, "agent1 should have been called")
	assert.True(t, agent2Called, "agent2 should have been called")
}
