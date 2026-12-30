package flow

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- newCheckpointFromEngine tests ---

func TestNewCheckpointFromEngine_EmptyEngine(t *testing.T) {
	t.Parallel()

	// Use helper to create engine
	engine := newTestEngine(t, 0, 0)
	engine.flow.Name = "empty-flow"
	engine.flowStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	assert.Equal(t, "empty-flow", cp.FlowName)
	assert.Equal(t, 10, cp.MaxTransitions)
	assert.Equal(t, 0, cp.TaskCounter)
	assert.Empty(t, cp.StuckTasks)
	assert.Empty(t, cp.Tasks)
	assert.Equal(t, checkpointTime, cp.CheckpointTime)
	assert.Equal(t, engine.flowStartTime, cp.FlowStartTime)
}

func TestNewCheckpointFromEngine_SingleTask(t *testing.T) {
	t.Parallel()

	// Use helper to create engine and add task
	engine := newTestEngine(t, 0, 0)
	engine.taskCounter = 1
	engine.flowStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	addTestTask(t, engine, "task-000001", "test-flow", "new")
	engine.tasks["task-000001"].Description = "Single task"

	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	assert.Len(t, cp.Tasks, 1)
	assert.Equal(t, "task-000001", cp.Tasks[0].ID)
	assert.Equal(t, "test-flow", cp.Tasks[0].Type)
	assert.Equal(t, "new", cp.Tasks[0].State)
	assert.Equal(t, "Single task", cp.Tasks[0].Description)
	assert.Equal(t, 1, cp.TaskCounter)
}

func TestNewCheckpointFromEngine_MultipleTasksVariousStates(t *testing.T) {
	t.Parallel()

	// Use helper to create engine
	engine := newTestEngine(t, 0, 0)
	engine.taskCounter = 4
	engine.stuckTasks = []string{"task-000003"}
	engine.flowStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	states := []struct {
		id    string
		state string
	}{
		{"task-000001", "new"},
		{"task-000002", "completed"},
		{"task-000003", "stuck"},
		{"task-000004", "aborted"},
	}

	// Use helper to add tasks
	for _, s := range states {
		addTestTask(t, engine, s.id, "test-flow", s.state)
	}

	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	assert.Len(t, cp.Tasks, 4)
	assert.Equal(t, []string{"task-000003"}, cp.StuckTasks)
	assert.Equal(t, 4, cp.TaskCounter)

	// Verify tasks are sorted by ID
	for i, s := range states {
		assert.Equal(t, s.id, cp.Tasks[i].ID)
		assert.Equal(t, s.state, cp.Tasks[i].State)
	}
}

func TestNewCheckpointFromEngine_WithContextEntries(t *testing.T) {
	t.Parallel()

	// Use helper to create engine and add task
	engine := newTestEngine(t, 0, 0)
	engine.taskCounter = 1
	engine.flowStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	addTestTask(t, engine, "task-000001", "test-flow", "completed")
	engine.tasks["task-000001"].Description = "Task with context"
	engine.tasks["task-000001"].Context = []ContextEntry{
		{Source: "agent1", Data: "response 1"},
		{Source: "task_state", Data: "state changed"},
		{Source: "agent2", Data: "response 2"},
	}
	engine.tasks["task-000001"].TransitionCounts = map[string]int{
		"test-flow:new:agent1": 1,
	}

	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	require.Len(t, cp.Tasks, 1)
	require.Len(t, cp.Tasks[0].Context, 3)
	assert.Equal(t, "agent1", cp.Tasks[0].Context[0].Source)
	assert.Equal(t, "response 1", cp.Tasks[0].Context[0].Data)
	assert.Equal(t, "task_state", cp.Tasks[0].Context[1].Source)
	assert.Equal(t, "state changed", cp.Tasks[0].Context[1].Data)
	assert.Equal(t, "agent2", cp.Tasks[0].Context[2].Source)
	assert.Equal(t, "response 2", cp.Tasks[0].Context[2].Data)
	assert.Equal(t, 1, cp.Tasks[0].TransitionCounts["test-flow:new:agent1"])
}

func TestNewCheckpointFromEngine(t *testing.T) {
	t.Parallel()

	// Use helper to create engine
	engine := newTestEngine(t, 0, 0)
	engine.taskCounter = 2
	engine.stuckTasks = []string{"task-000001"}
	engine.flowStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	// Use helper to add task
	addTestTask(t, engine, "task-000001", "test-flow", "completed")
	engine.tasks["task-000001"].Description = "Test task"
	engine.tasks["task-000001"].Context = []ContextEntry{
		{Source: "agent1", Data: "response"},
	}
	engine.tasks["task-000001"].TransitionCounts = map[string]int{
		"test-flow:new:agent1": 1,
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

	// Use helper to create engine
	engine := newTestEngine(t, 0, 0)
	engine.taskCounter = 3
	engine.flowStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	// Use helper to add tasks in non-sorted order
	addTestTask(t, engine, "task-000003", "test-flow", "new")
	engine.tasks["task-000003"].Description = "Third task"
	addTestTask(t, engine, "task-000001", "test-flow", "completed")
	engine.tasks["task-000001"].Description = "First task"
	addTestTask(t, engine, "task-000002", "test-flow", "running")
	engine.tasks["task-000002"].Description = "Second task"

	// Create checkpoint
	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	// Verify tasks are sorted by ID
	assert.Len(t, cp.Tasks, 3)
	assert.Equal(t, "task-000001", cp.Tasks[0].ID)
	assert.Equal(t, "task-000002", cp.Tasks[1].ID)
	assert.Equal(t, "task-000003", cp.Tasks[2].ID)
}

func TestNewCheckpointFromEngine_CopiesData(t *testing.T) {
	t.Parallel()

	// Verify that checkpoint copies context and transition counts
	// so mutations to the original task don't affect the checkpoint
	engine := newTestEngine(t, 0, 0)
	engine.taskCounter = 1
	engine.stuckTasks = []string{"task-000001"}
	engine.flowStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	// Use helper to add task
	addTestTask(t, engine, "task-000001", "test-flow", "new")
	engine.tasks["task-000001"].Context = []ContextEntry{
		{Source: "agent1", Data: "original"},
	}
	engine.tasks["task-000001"].TransitionCounts = map[string]int{
		"key1": 1,
	}

	checkpointTime := time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC)
	cp := newCheckpointFromEngine(engine, checkpointTime)

	// Mutate original task
	engine.tasks["task-000001"].Context[0].Data = "mutated"
	engine.tasks["task-000001"].TransitionCounts["key1"] = 999
	engine.stuckTasks[0] = "mutated-task"

	// Checkpoint should be unaffected
	assert.Equal(t, "original", cp.Tasks[0].Context[0].Data)
	assert.Equal(t, 1, cp.Tasks[0].TransitionCounts["key1"])
	assert.Equal(t, "task-000001", cp.StuckTasks[0])
}

// --- ToJSON tests ---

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

func TestCheckpoint_ToJSON_AllFieldsPresent(t *testing.T) {
	t.Parallel()

	cp := &Checkpoint{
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
				},
				TransitionCounts: map[string]int{
					"test-flow:new:agent1": 1,
				},
			},
		},
	}

	data, err := cp.ToJSON()
	require.NoError(t, err)

	jsonStr := string(data)

	// Verify all JSON field names are present
	assert.Contains(t, jsonStr, "flow_name")
	assert.Contains(t, jsonStr, "flow_start_time")
	assert.Contains(t, jsonStr, "checkpoint_time")
	assert.Contains(t, jsonStr, "max_transitions")
	assert.Contains(t, jsonStr, "task_counter")
	assert.Contains(t, jsonStr, "stuck_tasks")
	assert.Contains(t, jsonStr, "tasks")
	assert.Contains(t, jsonStr, "\"id\"")
	assert.Contains(t, jsonStr, "\"type\"")
	assert.Contains(t, jsonStr, "\"state\"")
	assert.Contains(t, jsonStr, "\"description\"")
	assert.Contains(t, jsonStr, "\"context\"")
	assert.Contains(t, jsonStr, "\"source\"")
	assert.Contains(t, jsonStr, "\"data\"")
	assert.Contains(t, jsonStr, "\"transition_counts\"")

	// Verify values are present
	assert.Contains(t, jsonStr, "test-flow")
	assert.Contains(t, jsonStr, "task-000001")
	assert.Contains(t, jsonStr, "response data")
	assert.Contains(t, jsonStr, "test-flow:new:agent1")

	// Verify it's valid JSON
	var parsed map[string]any
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)
}

func TestCheckpoint_ToJSON_ValidJSON(t *testing.T) {
	t.Parallel()

	cp := &Checkpoint{
		FlowName:       "test-flow",
		FlowStartTime:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		CheckpointTime: time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC),
		MaxTransitions: 10,
		TaskCounter:    0,
		StuckTasks:     []string{},
		Tasks:          []TaskState{},
	}

	data, err := cp.ToJSON()
	require.NoError(t, err)

	// Verify it can be parsed back
	var parsed Checkpoint
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)
	assert.Equal(t, cp.FlowName, parsed.FlowName)
	assert.Equal(t, cp.MaxTransitions, parsed.MaxTransitions)
}

// --- CheckpointFromJSON tests ---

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

func TestCheckpointFromJSON_MissingFields(t *testing.T) {
	t.Parallel()

	// JSON with only flow_name, all other fields should use zero values
	jsonStr := `{"flow_name": "minimal-flow"}`

	cp, err := CheckpointFromJSON([]byte(jsonStr))
	require.NoError(t, err)
	require.NotNil(t, cp)

	assert.Equal(t, "minimal-flow", cp.FlowName)
	assert.True(t, cp.FlowStartTime.IsZero())
	assert.True(t, cp.CheckpointTime.IsZero())
	assert.Equal(t, 0, cp.MaxTransitions)
	assert.Equal(t, 0, cp.TaskCounter)
	assert.Nil(t, cp.StuckTasks)
	assert.Nil(t, cp.Tasks)
}

func TestCheckpointFromJSON_EmptyObject(t *testing.T) {
	t.Parallel()

	cp, err := CheckpointFromJSON([]byte(`{}`))
	require.NoError(t, err)
	require.NotNil(t, cp)

	assert.Equal(t, "", cp.FlowName)
	assert.True(t, cp.FlowStartTime.IsZero())
	assert.True(t, cp.CheckpointTime.IsZero())
	assert.Equal(t, 0, cp.MaxTransitions)
	assert.Equal(t, 0, cp.TaskCounter)
	assert.Nil(t, cp.StuckTasks)
	assert.Nil(t, cp.Tasks)
}

func TestCheckpointFromJSON_ReconstructsTasks(t *testing.T) {
	t.Parallel()

	jsonStr := `{
  "flow_name": "test-flow",
  "flow_start_time": "2024-01-01T00:00:00Z",
  "checkpoint_time": "2024-01-01T00:01:00Z",
  "max_transitions": 5,
  "task_counter": 3,
  "stuck_tasks": ["task-000002"],
  "tasks": [
    {
      "id": "task-000001",
      "type": "type-a",
      "state": "completed",
      "description": "First task",
      "context": [
        {"source": "agent1", "data": "result 1"},
        {"source": "task_state", "data": "done"}
      ],
      "transition_counts": {
        "type-a:new:agent1": 2
      }
    },
    {
      "id": "task-000002",
      "type": "type-b",
      "state": "stuck",
      "description": "Second task",
      "context": [],
      "transition_counts": {}
    }
  ]
}`

	cp, err := CheckpointFromJSON([]byte(jsonStr))
	require.NoError(t, err)
	require.NotNil(t, cp)

	assert.Equal(t, "test-flow", cp.FlowName)
	assert.Equal(t, 5, cp.MaxTransitions)
	assert.Equal(t, 3, cp.TaskCounter)
	assert.Equal(t, []string{"task-000002"}, cp.StuckTasks)

	require.Len(t, cp.Tasks, 2)

	assert.Equal(t, "task-000001", cp.Tasks[0].ID)
	assert.Equal(t, "type-a", cp.Tasks[0].Type)
	assert.Equal(t, "completed", cp.Tasks[0].State)
	assert.Equal(t, "First task", cp.Tasks[0].Description)
	require.Len(t, cp.Tasks[0].Context, 2)
	assert.Equal(t, "agent1", cp.Tasks[0].Context[0].Source)
	assert.Equal(t, "result 1", cp.Tasks[0].Context[0].Data)
	assert.Equal(t, 2, cp.Tasks[0].TransitionCounts["type-a:new:agent1"])

	assert.Equal(t, "task-000002", cp.Tasks[1].ID)
	assert.Equal(t, "type-b", cp.Tasks[1].Type)
	assert.Equal(t, "stuck", cp.Tasks[1].State)
}

// --- Round-trip serialization tests ---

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

func TestCheckpoint_RoundTrip_EmptyCheckpoint(t *testing.T) {
	t.Parallel()

	original := &Checkpoint{
		FlowName:       "empty-flow",
		FlowStartTime:  time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC),
		CheckpointTime: time.Date(2024, 6, 15, 12, 5, 0, 0, time.UTC),
		MaxTransitions: 10,
		TaskCounter:    0,
		StuckTasks:     []string{},
		Tasks:          []TaskState{},
	}

	data, err := original.ToJSON()
	require.NoError(t, err)

	restored, err := CheckpointFromJSON(data)
	require.NoError(t, err)

	assert.Equal(t, original.FlowName, restored.FlowName)
	assert.Equal(t, original.MaxTransitions, restored.MaxTransitions)
	assert.Equal(t, original.TaskCounter, restored.TaskCounter)
	assert.Equal(t, original.FlowStartTime.Unix(), restored.FlowStartTime.Unix())
	assert.Equal(t, original.CheckpointTime.Unix(), restored.CheckpointTime.Unix())
}

func TestCheckpoint_RoundTrip_MultipleTransitionCounts(t *testing.T) {
	t.Parallel()

	original := &Checkpoint{
		FlowName:       "test-flow",
		FlowStartTime:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		CheckpointTime: time.Date(2024, 1, 1, 0, 1, 0, 0, time.UTC),
		MaxTransitions: 10,
		TaskCounter:    1,
		StuckTasks:     []string{},
		Tasks: []TaskState{
			{
				ID:          "task-000001",
				Type:        "test-flow",
				State:       "completed",
				Description: "Task with multiple transition counts",
				Context:     []ContextEntry{},
				TransitionCounts: map[string]int{
					"test-flow:new:agent1":        3,
					"test-flow:processing:agent2": 1,
					"test-flow:review:agent3":     2,
				},
			},
		},
	}

	data, err := original.ToJSON()
	require.NoError(t, err)

	restored, err := CheckpointFromJSON(data)
	require.NoError(t, err)

	require.Len(t, restored.Tasks, 1)
	assert.Equal(t, 3, restored.Tasks[0].TransitionCounts["test-flow:new:agent1"])
	assert.Equal(t, 1, restored.Tasks[0].TransitionCounts["test-flow:processing:agent2"])
	assert.Equal(t, 2, restored.Tasks[0].TransitionCounts["test-flow:review:agent3"])
}
