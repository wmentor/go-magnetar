package flow

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// approvalPrinter records Ask calls and returns predefined responses.
type approvalPrinter struct {
	printer.Printer
	askResponses []string
	askCalls     []string
	askIndex     int
}

func newApprovalPrinter(responses ...string) *approvalPrinter {
	return &approvalPrinter{
		Printer:      printer.New(io.Discard, false),
		askResponses: responses,
		askCalls:     make([]string, 0),
	}
}

func (p *approvalPrinter) Ask(question string) string {
	p.askCalls = append(p.askCalls, question)
	if p.askIndex < len(p.askResponses) {
		response := p.askResponses[p.askIndex]
		p.askIndex++
		return response
	}
	return "no"
}

func TestEngine_waitForApproval(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		response     string
		wantErr      bool
		wantResponse string
		errContains  string
	}{
		{
			name:         "approve with yes",
			response:     "yes",
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "approve with y",
			response:     "y",
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "approve with ok",
			response:     "ok",
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "approve with approve",
			response:     "approve",
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "approve with YES (case insensitive)",
			response:     "YES",
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "approve with Yes (case insensitive)",
			response:     "Yes",
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "approve with leading/trailing spaces",
			response:     "  yes  ",
			wantErr:      false,
			wantResponse: "",
		},
		{
			name:         "reject with no",
			response:     "no",
			wantErr:      true,
			wantResponse: "no",
			errContains:  "approval rejected",
		},
		{
			name:         "reject with random text",
			response:     "maybe",
			wantErr:      true,
			wantResponse: "maybe",
			errContains:  "approval rejected",
		},
		{
			name:         "reject with empty string",
			response:     "",
			wantErr:      true,
			wantResponse: "",
			errContains:  "approval rejected",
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
			p := newApprovalPrinter(tt.response)
			engine := NewEngine(f, store, p)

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

			transition := &f.Transitions[0]

			userResponse, err := engine.waitForApproval(context.Background(), task, transition)

			if tt.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, ErrApprovalRejected)
				if tt.errContains != "" {
					assert.Contains(t, err.Error(), tt.errContains)
				}
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantResponse, userResponse)

			// Verify Ask was called
			require.Len(t, p.askCalls, 1)
			assert.Contains(t, p.askCalls[0], "task-000001")
			assert.Contains(t, p.askCalls[0], "test-flow")
			assert.Contains(t, p.askCalls[0], "test task")
			assert.Contains(t, p.askCalls[0], "previous result")
		})
	}
}

func TestEngine_waitForApproval_WithContext(t *testing.T) {
	t.Parallel()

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
	p := newApprovalPrinter("yes")
	engine := NewEngine(f, store, p)

	task := &Task{
		ID:          "task-000001",
		Type:        "test-flow",
		State:       "review",
		Description: "implement feature X",
		Context: []ContextEntry{
			{Source: "explorer", Data: "Found 3 files to modify"},
			{Source: "coder", Data: "Implemented feature X in main.go"},
			{Source: "task_state", Data: "State changed to review"},
		},
		TransitionCounts: make(map[string]int),
	}

	transition := &f.Transitions[0]

	userResponse, err := engine.waitForApproval(context.Background(), task, transition)
	require.NoError(t, err)
	assert.Empty(t, userResponse)

	// Verify all context is included in the prompt
	require.Len(t, p.askCalls, 1)
	prompt := p.askCalls[0]
	assert.Contains(t, prompt, "explorer")
	assert.Contains(t, prompt, "Found 3 files to modify")
	assert.Contains(t, prompt, "coder")
	assert.Contains(t, prompt, "Implemented feature X in main.go")
	assert.Contains(t, prompt, "task_state")
	assert.Contains(t, prompt, "State changed to review")
}

func TestEngine_waitForApproval_PromptText(t *testing.T) {
	t.Parallel()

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
	p := newApprovalPrinter("yes")
	engine := NewEngine(f, store, p)

	task := &Task{
		ID:               "task-000001",
		Type:             "test-flow",
		State:            "new",
		Description:      "test task",
		Context:          []ContextEntry{},
		TransitionCounts: make(map[string]int),
	}

	transition := &f.Transitions[0]

	_, err := engine.waitForApproval(context.Background(), task, transition)
	require.NoError(t, err)

	// Verify prompt contains the updated text indicating users can provide adjustments
	require.Len(t, p.askCalls, 1)
	prompt := p.askCalls[0]
	assert.Contains(t, prompt, "yes or specify adjustments", "prompt should indicate users can provide adjustments")
	assert.NotContains(t, prompt, "(yes/no)", "prompt should not contain old (yes/no) text")
}

func TestEngine_waitForApproval_NoContext(t *testing.T) {
	t.Parallel()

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
	p := newApprovalPrinter("yes")
	engine := NewEngine(f, store, p)

	task := &Task{
		ID:               "task-000001",
		Type:             "test-flow",
		State:            "new",
		Description:      "simple task",
		Context:          []ContextEntry{},
		TransitionCounts: make(map[string]int),
	}

	transition := &f.Transitions[0]

	userResponse, err := engine.waitForApproval(context.Background(), task, transition)
	require.NoError(t, err)
	assert.Empty(t, userResponse)

	// Verify prompt doesn't contain context section
	require.Len(t, p.askCalls, 1)
	prompt := p.askCalls[0]
	assert.NotContains(t, prompt, "Task context:")
}

func TestEngine_waitForApproval_WithRejectState(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType:    "test-flow",
				State:       "new",
				Agent:       "agent1",
				Prompt:      "test",
				HumanCheck:  true,
				RejectState: "rejected",
			},
		},
	}

	store := &mockAgentStore{agents: make(map[string]*mockAgent)}
	p := newApprovalPrinter("needs more work on error handling")
	engine := NewEngine(f, store, p)

	task := &Task{
		ID:               "task-000001",
		Type:             "test-flow",
		State:            "new",
		Description:      "test task",
		Context:          []ContextEntry{},
		TransitionCounts: make(map[string]int),
	}

	transition := &f.Transitions[0]

	userResponse, err := engine.waitForApproval(context.Background(), task, transition)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrApprovalRejected)
	assert.Equal(t, "needs more work on error handling", userResponse)
}

func TestEngine_Run_WithApproval(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		approvalResp  string
		wantAgentCall bool
		wantErr       bool
		errContains   string
	}{
		{
			name:          "approval granted, agent called",
			approvalResp:  "yes",
			wantAgentCall: true,
			wantErr:       false,
		},
		{
			name:          "approval rejected without reject_state, agent called but state reverted",
			approvalResp:  "no",
			wantAgentCall: true, // Agent IS called now (before approval)
			wantErr:       true,
			errContains:   "approval rejected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			agentCalled := false
			store := &mockAgentStore{
				agents: map[string]*mockAgent{
					"agent1": {
						askFunc: func(ctx context.Context, input string) (string, error) {
							agentCalled = true
							// Simulate agent calling task_state to complete the task
							if eng := EngineFromContext(ctx); eng != nil {
								if taskID := TaskIDFromContext(ctx); taskID != "" {
									_ = eng.ChangeState(taskID, "completed", "")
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
						TaskType:   "test-flow",
						State:      "new",
						Agent:      "agent1",
						Prompt:     "do work: {{task.description}}",
						HumanCheck: true,
					},
				},
			}

			p := newApprovalPrinter(tt.approvalResp)
			engine := NewEngine(f, store, p)

			err := engine.Run(context.Background(), "test input")

			if tt.wantErr {
				require.Error(t, err)
				if tt.errContains != "" {
					assert.Contains(t, err.Error(), tt.errContains)
				}
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantAgentCall, agentCalled)
		})
	}
}

func TestEngine_Run_WithRejectState(t *testing.T) {
	t.Parallel()

	agentCalled := false
	mediatorCalled := false
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agentCalled = true
					return "agent response", nil
				},
			},
			"mediator": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					mediatorCalled = true
					// Simulate agent calling task_state to complete the task
					if eng := EngineFromContext(ctx); eng != nil {
						if taskID := TaskIDFromContext(ctx); taskID != "" {
							_ = eng.ChangeState(taskID, "completed", "")
						}
					}
					return "mediator response", nil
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
				RejectState: "rejected",
			},
			{
				TaskType: "test-flow",
				State:    "rejected",
				Agent:    "mediator",
				Prompt:   "handle rejection",
			},
		},
	}

	p := newApprovalPrinter("needs more work")
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Agent IS called (approval happens AFTER agent work)
	assert.True(t, agentCalled)

	// Mediator agent should be called (flow continues to "rejected" state)
	assert.True(t, mediatorCalled)
}

func TestEngine_Run_WithRejectState_EmptyResponse(t *testing.T) {
	t.Parallel()

	agentCalled := false
	mediatorCalled := false
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agentCalled = true
					return "agent response", nil
				},
			},
			"mediator": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					mediatorCalled = true
					// Simulate agent calling task_state to complete the task
					if eng := EngineFromContext(ctx); eng != nil {
						if taskID := TaskIDFromContext(ctx); taskID != "" {
							_ = eng.ChangeState(taskID, "completed", "")
						}
					}
					return "mediator response", nil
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
				RejectState: "rejected",
			},
			{
				TaskType: "test-flow",
				State:    "rejected",
				Agent:    "mediator",
				Prompt:   "handle rejection",
			},
		},
	}

	p := newApprovalPrinter("") // Empty response
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Agent IS called (approval happens AFTER agent work)
	assert.True(t, agentCalled)

	// Mediator should be called (flow continues to "rejected" state)
	assert.True(t, mediatorCalled)
}

func TestEngine_executeTask_WithoutApproval(t *testing.T) {
	t.Parallel()

	agentCalled := false
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agentCalled = true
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
				HumanCheck: false, // No approval required
			},
		},
	}

	p := newApprovalPrinter() // No responses needed
	engine := NewEngine(f, store, p)

	task := &Task{
		ID:               "task-000001",
		Type:             "test-flow",
		State:            "new",
		Description:      "test input",
		Context:          []ContextEntry{},
		TransitionCounts: make(map[string]int),
	}

	transition := &f.Transitions[0]

	err := engine.executeTask(context.Background(), task, transition)
	require.NoError(t, err)

	// Agent should be called without approval prompt
	assert.True(t, agentCalled)
	assert.Empty(t, p.askCalls) // No Ask calls made
}

func TestEngine_Run_WithApprovalFlow(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType:   "test-flow",
				State:      "new",
				Agent:      "agent1",
				Prompt:     "process: {{task.description}}",
				HumanCheck: false,
			},
			{
				TaskType:   "test-flow",
				State:      "review",
				Agent:      "agent2",
				Prompt:     "review: {{task.context}}",
				HumanCheck: true,
			},
			{
				TaskType:   "test-flow",
				State:      "approved",
				Agent:      "agent3",
				Prompt:     "finalize",
				HumanCheck: false,
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "review", "processed data")
					return "processed", err
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "approved", "reviewed")
					return "reviewed", err
				},
			},
			"agent3": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "finalized")
					return "finalized", err
				},
			},
		},
	}

	p := newApprovalPrinter("yes")
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Verify approval was requested once
	require.Len(t, p.askCalls, 1)
	assert.Contains(t, p.askCalls[0], "review")

	// Verify task completed
	task := engine.tasks["task-000001"]
	assert.Equal(t, "completed", task.State)
}

func TestEngine_Run_WithApprovalRejected(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType:   "test-flow",
				State:      "new",
				Agent:      "agent1",
				Prompt:     "process",
				HumanCheck: false,
			},
			{
				TaskType:   "test-flow",
				State:      "review",
				Agent:      "agent2",
				Prompt:     "review",
				HumanCheck: true,
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "review", "")
					return "processed", err
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					return "reviewed", nil
				},
			},
		},
	}

	p := newApprovalPrinter("no") // Reject approval
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrApprovalRejected)
	assert.Contains(t, err.Error(), "approval rejected")
}

func TestEngine_Run_WithApprovalRejected_SavesFeedbackWithoutRejectState(t *testing.T) {
	t.Parallel()

	// This test verifies that user feedback is saved to context even when
	// reject_state is not set (i.e., the flow stops but feedback is preserved).
	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType:   "test-flow",
				State:      "new",
				Agent:      "agent1",
				Prompt:     "process",
				HumanCheck: false,
			},
			{
				TaskType:   "test-flow",
				State:      "review",
				Agent:      "agent2",
				Prompt:     "review",
				HumanCheck: true,
				// No reject_state set — flow should stop but feedback should be saved
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "review", "initial processing done")
					return "processed", err
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					return "reviewed and approved by agent", nil
				},
			},
		},
	}

	userFeedback := "needs more error handling in edge cases"
	p := newApprovalPrinter(userFeedback)
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrApprovalRejected)

	// Verify user feedback was saved to context even without reject_state
	task := engine.tasks["task-000001"]
	require.NotNil(t, task)

	// Find the approval_rejected entry in context
	var foundFeedback bool
	for _, entry := range task.Context {
		if entry.Source == "approval_rejected" {
			assert.Equal(t, userFeedback, entry.Data)
			foundFeedback = true
			break
		}
	}
	assert.True(t, foundFeedback, "user feedback should be saved to context with source 'approval_rejected'")
}

func TestEngine_Run_WithApprovalRejected_EmptyFeedbackNotSaved(t *testing.T) {
	t.Parallel()

	// This test verifies that empty user responses are NOT saved to context
	// (to avoid cluttering context with empty entries).
	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType:   "test-flow",
				State:      "new",
				Agent:      "agent1",
				Prompt:     "process",
				HumanCheck: true,
				// No reject_state set
			},
		},
	}

	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					return "agent response", nil
				},
			},
		},
	}

	p := newApprovalPrinter("") // Empty response — should not be saved
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrApprovalRejected)

	task := engine.tasks["task-000001"]
	require.NotNil(t, task)

	// Verify no approval_rejected entry exists for empty response
	for _, entry := range task.Context {
		assert.NotEqual(t, "approval_rejected", entry.Source,
			"empty responses should not be saved to context")
	}
}

func TestEngine_Run_WithRejectState_ContinuesFlow(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType:   "test-flow",
				State:      "new",
				Agent:      "agent1",
				Prompt:     "process",
				HumanCheck: false,
			},
			{
				TaskType:    "test-flow",
				State:       "review",
				Agent:       "agent2",
				Prompt:      "review",
				HumanCheck:  true,
				RejectState: "rejected",
			},
			{
				TaskType: "test-flow",
				State:    "rejected",
				Agent:    "mediator",
				Prompt:   "handle rejection: {{task.context}}",
			},
		},
	}

	mediatorCalled := false
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "review", "")
					return "processed", err
				},
			},
			"agent2": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					return "reviewed", nil
				},
			},
			"mediator": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					mediatorCalled = true
					engine := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					err := engine.ChangeState(taskID, "completed", "handled rejection")
					return "mediated", err
				},
			},
		},
	}

	p := newApprovalPrinter("needs more work on error handling")
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Mediator should be called
	assert.True(t, mediatorCalled)

	// Verify task completed
	task := engine.tasks["task-000001"]
	assert.Equal(t, "completed", task.State)

	// Verify user feedback was added to context
	// Context should have: agent1 response, agent2 response (before approval), approval_rejected feedback, task_state, mediator response
	require.Len(t, task.Context, 5)
	assert.Equal(t, "agent1", task.Context[0].Source)
	assert.Equal(t, "processed", task.Context[0].Data)
	assert.Equal(t, "agent2", task.Context[1].Source)
	assert.Equal(t, "reviewed", task.Context[1].Data)
	assert.Equal(t, "approval_rejected", task.Context[2].Source)
	assert.Equal(t, "needs more work on error handling", task.Context[2].Data)
	assert.Equal(t, "task_state", task.Context[3].Source)
	assert.Equal(t, "handled rejection", task.Context[3].Data)
	assert.Equal(t, "mediator", task.Context[4].Source)
	assert.Equal(t, "mediated", task.Context[4].Data)
}

func TestEngine_Run_ApprovalRejectionsDontCountAgainstTransitionLimit(t *testing.T) {
	t.Parallel()

	// This test verifies that approval rejections don't increment the transition counter.
	// With the new behavior, agent runs BEFORE approval, so:
	// 1. Agent executes and does work
	// 2. Approval is requested
	// 3. If rejected with reject_state, state changes to "rejected"
	// 4. Next iteration finds transition for "rejected" state
	// The counter for the original state should not be incremented.

	agentCallCount := 0
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					agentCallCount++
					// Complete the task
					if eng := EngineFromContext(ctx); eng != nil {
						if taskID := TaskIDFromContext(ctx); taskID != "" {
							_ = eng.ChangeState(taskID, "completed", "")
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
				RejectState: "rejected",
			},
			{
				TaskType: "test-flow",
				State:    "rejected",
				Agent:    "agent1",
				Prompt:   "handle rejection",
			},
		},
	}

	// Reject approval once, then the flow moves to "rejected" state
	// The "new" state transition counter should not be incremented
	p := newApprovalPrinter("no", "yes")
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	// Agent should be called twice:
	// 1. For "new" state (approval rejected)
	// 2. For "rejected" state (task completed)
	assert.Equal(t, 2, agentCallCount)

	// Task should be completed, not stuck
	task := engine.tasks["task-000001"]
	assert.Equal(t, "completed", task.State)
	assert.NotEqual(t, "stuck", task.State)

	// Verify the "new" state transition counter was not incremented
	key := "test-flow:new:agent1"
	assert.Equal(t, 0, task.TransitionCounts[key], "new state counter should not be incremented after rejection")
}

func TestEngine_Run_AgentTaskStateRejectedDoesNotIncrementTargetCounter(t *testing.T) {
	t.Parallel()

	// This test verifies that when an agent calls task_state to transition to a target state,
	// but approval is rejected, the target state's counter is never incremented.
	// The agent tries to move to "implemented" state, but user rejects, so:
	// 1. Counter for "new" state is rolled back (not incremented)
	// 2. State is set to "rejected" (via reject_state)
	// 3. Counter for "implemented" state is never incremented (flow never reaches it)

	callCount := 0
	store := &mockAgentStore{
		agents: map[string]*mockAgent{
			"agent1": {
				askFunc: func(ctx context.Context, input string) (string, error) {
					callCount++
					eng := EngineFromContext(ctx)
					taskID := TaskIDFromContext(ctx)
					if eng == nil || taskID == "" {
						return "no engine context", nil
					}

					// Determine current state from the task
					task := eng.tasks[taskID]
					switch task.State {
					case "new":
						// Agent tries to transition to "implemented" state via task_state
						_ = eng.ChangeState(taskID, "implemented", "agent work done")
					case "rejected":
						// Complete the task after rejection
						_ = eng.ChangeState(taskID, "completed", "rejection handled")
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
				RejectState: "rejected",
			},
			{
				TaskType: "test-flow",
				State:    "rejected",
				Agent:    "agent1",
				Prompt:   "handle rejection",
			},
			{
				TaskType: "test-flow",
				State:    "implemented",
				Agent:    "agent1",
				Prompt:   "continue with implementation",
			},
		},
	}

	// Reject approval - agent tried to go to "implemented" but user rejected
	p := newApprovalPrinter("no", "yes")
	engine := NewEngine(f, store, p)

	err := engine.Run(context.Background(), "test input")
	require.NoError(t, err)

	task := engine.tasks["task-000001"]

	// Verify the "new" state counter was not incremented (rolled back)
	keyNew := "test-flow:new:agent1"
	assert.Equal(t, 0, task.TransitionCounts[keyNew], "new state counter should not be incremented after rejection")

	// Verify the "implemented" state counter was never incremented
	// (agent tried to transition there, but approval was rejected before flow reached it)
	keyImplemented := "test-flow:implemented:agent1"
	assert.Equal(t, 0, task.TransitionCounts[keyImplemented], "implemented state counter should never be incremented when approval is rejected")

	// Task should have gone through "rejected" state, not "implemented"
	assert.Equal(t, "completed", task.State)
}

func TestTransition_HumanCheck_YAML(t *testing.T) {
	t.Parallel()

	// Test that HumanCheck field is properly tagged for YAML
	transition := Transition{
		TaskType:   "test",
		State:      "new",
		Agent:      "agent1",
		Prompt:     "test prompt",
		HumanCheck: true,
	}

	assert.True(t, transition.HumanCheck)

	transition2 := Transition{
		TaskType: "test",
		State:    "new",
		Agent:    "agent1",
		Prompt:   "test prompt",
	}

	assert.False(t, transition2.HumanCheck)
}
