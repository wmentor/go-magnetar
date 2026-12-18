package flow

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// activityPrinter records SetActivity calls for testing.
type activityPrinter struct {
	printer.Printer
	activities []string
	progress   []struct{ done, total int }
}

func newActivityPrinter() *activityPrinter {
	return &activityPrinter{Printer: printer.New(io.Discard, false)}
}

func (p *activityPrinter) SetActivity(name string) {
	p.activities = append(p.activities, name)
}

func (p *activityPrinter) SetFlowProgress(done, total int) {
	p.progress = append(p.progress, struct{ done, total int }{done, total})
}

func TestEngine_executeTask_SetsActivity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		askErr         error
		wantActivities []string
	}{
		{
			name:           "activity set during ask and cleared after",
			askErr:         nil,
			wantActivities: []string{"worker", ""},
		},
		{
			name:           "activity cleared even on agent error",
			askErr:         assert.AnError,
			wantActivities: []string{"worker", ""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			var seen []string
			store := &mockAgentStore{
				agents: map[string]*mockAgent{
					"worker": {
						askFunc: func(ctx context.Context, input string) (string, error) {
							seen = append(seen, input)
							return "response", tt.askErr
						},
					},
				},
			}

			f := &Flow{
				Name: "test-flow",
				Transitions: []Transition{
					{
						TaskType: "test-flow",
						State:    "new",
						Agent:    "worker",
						Prompt:   "do work",
					},
				},
			}

			p := newActivityPrinter()
			engine := NewEngine(f, store, p)

			task := &Task{
				ID:               "task-1",
				Type:             "test-flow",
				State:            "new",
				Description:      "test input",
				TransitionCounts: make(map[string]int),
			}
			transition := &f.Transitions[0]

			err := engine.executeTask(context.Background(), task, transition)
			if tt.askErr != nil {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantActivities, p.activities)
		})
	}
}

func TestEngine_executeTask_SetsFlowProgress(t *testing.T) {
	t.Parallel()

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"worker": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					return "response", nil
				},
			},
		},
	}

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "worker",
				Prompt:   "do work",
			},
		},
	}

	p := newActivityPrinter()
	engine := NewEngine(f, store, p)

	// Add tasks to the engine to test progress calculation
	engine.tasks["task-1"] = &Task{ID: "task-1", State: "new", TransitionCounts: make(map[string]int)}
	engine.tasks["task-2"] = &Task{ID: "task-2", State: "completed", TransitionCounts: make(map[string]int)}
	engine.tasks["task-3"] = &Task{ID: "task-3", State: "aborted", TransitionCounts: make(map[string]int)}

	task := &Task{
		ID:               "task-1",
		Type:             "test-flow",
		State:            "new",
		Description:      "test input",
		TransitionCounts: make(map[string]int),
	}
	transition := &f.Transitions[0]

	err := engine.executeTask(context.Background(), task, transition)
	require.NoError(t, err)

	// Should have called SetFlowProgress once with done=2 (completed + aborted), total=3
	require.Len(t, p.progress, 1)
	assert.Equal(t, 2, p.progress[0].done)
	assert.Equal(t, 3, p.progress[0].total)
}

func TestEngine_flowProgress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		tasks     map[string]*Task
		wantDone  int
		wantTotal int
	}{
		{
			name:      "empty tasks",
			tasks:     map[string]*Task{},
			wantDone:  0,
			wantTotal: 0,
		},
		{
			name: "all active",
			tasks: map[string]*Task{
				"t1": {State: "new"},
				"t2": {State: "explored"},
			},
			wantDone:  0,
			wantTotal: 2,
		},
		{
			name: "mixed states",
			tasks: map[string]*Task{
				"t1": {State: "new"},
				"t2": {State: "completed"},
				"t3": {State: "aborted"},
				"t4": {State: "stuck"},
				"t5": {State: "explored"},
			},
			wantDone:  3,
			wantTotal: 5,
		},
		{
			name: "all terminal",
			tasks: map[string]*Task{
				"t1": {State: "completed"},
				"t2": {State: "aborted"},
				"t3": {State: "stuck"},
			},
			wantDone:  3,
			wantTotal: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			engine := &Engine{tasks: tt.tasks}
			done, total := engine.flowProgress()
			assert.Equal(t, tt.wantDone, done)
			assert.Equal(t, tt.wantTotal, total)
		})
	}
}
