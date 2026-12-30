package flow

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateFlow_TaskTypes_EmptyString(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name:      "test-flow",
		TaskTypes: []string{"type-a", "", "type-c"},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Analyze",
			},
		},
	}

	err := validateFlow(f)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "task_types[1]: empty task type")
}

func TestValidateFlow_TaskTypes_Valid(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name:      "test-flow",
		TaskTypes: []string{"type-a", "type-b", "type-c"},
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Analyze",
			},
		},
	}

	err := validateFlow(f)
	assert.NoError(t, err)
}

func TestValidateFlow_Checkpoint_Valid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		checkpoint CheckpointConfig
	}{
		{
			name:       "zero values (disabled)",
			checkpoint: CheckpointConfig{Task: 0, Time: 0},
		},
		{
			name:       "task only",
			checkpoint: CheckpointConfig{Task: 5, Time: 0},
		},
		{
			name:       "time only",
			checkpoint: CheckpointConfig{Task: 0, Time: 30 * time.Second},
		},
		{
			name:       "both task and time",
			checkpoint: CheckpointConfig{Task: 10, Time: time.Minute},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			f := &Flow{
				Name: "test-flow",
				Transitions: []Transition{
					{
						TaskType: "test-flow",
						State:    "new",
						Agent:    "agent1",
						Prompt:   "Do work",
					},
				},
				Checkpoint: tt.checkpoint,
			}

			err := validateFlow(f)
			assert.NoError(t, err)
		})
	}
}

func TestValidateFlow_Checkpoint_NegativeTask(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Do work",
			},
		},
		Checkpoint: CheckpointConfig{Task: -1, Time: 0},
	}

	err := validateFlow(f)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checkpoint.task must be non-negative")
	assert.Contains(t, err.Error(), "-1")
}

func TestValidateFlow_Checkpoint_NegativeTime(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "agent1",
				Prompt:   "Do work",
			},
		},
		Checkpoint: CheckpointConfig{Task: 0, Time: -5 * time.Second},
	}

	err := validateFlow(f)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checkpoint.time must be non-negative")
}
