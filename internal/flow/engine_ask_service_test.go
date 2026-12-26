package flow

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// mockAskService is a plugin.AskService returning scripted decisions and
// recording the messages it was asked about.
type mockAskService struct {
	decisions []bool
	messages  []string
	index     int
}

func (m *mockAskService) Ask(_ context.Context, message string) bool {
	m.messages = append(m.messages, message)
	if m.index < len(m.decisions) {
		d := m.decisions[m.index]
		m.index++
		return d
	}
	return false
}

var _ plugin.AskService = (*mockAskService)(nil)

func TestEngine_waitForApproval_AskService(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		approve      bool
		wantErr      bool
		wantResponse string
	}{
		{
			name:         "service approves",
			approve:      true,
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "service rejects",
			approve:      false,
			wantErr:      true,
			wantResponse: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			f := &Flow{
				Name: "test-flow",
				Transitions: []Transition{
					{
						TaskType:   "test-flow",
						State:      "new",
						Agent:      "agent1",
						Prompt:     "test",
						HumanCheck: true,
					},
				},
			}

			store := &mockAgentStore{agents: make(map[string]*mockAgent)}
			// The printer must NOT be used when an AskService is installed:
			// its Ask panics if called.
			p := &panicAskPrinter{Printer: printer.New(io.Discard, false)}
			engine := NewEngine(f, store, p)

			svc := &mockAskService{decisions: []bool{tt.approve}}
			engine.SetAskService(svc)

			task := &Task{
				ID:          "task-000001",
				Type:        "test-flow",
				State:       "new",
				Description: "test task",
				Context: []ContextEntry{
					{Source: "agent1", Data: "previous result"},
				},
				TransitionCounts: make(map[string]int),
			}

			userResponse, err := engine.waitForApproval(context.Background(), task, &f.Transitions[0])

			if tt.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, ErrApprovalRejected)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantResponse, userResponse)

			// The service received the full approval prompt.
			require.Len(t, svc.messages, 1)
			assert.Contains(t, svc.messages[0], "task-000001")
			assert.Contains(t, svc.messages[0], "test task")
			assert.Contains(t, svc.messages[0], "previous result")
		})
	}
}

// panicAskPrinter fails the test if the terminal Ask is used.
type panicAskPrinter struct {
	printer.Printer
}

func (p *panicAskPrinter) Ask(string) string {
	panic("terminal printer.Ask must not be called when an AskService is installed")
}

func TestEngine_Run_AskServiceApproval(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		decisions   []bool
		rejectState string
		wantErr     bool
		wantState   string
		wantCtxSrc  string // expected approval_rejected entry presence
	}{
		{
			name:      "approved flow completes",
			decisions: []bool{true},
			wantErr:   false,
			wantState: "completed",
		},
		{
			name:      "rejected without reject_state stops flow",
			decisions: []bool{false},
			wantErr:   true,
			wantState: "new",
		},
		{
			name:        "rejected with reject_state continues without feedback entry",
			decisions:   []bool{false},
			rejectState: "rejected",
			wantErr:     false,
			wantState:   "completed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			store := &mockAgentStore{
				agents: map[string]*mockAgent{
					"agent1": {
						askFunc: func(ctx context.Context, input string) (string, error) {
							if eng := EngineFromContext(ctx); eng != nil {
								if taskID := TaskIDFromContext(ctx); taskID != "" {
									task := eng.tasks[taskID]
									if task.State == "rejected" || tt.rejectState == "" {
										_ = eng.ChangeState(taskID, "completed", "")
									}
								}
							}
							return "agent response", nil
						},
					},
				},
			}

			f := &Flow{
				Name: "test-flow",
				Transitions: []Transition{
					{
						TaskType:    "test-flow",
						State:       "new",
						Agent:       "agent1",
						Prompt:      "do work",
						HumanCheck:  true,
						RejectState: tt.rejectState,
					},
					{
						TaskType: "test-flow",
						State:    "rejected",
						Agent:    "agent1",
						Prompt:   "handle rejection",
					},
				},
			}

			p := &panicAskPrinter{Printer: printer.New(io.Discard, false)}
			engine := NewEngine(f, store, p)
			engine.SetAskService(&mockAskService{decisions: tt.decisions})

			err := engine.Run(context.Background(), "test input")

			if tt.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, ErrApprovalRejected)
			} else {
				require.NoError(t, err)
			}

			task := engine.tasks["task-000001"]
			assert.Equal(t, tt.wantState, task.State)

			// Boolean decisions carry no free-text feedback: no
			// approval_rejected context entries must be created.
			for _, entry := range task.Context {
				assert.NotEqual(t, "approval_rejected", entry.Source)
			}
		})
	}
}

func TestEngine_Run_AskServiceCancelledContext(t *testing.T) {
	t.Parallel()

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(_ context.Context, _ string) (string, error) {
					return "agent response", nil
				},
			},
		},
	}

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType:   "test-flow",
				State:      "new",
				Agent:      "agent1",
				Prompt:     "do work",
				HumanCheck: true,
			},
		},
	}

	p := &panicAskPrinter{Printer: printer.New(io.Discard, false)}
	engine := NewEngine(f, store, p)

	// A service that honors ctx cancellation (fail-closed), like the ACP one.
	engine.SetAskService(&ctxAwareAskService{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := engine.Run(ctx, "test input")
	require.Error(t, err)
}

// ctxAwareAskService denies when the context is cancelled.
type ctxAwareAskService struct{}

func (s *ctxAwareAskService) Ask(ctx context.Context, _ string) bool {
	return ctx.Err() == nil
}

func TestStore_SetAskService_PropagatesToEngine(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	flowYAML := `
name: ask-flow
description: Flow with human check
transitions:
  - task_type: ask-flow
    state: new
    agent: agent1
    prompt: do work
    human_check: true
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ask.yml"), []byte(flowYAML), 0o644))

	p := &panicAskPrinter{Printer: printer.New(io.Discard, false)}
	store := NewStore(p, &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, _ string) (string, error) {
					if eng := EngineFromContext(ctx); eng != nil {
						if taskID := TaskIDFromContext(ctx); taskID != "" {
							_ = eng.ChangeState(taskID, "completed", "")
						}
					}
					return "done", nil
				},
			},
		},
	})
	require.NoError(t, store.Load(dir, ""))

	svc := &mockAskService{decisions: []bool{true}}
	store.SetAskService(svc)

	require.NoError(t, store.Exec(context.Background(), "ask-flow", "test input"))
	require.Len(t, svc.messages, 1)
	assert.Contains(t, svc.messages[0], "ask-flow")
}
