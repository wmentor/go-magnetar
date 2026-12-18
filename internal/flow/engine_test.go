package flow

import (
	"context"
	"errors"
	"io"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// mockAgent implements Agent for testing
type mockAgent struct {
	askFunc func(ctx context.Context, input string) (string, error)
}

func (m *mockAgent) Ask(ctx context.Context, input string) (string, error) {
	if m.askFunc != nil {
		return m.askFunc(ctx, input)
	}
	return "mock response", nil
}

// mockAgentStore implements AgentStore for testing
type mockAgentStore struct {
	agents map[string]*mockAgent
}

func (m *mockAgentStore) Get(name string) (Agent, error) {
	if agent, ok := m.agents[name]; ok {
		return agent, nil
	}
	return nil, errors.New("agent not found: " + name)
}

func TestEngine_NewEngine(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test prompt",
			},
		},
	}

	p := printer.New(io.Discard, false)
	store := &mockAgentStore{agents: make(map[string]*mockAgent)}

	engine := NewEngine(f, store, p)

	assert.NotNil(t, engine)
	assert.Equal(t, f, engine.flow)
	assert.Equal(t, store, engine.agentStore)
	assert.Equal(t, p, engine.printer)
	assert.Equal(t, 10, engine.maxTransitions) // default value
}

func TestEngine_NewEngine_WithMaxTransitions(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name:                  "test-flow",
		MaxTransitionsPerRule: 5,
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test prompt",
			},
		},
	}

	p := printer.New(io.Discard, false)
	store := &mockAgentStore{agents: make(map[string]*mockAgent)}

	engine := NewEngine(f, store, p)

	assert.Equal(t, 5, engine.maxTransitions)
}

func TestEngine_Run_SimpleFlow(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Process: {{task.description}}",
			},
			{
				TaskType: "test-flow",
				State:    "done",
				Agent:    "agent2",
				Prompt:   "Finalize",
			},
		},
	}

	agent1Called := false
	agent2Called := false

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agent1Called = true
					assert.Contains(t, input, "Process: test input")
					// Change state to done
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "done", "")
					require.NoError(t, err)
					return "processed", nil
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agent2Called = true
					assert.Equal(t, "Finalize", input)
					// Change state to completed to terminate the flow
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "")
					require.NoError(t, err)
					return "finalized", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	assert.True(t, agent1Called, "agent1 should have been called")
	assert.True(t, agent2Called, "agent2 should have been called")
}

func TestEngine_Run_NoTransition(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Change state to something that has no transition
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "unknown-state", "")
					require.NoError(t, err)
					return "response", nil
				},
			},
		},
	}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Task should be marked as completed when no transition is found
	task := engine.tasks["task-000001"]
	assert.Equal(t, "completed", task.State)
}

func TestEngine_Run_StuckDetection(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name:                  "test-flow",
		MaxTransitionsPerRule: 2,
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	callCount := 0
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					callCount++
					// Never change state, causing stuck detection
					return "response", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stuck task")

	// Should have called agent twice before getting stuck
	assert.Equal(t, 2, callCount)

	// Task should be marked as stuck
	task := engine.tasks["task-000001"]
	assert.Equal(t, "stuck", task.State)
}

func TestEngine_ChangeState(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	// Create a task
	task := &Task{
		ID:               "task-1",
		Type:             "test-flow",
		State:            "new",
		Description:      "test",
		TransitionCounts: make(map[string]int),
	}
	engine.tasks["task-1"] = task

	// Change state
	err := engine.ChangeState("task-1", "processing", "some context")
	require.NoError(t, err)

	assert.Equal(t, "processing", task.State)
	assert.Len(t, task.Context, 1)
	assert.Equal(t, "task_state", task.Context[0].Source)
	assert.Equal(t, "some context", task.Context[0].Data)
}

func TestEngine_ChangeState_TaskNotFound(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	err := engine.ChangeState("non-existent", "done", "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task not found")
}

func TestEngine_FindTransition(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "type1",
				State:    "state1",
				Agent:    "agent1",
				Prompt:   "prompt1",
			},
			{
				TaskType: "type2",
				State:    "state2",
				Agent:    "agent2",
				Prompt:   "prompt2",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	tests := []struct {
		name     string
		task     *Task
		expected *Transition
	}{
		{
			name: "match first transition",
			task: &Task{Type: "type1", State: "state1"},
			expected: &Transition{
				TaskType: "type1",
				State:    "state1",
				Agent:    "agent1",
				Prompt:   "prompt1",
			},
		},
		{
			name: "match second transition",
			task: &Task{Type: "type2", State: "state2"},
			expected: &Transition{
				TaskType: "type2",
				State:    "state2",
				Agent:    "agent2",
				Prompt:   "prompt2",
			},
		},
		{
			name:     "no match",
			task:     &Task{Type: "type3", State: "state3"},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := engine.findTransition(tt.task)
			if tt.expected == nil {
				assert.Nil(t, result)
			} else {
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestEngine_BuildPrompt(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	tests := []struct {
		name     string
		task     *Task
		template string
		expected string
	}{
		{
			name: "replace description",
			task: &Task{
				Description: "my task",
				State:       "new",
				Type:        "test",
			},
			template: "Process: {{task.description}}",
			expected: "Process: my task",
		},
		{
			name: "replace state",
			task: &Task{
				Description: "my task",
				State:       "processing",
				Type:        "test",
			},
			template: "State: {{task.state}}",
			expected: "State: processing",
		},
		{
			name: "replace type",
			task: &Task{
				Description: "my task",
				State:       "new",
				Type:        "analysis",
			},
			template: "Type: {{task.type}}",
			expected: "Type: analysis",
		},
		{
			name: "replace multiple placeholders",
			task: &Task{
				Description: "my task",
				State:       "new",
				Type:        "test",
			},
			template: "{{task.type}} - {{task.description}} ({{task.state}})",
			expected: "test - my task (new)",
		},
		{
			name: "replace context with entries",
			task: &Task{
				Description: "my task",
				State:       "new",
				Type:        "test",
				Context: []ContextEntry{
					{Source: "agent1", Data: "result1"},
					{Source: "agent2", Data: "result2"},
				},
			},
			template: "Context: {{task.context}}",
			expected: "Context: Task context:\n\n1. **agent1**: result1\n2. **agent2**: result2\n",
		},
		{
			name: "replace context with no entries",
			task: &Task{
				Description: "my task",
				State:       "new",
				Type:        "test",
				Context:     []ContextEntry{},
			},
			template: "Context: {{task.context}}",
			expected: "Context: ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := engine.buildPrompt(tt.task, tt.template)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEngine_CheckTransitionLimit(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name:                  "test-flow",
		MaxTransitionsPerRule: 3,
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	task := &Task{
		ID:               "task-1",
		Type:             "test-flow",
		State:            "new",
		TransitionCounts: make(map[string]int),
	}

	transition := &f.Transitions[0]

	// First two calls should succeed
	err := engine.checkTransitionLimit(task, transition)
	require.NoError(t, err)
	assert.Equal(t, 1, task.TransitionCounts["test-flow:new:agent1"])

	err = engine.checkTransitionLimit(task, transition)
	require.NoError(t, err)
	assert.Equal(t, 2, task.TransitionCounts["test-flow:new:agent1"])

	err = engine.checkTransitionLimit(task, transition)
	require.NoError(t, err)
	assert.Equal(t, 3, task.TransitionCounts["test-flow:new:agent1"])

	// Fourth call should trigger stuck detection
	err = engine.checkTransitionLimit(task, transition)
	assert.ErrorIs(t, err, ErrTaskStuck)
	assert.Equal(t, "stuck", task.State)
	assert.Equal(t, 4, task.TransitionCounts["test-flow:new:agent1"])
}

func TestEngine_CreateTask(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	// Create first task
	taskID1, err := engine.CreateTask("type-a", "First task", "new")
	require.NoError(t, err)
	assert.NotEmpty(t, taskID1)

	// Verify task exists in engine's task map
	task1, ok := engine.tasks[taskID1]
	require.True(t, ok)
	assert.Equal(t, "type-a", task1.Type)
	assert.Equal(t, "First task", task1.Description)
	assert.Equal(t, "new", task1.State)
	assert.NotNil(t, task1.Context)
	assert.NotNil(t, task1.TransitionCounts)

	// Create second task
	taskID2, err := engine.CreateTask("type-b", "Second task", "custom")
	require.NoError(t, err)
	assert.NotEmpty(t, taskID2)
	assert.NotEqual(t, taskID1, taskID2)

	// Verify second task
	task2, ok := engine.tasks[taskID2]
	require.True(t, ok)
	assert.Equal(t, "type-b", task2.Type)
	assert.Equal(t, "Second task", task2.Description)
	assert.Equal(t, "custom", task2.State)
}

func TestEngine_CreateTask_EmptyState_DefaultsToNew(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	taskID, err := engine.CreateTask("type-a", "Task with empty state", "")
	require.NoError(t, err)

	task := engine.tasks[taskID]
	require.NotNil(t, task)
	assert.Equal(t, "new", task.State)
}

func TestEngine_CreateTask_Validation(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	tests := []struct {
		name        string
		taskType    string
		description string
		state       string
		wantErr     string
	}{
		{
			name:        "empty task type",
			taskType:    "",
			description: "some description",
			state:       "new",
			wantErr:     "task_type is required",
		},
		{
			name:        "empty description",
			taskType:    "some-type",
			description: "",
			state:       "new",
			wantErr:     "description is required",
		},
		{
			name:        "both empty",
			taskType:    "",
			description: "",
			state:       "new",
			wantErr:     "task_type is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			_, err := engine.CreateTask(tt.taskType, tt.description, tt.state)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestEngine_CreateTask_UniqueIDs(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	ids := make(map[string]bool)
	for range 10 {
		taskID, err := engine.CreateTask("type", "desc", "new")
		require.NoError(t, err)
		assert.False(t, ids[taskID], "duplicate task ID: %s", taskID)
		ids[taskID] = true
	}

	assert.Len(t, ids, 10)
}

func TestEngine_CreateTask_IDsDontConflictWithRunTask(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	createdTaskID := ""

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					// Create a new task from within the flow
					engine := EngineFromContext(ctx)
					taskID, err := engine.CreateTask("new-type", "dynamic task", "new")
					if err != nil {
						return "", err
					}
					createdTaskID = taskID

					// Complete the initial task
					initialTaskID := TaskIDFromContext(ctx)
					err = engine.ChangeState(initialTaskID, "completed", "")
					if err != nil {
						return "", err
					}

					return "done", nil
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Verify the created task has a different ID than the initial task
	assert.NotEqual(t, "task-000001", createdTaskID)
	assert.Equal(t, "task-000002", createdTaskID)

	// Verify both tasks exist
	assert.NotNil(t, engine.tasks["task-000001"])
	assert.NotNil(t, engine.tasks["task-000002"])
}

func TestEngine_CreateTaskIDsSortByCreationOrder(t *testing.T) {
	t.Parallel()

	engine := NewEngine(&Flow{Name: "test-flow"}, nil, printer.New(io.Discard, false))
	ids := make([]string, 0, 11)
	for range 11 {
		id, err := engine.CreateTask("test", "task", "new")
		require.NoError(t, err)
		ids = append(ids, id)
	}

	tests := []struct {
		name  string
		index int
		want  string
	}{
		{name: "first", index: 0, want: "task-000001"},
		{name: "second", index: 1, want: "task-000002"},
		{name: "tenth", index: 9, want: "task-000010"},
		{name: "eleventh", index: 10, want: "task-000011"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			assert.Equal(t, tt.want, ids[tt.index])
		})
	}

	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	assert.Equal(t, ids, sorted)
}

func TestEngine_CheckTransitionLimit_WithTransitionMax(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name:                  "test-flow",
		MaxTransitionsPerRule: 10, // Global default
		Transitions: []Transition{
			{
				TaskType:       "test-flow",
				State:          "new",
				Agent:          "agent1",
				Prompt:         "test",
				MaxTransitions: 2, // Override for this transition
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	task := &Task{
		ID:               "task-1",
		Type:             "test-flow",
		State:            "new",
		TransitionCounts: make(map[string]int),
	}

	transition := &f.Transitions[0]

	// First call should succeed
	err := engine.checkTransitionLimit(task, transition)
	require.NoError(t, err)

	// Second call should succeed
	err = engine.checkTransitionLimit(task, transition)
	require.NoError(t, err)

	// Third call should trigger stuck (transition-specific limit is 2)
	err = engine.checkTransitionLimit(task, transition)
	assert.ErrorIs(t, err, ErrTaskStuck)
}

func TestEngine_CreateTask_UpdatesProgress(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := newActivityPrinter()
	engine := NewEngine(f, store, p)

	// Create first task
	_, err := engine.CreateTask("type-a", "First task", "new")
	require.NoError(t, err)

	// Should have called SetFlowProgress once with done=0, total=1
	require.Len(t, p.progress, 1)
	assert.Equal(t, 0, p.progress[0].done)
	assert.Equal(t, 1, p.progress[0].total)

	// Create second task
	_, err = engine.CreateTask("type-b", "Second task", "new")
	require.NoError(t, err)

	// Should have called SetFlowProgress again with done=0, total=2
	require.Len(t, p.progress, 2)
	assert.Equal(t, 0, p.progress[1].done)
	assert.Equal(t, 2, p.progress[1].total)
}

func TestEngine_ChangeState_UpdatesProgress(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := newActivityPrinter()
	engine := NewEngine(f, store, p)

	// Add tasks to the engine
	engine.tasks["task-1"] = &Task{ID: "task-1", State: "new", TransitionCounts: make(map[string]int)}
	engine.tasks["task-2"] = &Task{ID: "task-2", State: "new", TransitionCounts: make(map[string]int)}
	engine.tasks["task-3"] = &Task{ID: "task-3", State: "completed", TransitionCounts: make(map[string]int)}

	// Change state of task-1 to completed
	err := engine.ChangeState("task-1", "completed", "")
	require.NoError(t, err)

	// Should have called SetFlowProgress once with done=2 (task-1 + task-3), total=3
	require.Len(t, p.progress, 1)
	assert.Equal(t, 2, p.progress[0].done)
	assert.Equal(t, 3, p.progress[0].total)

	// Change state of task-2 to aborted
	err = engine.ChangeState("task-2", "aborted", "")
	require.NoError(t, err)

	// Should have called SetFlowProgress again with done=3 (all tasks), total=3
	require.Len(t, p.progress, 2)
	assert.Equal(t, 3, p.progress[1].done)
	assert.Equal(t, 3, p.progress[1].total)
}
