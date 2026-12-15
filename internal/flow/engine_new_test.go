package flow

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/printer"
)

func TestEngine_Run_AgentLookupFailure(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "nonexistent-agent",
				Prompt:   "test",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "get agent nonexistent-agent")
}

func TestEngine_Run_AgentExecutionError(t *testing.T) {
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

	expectedErr := errors.New("agent execution failed")
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					return "", expectedErr
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "execute task task-1")
	assert.Contains(t, err.Error(), "agent ask")
}

func TestEngine_Run_ContextCancellation(t *testing.T) {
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
					// Simulate long-running task
					<-ctx.Done()
					return "", ctx.Err()
				},
			},
		},
	}

	p := printer.New(io.Discard, false)
	engine := NewEngine(f, store, p)

	ctx, cancel := context.WithCancel(context.Background())

	// Cancel context after a short delay
	go func() {
		cancel()
	}()

	err := engine.Run(ctx, "test input")
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestEngine_ChangeState_ContextTrimming(t *testing.T) {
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

	task := &Task{
		ID:               "task-1",
		Type:             "test-flow",
		State:            "new",
		TransitionCounts: make(map[string]int),
		Context:          []ContextEntry{},
	}
	engine.tasks["task-1"] = task

	// Add more than maxContextEntries
	for range maxContextEntries + 10 {
		err := engine.ChangeState("task-1", "processing", "context data")
		require.NoError(t, err)
	}

	// Context should be trimmed to maxContextEntries
	assert.LessOrEqual(t, len(task.Context), maxContextEntries)
}

func TestEngine_FindActiveTask_DeterministicOrder(t *testing.T) {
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

	// Add multiple tasks in random order
	engine.tasks["task-3"] = &Task{ID: "task-3", State: "new"}
	engine.tasks["task-1"] = &Task{ID: "task-1", State: "new"}
	engine.tasks["task-2"] = &Task{ID: "task-2", State: "new"}

	// Should always return task-1 first (sorted order)
	activeTask := engine.findActiveTask()
	assert.Equal(t, "task-1", activeTask.ID)
}

func TestValidateFlow_NoInitialTransition(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "other-type",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "test",
			},
		},
	}

	err := validateFlow(f)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no transition found for initial state")
	assert.Contains(t, err.Error(), "test-flow")
}
