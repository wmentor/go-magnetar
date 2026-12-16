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
}

func newActivityPrinter() *activityPrinter {
	return &activityPrinter{Printer: printer.New(io.Discard, false)}
}

func (p *activityPrinter) SetActivity(name string) {
	p.activities = append(p.activities, name)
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
