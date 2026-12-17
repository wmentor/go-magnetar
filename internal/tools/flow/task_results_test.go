package flow

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

func TestTaskResultsTool_Name(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskResultsTool(p)

	assert.Equal(t, "task_results", tool.Name())
}

func TestTaskResultsTool_Description(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskResultsTool(p)

	assert.NotEmpty(t, tool.Description())
}

func TestTaskResultsTool_Exec_NilParams(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskResultsTool(p)

	_, err := tool.Exec(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid params")
}

func TestTaskResultsTool_Exec_EmptyType(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskResultsTool(p)

	params := &TaskResultsParams{Type: ""}
	_, err := tool.Exec(context.Background(), params)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "type parameter is required")
}

func TestTaskResultsTool_Exec_NoActiveFlow(t *testing.T) {
	t.Parallel()

	p := printer.New(io.Discard, false)
	tool := NewTaskResultsTool(p)

	params := &TaskResultsParams{Type: "test-type"}
	_, err := tool.Exec(context.Background(), params)
	assert.ErrorIs(t, err, flow.ErrNoActiveFlow)
}

func TestTaskResultsTool_Exec_Integration(t *testing.T) {
	t.Parallel()

	// Create a flow with multiple tasks of different types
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
				TaskType: "scan-group",
				State:    "new",
				Agent:    "agent2",
				Prompt:   "Scan group: {{task.description}}",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Create multiple scan-group tasks
					engine := flow.EngineFromContext(ctx)

					taskID1, err := engine.CreateTask("scan-group", "Group 1", "new")
					require.NoError(t, err)

					taskID2, err := engine.CreateTask("scan-group", "Group 2", "new")
					require.NoError(t, err)

					taskID3, err := engine.CreateTask("scan-group", "Group 3", "new")
					require.NoError(t, err)

					// Complete the initial task
					initialTaskID := flow.TaskIDFromContext(ctx)
					err = engine.ChangeState(initialTaskID, "completed", "")
					require.NoError(t, err)

					// Store task IDs for later use
					_ = taskID1
					_ = taskID2
					_ = taskID3

					return "processed", nil
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Simulate scanning and adding results
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)

					// Add context data (simulating scan results)
					err := engine.ChangeState(taskID, "completed", "Found 3 issues in "+taskID)
					require.NoError(t, err)

					// Return result that will be added to context
					return "scan complete for " + taskID, nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Now test the task_results tool
	// We need to create a context with the engine
	ctx := flow.ContextWithEngine(context.Background(), engine, "test-task")

	tool := NewTaskResultsTool(p)
	params := &TaskResultsParams{Type: "scan-group"}

	result, err := tool.Exec(ctx, params)
	require.NoError(t, err)

	resp, ok := result.(*tools.Response)
	require.True(t, ok)
	assert.Equal(t, tools.StatusOK, resp.Status)

	// Verify the result contains information about the 3 completed tasks
	assert.Contains(t, resp.Result, "Results from 3 completed \"scan-group\" tasks")
	// The last context entry is the agent's response, not the ChangeState data
	assert.Contains(t, resp.Result, "scan complete for")
}

func TestTaskResultsTool_Exec_NoTasks(t *testing.T) {
	t.Parallel()

	f := &flow.Flow{
		Name: "test-flow",
		Transitions: []flow.Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Process",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)
					return "done", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Test task_results for a type with no completed tasks
	ctx := flow.ContextWithEngine(context.Background(), engine, "test-task")

	tool := NewTaskResultsTool(p)
	params := &TaskResultsParams{Type: "non-existent-type"}

	result, err := tool.Exec(ctx, params)
	require.NoError(t, err)

	resp, ok := result.(*tools.Response)
	require.True(t, ok)
	assert.Equal(t, tools.StatusOK, resp.Status)
	assert.Contains(t, resp.Result, "Results from 0 completed \"non-existent-type\" tasks")
}

func TestTaskResultsTool_Exec_TasksWithoutContext(t *testing.T) {
	t.Parallel()

	// Create a simple flow
	f := &flow.Flow{
		Name: "test-flow",
		Transitions: []flow.Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Process",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)
					return "done", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Manually create tasks without context (simulating tasks that completed without agent execution)
	_, err = engine.CreateTask("scan-group", "Group 1", "completed")
	require.NoError(t, err)

	_, err = engine.CreateTask("scan-group", "Group 2", "completed")
	require.NoError(t, err)

	// Now test the task_results tool
	ctx := flow.ContextWithEngine(context.Background(), engine, "test-task")

	tool := NewTaskResultsTool(p)
	params := &TaskResultsParams{Type: "scan-group"}

	result, err := tool.Exec(ctx, params)
	require.NoError(t, err)

	resp, ok := result.(*tools.Response)
	require.True(t, ok)
	assert.Equal(t, tools.StatusOK, resp.Status)

	// Verify the result contains "(no results)" for tasks without context
	assert.Contains(t, resp.Result, "Results from 2 completed \"scan-group\" tasks")
	assert.Contains(t, resp.Result, "(no results)")
}

func TestTaskResultsTool_Exec_MixedStates(t *testing.T) {
	t.Parallel()

	// Create a simple flow
	f := &flow.Flow{
		Name: "test-flow",
		Transitions: []flow.Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Process",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := flow.EngineFromContext(ctx)
					taskID := flow.TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)
					return "done", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := flow.NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Manually create tasks with different states
	taskID1, err := engine.CreateTask("scan-group", "Group 1 - will complete", "completed")
	require.NoError(t, err)
	err = engine.ChangeState(taskID1, "completed", "Result from task 1")
	require.NoError(t, err)

	taskID2, err := engine.CreateTask("scan-group", "Group 2 - will be stuck", "stuck")
	require.NoError(t, err)
	err = engine.ChangeState(taskID2, "stuck", "")
	require.NoError(t, err)

	taskID3, err := engine.CreateTask("scan-group", "Group 3 - will complete", "completed")
	require.NoError(t, err)
	err = engine.ChangeState(taskID3, "completed", "Result from task 3")
	require.NoError(t, err)

	_, err = engine.CreateTask("scan-group", "Group 4 - will stay new", "new")
	require.NoError(t, err)

	// Now test the task_results tool
	ctx := flow.ContextWithEngine(context.Background(), engine, "test-task")

	tool := NewTaskResultsTool(p)
	params := &TaskResultsParams{Type: "scan-group"}

	result, err := tool.Exec(ctx, params)
	require.NoError(t, err)

	resp, ok := result.(*tools.Response)
	require.True(t, ok)
	assert.Equal(t, tools.StatusOK, resp.Status)

	// Verify only completed tasks are included (2 out of 4)
	assert.Contains(t, resp.Result, "Results from 2 completed \"scan-group\" tasks")
	assert.Contains(t, resp.Result, "Result from task 1")
	assert.Contains(t, resp.Result, "Result from task 3")
	// Verify stuck and new tasks are NOT included
	assert.NotContains(t, resp.Result, "Group 2 - will be stuck")
	assert.NotContains(t, resp.Result, "Group 4 - will stay new")
}
