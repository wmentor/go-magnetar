package flow

import (
	"testing"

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
