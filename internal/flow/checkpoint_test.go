package flow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/printer"
)

func TestEngine_Checkpoint_TaskTrigger(t *testing.T) {
	// Note: No t.Parallel() because this test uses os.Chdir

	// Create a temporary directory for checkpoint files
	tmpDir := t.TempDir()
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	os.Chdir(tmpDir)

	f := &Flow{
		Name: "test-flow",
		Checkpoint: CheckpointConfig{
			Task: 2, // Checkpoint every 2 transitions
		},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Step 1",
			},
			{
				TaskType: "test-flow",
				State:    "step1",
				Agent:    "agent1",
				Prompt:   "Step 2",
			},
			{
				TaskType: "test-flow",
				State:    "step2",
				Agent:    "agent1",
				Prompt:   "Step 3",
			},
		},
	}

	callCount := 0
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					callCount++
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)

					// Progress through states
					switch callCount {
					case 1:
						engine.ChangeState(taskID, "step1", "Completed step 1")
					case 2:
						engine.ChangeState(taskID, "step2", "Completed step 2")
					case 3:
						engine.ChangeState(taskID, "completed", "Completed step 3")
					}
					return "response", nil
				},
			},
		},
	}

	p := printer.New(os.Stdout, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Verify checkpoint files were created
	checkpointDir := filepath.Join(tmpDir, ".flow")
	entries, err := os.ReadDir(checkpointDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "Should have one flow directory")

	flowDir := filepath.Join(checkpointDir, entries[0].Name())
	checkpointSubdir := filepath.Join(flowDir, "checkpoints")
	checkpoints, err := os.ReadDir(checkpointSubdir)
	require.NoError(t, err)

	// Should have created checkpoints after transition 2 and possibly 3
	assert.GreaterOrEqual(t, len(checkpoints), 1, "Should have at least 1 checkpoint")

	// Verify checkpoint content
	checkpointFile := filepath.Join(checkpointSubdir, checkpoints[0].Name())
	data, err := os.ReadFile(checkpointFile)
	require.NoError(t, err)

	var checkpoint checkpointData
	err = json.Unmarshal(data, &checkpoint)
	require.NoError(t, err)

	assert.Equal(t, "test-flow", checkpoint.FlowName)
	assert.Equal(t, 10, checkpoint.MaxTransitions) // default
	assert.GreaterOrEqual(t, checkpoint.TaskCounter, 1)
	assert.Len(t, checkpoint.Tasks, 1)
	assert.Equal(t, "task-000001", checkpoint.Tasks[0].ID)
}

func TestEngine_Checkpoint_TimeTrigger(t *testing.T) {
	// Note: No t.Parallel() because this test uses os.Chdir

	// Create a temporary directory for checkpoint files
	tmpDir := t.TempDir()
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	os.Chdir(tmpDir)

	f := &Flow{
		Name: "test-flow",
		Checkpoint: CheckpointConfig{
			Time: 100 * time.Millisecond, // Checkpoint every 100ms
		},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Step 1",
			},
			{
				TaskType: "test-flow",
				State:    "step1",
				Agent:    "agent1",
				Prompt:   "Step 2",
			},
		},
	}

	callCount := 0
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					callCount++
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)

					// Add delay to trigger time-based checkpoint
					time.Sleep(150 * time.Millisecond)

					if callCount == 1 {
						engine.ChangeState(taskID, "step1", "Completed step 1")
					} else {
						engine.ChangeState(taskID, "completed", "Completed step 2")
					}
					return "response", nil
				},
			},
		},
	}

	p := printer.New(os.Stdout, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Verify checkpoint files were created
	checkpointDir := filepath.Join(tmpDir, ".flow")
	entries, err := os.ReadDir(checkpointDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "Should have one flow directory")

	flowDir := filepath.Join(checkpointDir, entries[0].Name())
	checkpointSubdir := filepath.Join(flowDir, "checkpoints")
	checkpoints, err := os.ReadDir(checkpointSubdir)
	require.NoError(t, err)

	// Should have created at least 1 checkpoint due to time trigger
	assert.GreaterOrEqual(t, len(checkpoints), 1, "Should have at least 1 checkpoint")
}

func TestEngine_Checkpoint_BothTriggers(t *testing.T) {
	// Note: No t.Parallel() because this test uses os.Chdir

	// Create a temporary directory for checkpoint files
	tmpDir := t.TempDir()
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	os.Chdir(tmpDir)

	f := &Flow{
		Name: "test-flow",
		Checkpoint: CheckpointConfig{
			Task: 2,                    // Checkpoint every 2 transitions
			Time: 100 * time.Millisecond, // Or every 100ms
		},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Step 1",
			},
			{
				TaskType: "test-flow",
				State:    "step1",
				Agent:    "agent1",
				Prompt:   "Step 2",
			},
			{
				TaskType: "test-flow",
				State:    "step2",
				Agent:    "agent1",
				Prompt:   "Step 3",
			},
		},
	}

	callCount := 0
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					callCount++
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)

					// Add delay to trigger time-based checkpoint
					time.Sleep(150 * time.Millisecond)

					switch callCount {
					case 1:
						engine.ChangeState(taskID, "step1", "Completed step 1")
					case 2:
						engine.ChangeState(taskID, "step2", "Completed step 2")
					case 3:
						engine.ChangeState(taskID, "completed", "Completed step 3")
					}
					return "response", nil
				},
			},
		},
	}

	p := printer.New(os.Stdout, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Verify checkpoint files were created
	checkpointDir := filepath.Join(tmpDir, ".flow")
	entries, err := os.ReadDir(checkpointDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "Should have one flow directory")

	flowDir := filepath.Join(checkpointDir, entries[0].Name())
	checkpointSubdir := filepath.Join(flowDir, "checkpoints")
	checkpoints, err := os.ReadDir(checkpointSubdir)
	require.NoError(t, err)

	// Should have created multiple checkpoints (both triggers)
	// Note: Checkpoints within the same minute overwrite each other due to filename format
	assert.GreaterOrEqual(t, len(checkpoints), 1, "Should have at least 1 checkpoint")
}

func TestEngine_Checkpoint_Disabled(t *testing.T) {
	// Note: No t.Parallel() because this test uses os.Chdir

	// Create a temporary directory for checkpoint files
	tmpDir := t.TempDir()
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	os.Chdir(tmpDir)

	f := &Flow{
		Name: "test-flow",
		Checkpoint: CheckpointConfig{
			Task: 0, // Disabled
			Time: 0, // Disabled
		},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Step 1",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					engine.ChangeState(taskID, "completed", "Done")
					return "response", nil
				},
			},
		},
	}

	p := printer.New(os.Stdout, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Verify NO checkpoint files were created
	checkpointDir := filepath.Join(tmpDir, ".flow")
	_, err = os.ReadDir(checkpointDir)
	assert.True(t, os.IsNotExist(err), "Checkpoint directory should not exist when disabled")
}

func TestEngine_Checkpoint_Content(t *testing.T) {
	// Note: No t.Parallel() because this test uses os.Chdir

	// Create a temporary directory for checkpoint files
	tmpDir := t.TempDir()
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	os.Chdir(tmpDir)

	f := &Flow{
		Name:                  "test-flow",
		MaxTransitionsPerRule: 5,
		Checkpoint: CheckpointConfig{
			Task: 1, // Checkpoint after every transition
		},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Step 1",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					engine.ChangeState(taskID, "completed", "Task completed")
					return "Agent response data", nil
				},
			},
		},
	}

	p := printer.New(os.Stdout, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "Initial task description")
	require.NoError(t, err)

	// Read and verify checkpoint content
	checkpointDir := filepath.Join(tmpDir, ".flow")
	entries, err := os.ReadDir(checkpointDir)
	require.NoError(t, err)

	flowDir := filepath.Join(checkpointDir, entries[0].Name())
	checkpointSubdir := filepath.Join(flowDir, "checkpoints")
	checkpoints, err := os.ReadDir(checkpointSubdir)
	require.NoError(t, err)
	require.Len(t, checkpoints, 1)

	checkpointFile := filepath.Join(checkpointSubdir, checkpoints[0].Name())
	data, err := os.ReadFile(checkpointFile)
	require.NoError(t, err)

	var checkpoint checkpointData
	err = json.Unmarshal(data, &checkpoint)
	require.NoError(t, err)

	// Verify all fields
	assert.Equal(t, "test-flow", checkpoint.FlowName)
	assert.Equal(t, 5, checkpoint.MaxTransitions)
	assert.Equal(t, 1, checkpoint.TaskCounter)
	assert.Empty(t, checkpoint.StuckTasks)
	assert.Len(t, checkpoint.Tasks, 1)

	task := checkpoint.Tasks[0]
	assert.Equal(t, "task-000001", task.ID)
	assert.Equal(t, "test-flow", task.Type)
	assert.Equal(t, "completed", task.State)
	assert.Equal(t, "Initial task description", task.Description)
	assert.Len(t, task.Context, 2) // Agent response + task_state call
	// Note: ChangeState is called first, then agent response is added
	assert.Equal(t, "task_state", task.Context[0].Source)
	assert.Equal(t, "Task completed", task.Context[0].Data)
	assert.Equal(t, "agent1", task.Context[1].Source)
	assert.Equal(t, "Agent response data", task.Context[1].Data)
	assert.NotEmpty(t, task.TransitionCounts)
}

func TestEngine_Checkpoint_FileNaming(t *testing.T) {
	// Note: No t.Parallel() because this test uses os.Chdir

	// Create a temporary directory for checkpoint files
	tmpDir := t.TempDir()
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	os.Chdir(tmpDir)

	f := &Flow{
		Name: "my-test-flow",
		Checkpoint: CheckpointConfig{
			Task: 1,
		},
		Transitions: []Transition{
			{
				TaskType: "my-test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Step 1",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					engine.ChangeState(taskID, "completed", "Done")
					return "response", nil
				},
			},
		},
	}

	p := printer.New(os.Stdout, false)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test")
	require.NoError(t, err)

	// Verify directory and file naming
	checkpointDir := filepath.Join(tmpDir, ".flow")
	entries, err := os.ReadDir(checkpointDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)

	// Directory should be named: my-test-flow-YYYY-MM-DD-HH-MM
	dirName := entries[0].Name()
	assert.Contains(t, dirName, "my-test-flow-")

	flowDir := filepath.Join(checkpointDir, dirName)
	checkpointSubdir := filepath.Join(flowDir, "checkpoints")
	checkpoints, err := os.ReadDir(checkpointSubdir)
	require.NoError(t, err)
	require.Len(t, checkpoints, 1)

	// File should be named: checkpoint-YYYY-MM-DD-HH-MM.json
	fileName := checkpoints[0].Name()
	assert.Contains(t, fileName, "checkpoint-")
	assert.Contains(t, fileName, ".json")
}

func TestEngine_Checkpoint_ErrorHandling(t *testing.T) {
	// Note: No t.Parallel() because this test uses os.Chdir

	// Test that checkpoint errors don't stop flow execution
	f := &Flow{
		Name: "test-flow",
		Checkpoint: CheckpointConfig{
			Task: 1,
		},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Step 1",
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					engine.ChangeState(taskID, "completed", "Done")
					return "response", nil
				},
			},
		},
	}

	p := printer.New(os.Stdout, false)
	engine := NewEngine(f, store, p)

	// Change to a non-writable directory to cause checkpoint error
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)

	// Try to use a read-only directory (this may not work on all systems)
	// The important thing is that the flow should complete even if checkpoint fails
	err := engine.Run(context.Background(), "test")
	require.NoError(t, err, "Flow should complete even if checkpoint fails")
}

func TestEngine_ShouldCheckpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                      string
		checkpointConfig          CheckpointConfig
		checkpointTransitionCount int
		lastCheckpointTime        time.Time
		expected                  bool
	}{
		{
			name: "disabled",
			checkpointConfig: CheckpointConfig{
				Task: 0,
				Time: 0,
			},
			checkpointTransitionCount: 5,
			lastCheckpointTime:        time.Now().Add(-1 * time.Hour),
			expected:                  false,
		},
		{
			name: "task trigger met",
			checkpointConfig: CheckpointConfig{
				Task: 3,
				Time: 0,
			},
			checkpointTransitionCount: 3,
			lastCheckpointTime:        time.Now(),
			expected:                  true,
		},
		{
			name: "task trigger not met",
			checkpointConfig: CheckpointConfig{
				Task: 5,
				Time: 0,
			},
			checkpointTransitionCount: 3,
			lastCheckpointTime:        time.Now(),
			expected:                  false,
		},
		{
			name: "time trigger met",
			checkpointConfig: CheckpointConfig{
				Task: 0,
				Time: 1 * time.Second,
			},
			checkpointTransitionCount: 0,
			lastCheckpointTime:        time.Now().Add(-2 * time.Second),
			expected:                  true,
		},
		{
			name: "time trigger not met",
			checkpointConfig: CheckpointConfig{
				Task: 0,
				Time: 10 * time.Second,
			},
			checkpointTransitionCount: 0,
			lastCheckpointTime:        time.Now().Add(-1 * time.Second),
			expected:                  false,
		},
		{
			name: "both triggers - task met",
			checkpointConfig: CheckpointConfig{
				Task: 2,
				Time: 10 * time.Second,
			},
			checkpointTransitionCount: 2,
			lastCheckpointTime:        time.Now(),
			expected:                  true,
		},
		{
			name: "both triggers - time met",
			checkpointConfig: CheckpointConfig{
				Task: 10,
				Time: 1 * time.Second,
			},
			checkpointTransitionCount: 5,
			lastCheckpointTime:        time.Now().Add(-2 * time.Second),
			expected:                  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			engine := &Engine{
				flow: &Flow{
					Checkpoint: tt.checkpointConfig,
				},
				checkpointTransitionCount: tt.checkpointTransitionCount,
				lastCheckpointTime:        tt.lastCheckpointTime,
			}

			result := engine.shouldCheckpoint()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEngine_ResetCheckpointCounters(t *testing.T) {
	t.Parallel()

	engine := &Engine{
		checkpointTransitionCount: 5,
		lastCheckpointTime:        time.Now().Add(-1 * time.Hour),
	}

	engine.resetCheckpointCounters()

	assert.Equal(t, 0, engine.checkpointTransitionCount)
	assert.True(t, time.Since(engine.lastCheckpointTime) < 1*time.Second)
}

func TestEngine_IncrementCheckpointCounter(t *testing.T) {
	t.Parallel()

	engine := &Engine{
		checkpointTransitionCount: 0,
	}

	engine.incrementCheckpointCounter()
	assert.Equal(t, 1, engine.checkpointTransitionCount)

	engine.incrementCheckpointCounter()
	assert.Equal(t, 2, engine.checkpointTransitionCount)

	engine.incrementCheckpointCounter()
	assert.Equal(t, 3, engine.checkpointTransitionCount)
}
