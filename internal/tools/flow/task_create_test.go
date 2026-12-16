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

func TestTaskCreateTool_Name(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskCreateTool(p)

	assert.Equal(t, "task_create", tool.Name())
}

func TestTaskCreateTool_Description(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskCreateTool(p)

	assert.NotEmpty(t, tool.Description())
}

func TestTaskCreateTool_Exec_NilParams(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskCreateTool(p)

	_, err := tool.Exec(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid params")
}

func TestTaskCreateTool_Exec_NoActiveFlow(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskCreateTool(p)

	params := &TaskCreateParams{
		TaskType:    "test-task",
		Description: "Test description",
		State:       "new",
	}

	_, err := tool.Exec(context.Background(), params)
	assert.ErrorIs(t, err, flow.ErrNoActiveFlow)
}

func TestTaskCreateTool_Exec_EmptyTaskType(t *testing.T) {
	t.Parallel()

	// Create a flow with an agent that will call task_create
	f := &flow.Flow{
		Name: "test-flow",
		Transitions: []flow.Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Process: {{task.description}}",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Call task_create with empty task_type
					p := printer.New(io.Discard, false)
					tool := NewTaskCreateTool(p)
					params := &TaskCreateParams{
						TaskType:    "",
						Description: "Test description",
						State:       "new",
					}

					_, err := tool.Exec(ctx, params)
					require.Error(t, err)
					assert.Contains(t, err.Error(), "task_type is required")

					// Complete the flow
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)
					err = engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)

					return "processed", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)
}

func TestTaskCreateTool_Exec_EmptyDescription(t *testing.T) {
	t.Parallel()

	f := &flow.Flow{
		Name: "test-flow",
		Transitions: []flow.Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Process: {{task.description}}",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Call task_create with empty description
					p := printer.New(io.Discard, false)
					tool := NewTaskCreateTool(p)
					params := &TaskCreateParams{
						TaskType:    "test-task",
						Description: "",
						State:       "new",
					}

					_, err := tool.Exec(ctx, params)
					require.Error(t, err)
					assert.Contains(t, err.Error(), "description is required")

					// Complete the flow
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)
					err = engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)

					return "processed", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)
}

func TestTaskCreateTool_Exec_EmptyState_DefaultsToNew(t *testing.T) {
	t.Parallel()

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
				TaskType: "new-task",
				State:    "new",
				Agent:    "agent2",
				Prompt:   "Handle new task",
			},
		},
	}

	createdTaskID := ""

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Call task_create with empty state (should default to "new")
					p := printer.New(io.Discard, false)
					tool := NewTaskCreateTool(p)
					params := &TaskCreateParams{
						TaskType:    "new-task",
						Description: "New task description",
						State:       "", // Empty state
					}

					result, err := tool.Exec(ctx, params)
					require.NoError(t, err)

					resp, ok := result.(*tools.Response)
					require.True(t, ok)
					assert.Equal(t, tools.StatusOK, resp.Status)
					assert.Contains(t, resp.Result, "Task created:")

					// Extract task ID from result
					createdTaskID = resp.Result[len("Task created: "):]

					// Complete the first task
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)
					err = engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)

					return "processed", nil
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Verify the new task has state "new"
					taskID := flow.TaskIDFromContext(ctx)
					assert.Equal(t, createdTaskID, taskID)

					// Complete the new task
					engine := flow.EngineFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)

					return "handled", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	assert.NotEmpty(t, createdTaskID)
}

func TestTaskCreateTool_Exec_CustomState(t *testing.T) {
	t.Parallel()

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
				TaskType: "custom-task",
				State:    "custom-state",
				Agent:    "agent2",
				Prompt:   "Handle custom task",
			},
		},
	}

	createdTaskID := ""

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Call task_create with custom state
					p := printer.New(io.Discard, false)
					tool := NewTaskCreateTool(p)
					params := &TaskCreateParams{
						TaskType:    "custom-task",
						Description: "Custom task description",
						State:       "custom-state",
					}

					result, err := tool.Exec(ctx, params)
					require.NoError(t, err)

					resp, ok := result.(*tools.Response)
					require.True(t, ok)
					assert.Equal(t, tools.StatusOK, resp.Status)

					createdTaskID = resp.Result[len("Task created: "):]

					// Complete the first task
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)
					err = engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)

					return "processed", nil
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Verify the new task has custom state
					taskID := flow.TaskIDFromContext(ctx)
					assert.Equal(t, createdTaskID, taskID)

					// Complete the custom task
					engine := flow.EngineFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)

					return "handled", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	assert.NotEmpty(t, createdTaskID)
}

func TestTaskCreateTool_Exec_Integration(t *testing.T) {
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
				TaskType: "sub-task",
				State:    "new",
				Agent:    "agent2",
				Prompt:   "Handle sub-task: {{task.description}}",
			},
		},
	}

	agent1Called := false
	agent2Called := false
	createdTaskID := ""

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agent1Called = true

					// Simulate agent calling task_create tool
					eng := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)

					// Create tool and call it
					p := printer.New(io.Discard, false)
					tool := NewTaskCreateTool(p)
					params := &TaskCreateParams{
						TaskType:    "sub-task",
						Description: "Sub-task work",
						State:       "new",
					}

					result, err := tool.Exec(ctx, params)
					if err != nil {
						return "", err
					}

					// Verify result
					resp, ok := result.(*tools.Response)
					if !ok || resp.Status != tools.StatusOK {
						return "", errors.New("invalid response")
					}

					createdTaskID = resp.Result[len("Task created: "):]

					// Verify engine is not nil
					assert.NotNil(t, eng)
					assert.NotEmpty(t, taskID)

					// Complete the first task
					err = eng.ChangeState(taskID, "completed", "")
					if err != nil {
						return "", err
					}

					return "processed", nil
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agent2Called = true

					// Verify we're processing the created task
					taskID := flow.TaskIDFromContext(ctx)
					assert.Equal(t, createdTaskID, taskID)
					assert.Contains(t, input, "Sub-task work")

					// Complete the sub-task
					engine := flow.EngineFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "")
					if err != nil {
						return "", err
					}

					return "handled", nil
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
	assert.NotEmpty(t, createdTaskID, "task should have been created")
}
