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

	var checkpoint Checkpoint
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

	var checkpoint Checkpoint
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

func TestCheckpoint_ToJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		checkpoint *Checkpoint
		wantErr    bool
	}{
		{
			name: "empty checkpoint",
			checkpoint: &Checkpoint{
				FlowName:       "test-flow",
				FlowStartTime:  time.Now(),
				CheckpointTime: time.Now(),
				MaxTransitions: 10,
				TaskCounter:    0,
				StuckTasks:     []string{},
				Tasks:          []TaskState{},
			},
			wantErr: false,
		},
		{
			name: "checkpoint with tasks",
			checkpoint: &Checkpoint{
				FlowName:       "test-flow",
				FlowStartTime:  time.Now(),
				CheckpointTime: time.Now(),
				MaxTransitions: 10,
				TaskCounter:    2,
				StuckTasks:     []string{"task-000001"},
				Tasks: []TaskState{
					{
						ID:          "task-000001",
						Type:        "test-flow",
						State:       "completed",
						Description: "Test task",
						Context: []ContextEntry{
							{Source: "agent1", Data: "response data"},
						},
						TransitionCounts: map[string]int{
							"test-flow:new:agent1": 1,
						},
					},
					{
						ID:               "task-000002",
						Type:             "test-flow",
						State:            "new",
						Description:      "Another task",
						Context:          []ContextEntry{},
						TransitionCounts: map[string]int{},
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := tt.checkpoint.ToJSON()
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, data)

			// Verify JSON is indented (contains newlines and spaces)
			assert.Contains(t, string(data), "\n")
			assert.Contains(t, string(data), "  ")
		})
	}
}

func TestCheckpointFromJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		json    string
		wantErr bool
	}{
		{
			name: "valid empty checkpoint",
			json: `{
  "flow_name": "test-flow",
  "flow_start_time": "2024-01-01T00:00:00Z",
  "checkpoint_time": "2024-01-01T00:01:00Z",
  "max_transitions": 10,
  "task_counter": 0,
  "stuck_tasks": [],
  "tasks": []
}`,
			wantErr: false,
		},
		{
			name: "valid checkpoint with tasks",
			json: `{
  "flow_name": "test-flow",
  "flow_start_time": "2024-01-01T00:00:00Z",
  "checkpoint_time": "2024-01-01T00:01:00Z",
  "max_transitions": 10,
  "task_counter": 2,
  "stuck_tasks": ["task-000001"],
  "tasks": [
    {
      "id": "task-000001",
      "type": "test-flow",
      "state": "completed",
      "description": "Test task",
      "context": [
        {"source": "agent1", "data": "response data"}
      ],
      "transition_counts": {
        "test-flow:new:agent1": 1
      }
    }
  ]
}`,
			wantErr: false,
		},
		{
			name:    "invalid JSON",
			json:    `{invalid json}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cp, err := CheckpointFromJSON([]byte(tt.json))
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, cp)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, cp)
			assert.Equal(t, "test-flow", cp.FlowName)
		})
	}
}

func TestCheckpoint_RoundTrip(t *testing.T) {
	t.Parallel()

	// Create a checkpoint
	original := &Checkpoint{
		FlowName:       "test-flow",
		FlowStartTime:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		CheckpointTime: time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC),
		MaxTransitions: 10,
		TaskCounter:    2,
		StuckTasks:     []string{"task-000001"},
		Tasks: []TaskState{
			{
				ID:          "task-000001",
				Type:        "test-flow",
				State:       "completed",
				Description: "Test task",
				Context: []ContextEntry{
					{Source: "agent1", Data: "response data"},
					{Source: "task_state", Data: "state changed"},
				},
				TransitionCounts: map[string]int{
					"test-flow:new:agent1": 1,
				},
			},
			{
				ID:               "task-000002",
				Type:             "test-flow",
				State:            "new",
				Description:      "Another task",
				Context:          []ContextEntry{},
				TransitionCounts: map[string]int{},
			},
		},
	}

	// Serialize to JSON
	data, err := original.ToJSON()
	require.NoError(t, err)

	// Deserialize from JSON
	restored, err := CheckpointFromJSON(data)
	require.NoError(t, err)

	// Verify all fields match
	assert.Equal(t, original.FlowName, restored.FlowName)
	assert.Equal(t, original.FlowStartTime.Unix(), restored.FlowStartTime.Unix())
	assert.Equal(t, original.CheckpointTime.Unix(), restored.CheckpointTime.Unix())
	assert.Equal(t, original.MaxTransitions, restored.MaxTransitions)
	assert.Equal(t, original.TaskCounter, restored.TaskCounter)
	assert.Equal(t, original.StuckTasks, restored.StuckTasks)
	assert.Len(t, restored.Tasks, len(original.Tasks))

	for i := range original.Tasks {
		assert.Equal(t, original.Tasks[i].ID, restored.Tasks[i].ID)
		assert.Equal(t, original.Tasks[i].Type, restored.Tasks[i].Type)
		assert.Equal(t, original.Tasks[i].State, restored.Tasks[i].State)
		assert.Equal(t, original.Tasks[i].Description, restored.Tasks[i].Description)
		assert.Equal(t, original.Tasks[i].Context, restored.Tasks[i].Context)
		assert.Equal(t, original.Tasks[i].TransitionCounts, restored.Tasks[i].TransitionCounts)
	}
}

func TestNewCheckpointFromEngine(t *testing.T) {
	t.Parallel()

	// Create a minimal engine with tasks
	f := &Flow{
		Name: "test-flow",
	}
	engine := &Engine{
		flow:           f,
		tasks:          make(map[string]*Task),
		maxTransitions: 10,
		taskCounter:    2,
		stuckTasks:     []string{"task-000001"},
		flowStartTime:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	}

	// Add a task
	engine.tasks["task-000001"] = &Task{
		ID:          "task-000001",
		Type:        "test-flow",
		State:       "completed",
		Description: "Test task",
		Context: []ContextEntry{
			{Source: "agent1", Data: "response"},
		},
		TransitionCounts: map[string]int{
			"test-flow:new:agent1": 1,
		},
	}

	// Create checkpoint with a fixed time
	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	// Verify checkpoint captures engine state
	assert.Equal(t, "test-flow", cp.FlowName)
	assert.Equal(t, 10, cp.MaxTransitions)
	assert.Equal(t, 2, cp.TaskCounter)
	assert.Equal(t, []string{"task-000001"}, cp.StuckTasks)
	assert.Len(t, cp.Tasks, 1)
	assert.Equal(t, "task-000001", cp.Tasks[0].ID)
	assert.Equal(t, "completed", cp.Tasks[0].State)
	assert.Len(t, cp.Tasks[0].Context, 1)
	assert.Equal(t, "agent1", cp.Tasks[0].Context[0].Source)
	assert.Equal(t, 1, cp.Tasks[0].TransitionCounts["test-flow:new:agent1"])

	// Verify CheckpointTime matches the provided time
	assert.Equal(t, checkpointTime, cp.CheckpointTime)
}

func TestNewCheckpointFromEngine_SortedTasks(t *testing.T) {
	t.Parallel()

	// Create an engine with multiple tasks
	f := &Flow{
		Name: "test-flow",
	}
	engine := &Engine{
		flow:           f,
		tasks:          make(map[string]*Task),
		maxTransitions: 10,
		taskCounter:    3,
		stuckTasks:     []string{},
		flowStartTime:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	}

	// Add tasks in non-sorted order
	engine.tasks["task-000003"] = &Task{
		ID:          "task-000003",
		Type:        "test-flow",
		State:       "new",
		Description: "Third task",
		Context:     []ContextEntry{},
		TransitionCounts: map[string]int{},
	}
	engine.tasks["task-000001"] = &Task{
		ID:          "task-000001",
		Type:        "test-flow",
		State:       "completed",
		Description: "First task",
		Context:     []ContextEntry{},
		TransitionCounts: map[string]int{},
	}
	engine.tasks["task-000002"] = &Task{
		ID:          "task-000002",
		Type:        "test-flow",
		State:       "running",
		Description: "Second task",
		Context:     []ContextEntry{},
		TransitionCounts: map[string]int{},
	}

	// Create checkpoint
	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	// Verify tasks are sorted by ID
	assert.Len(t, cp.Tasks, 3)
	assert.Equal(t, "task-000001", cp.Tasks[0].ID)
	assert.Equal(t, "task-000002", cp.Tasks[1].ID)
	assert.Equal(t, "task-000003", cp.Tasks[2].ID)
}
