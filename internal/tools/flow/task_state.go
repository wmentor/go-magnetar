package flow

import (
	"context"
	"errors"
	"fmt"

	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// TaskStateTool allows agents to change task state during flow execution.
type TaskStateTool struct {
	printer printer.Printer
}

// NewTaskStateTool creates a new task_state tool.
func NewTaskStateTool(p printer.Printer) *TaskStateTool {
	return &TaskStateTool{
		printer: p,
	}
}

// TaskStateParams defines the parameters for the task_state tool.
type TaskStateParams struct {
	State   string `json:"state" jsonschema_description:"New task state"`
	Context string `json:"context" jsonschema_description:"Optional context data to add"`
}

// Name returns the tool name.
func (t *TaskStateTool) Name() string {
	return "task_state"
}

// Description returns the tool description.
func (t *TaskStateTool) Description() string {
	return "Change the current task state and optionally add context data"
}

// Exec executes the task_state tool.
func (t *TaskStateTool) Exec(ctx context.Context, params *TaskStateParams) (any, error) {
	if params == nil {
		return nil, errors.New("invalid params")
	}

	t.printer.ToolCall(printer.IconTool, "task_state", "state", params.State)

	// Extract engine and taskID from context
	engine := flow.EngineFromContext(ctx)
	if engine == nil {
		return nil, flow.ErrNoActiveFlow
	}

	taskID := flow.TaskIDFromContext(ctx)
	if taskID == "" {
		return nil, flow.ErrNoActiveFlow
	}

	// Change state
	if err := engine.ChangeState(taskID, params.State, params.Context); err != nil {
		return nil, fmt.Errorf("task_state: failed to change state: %w", err)
	}

	return &tools.Response{
		Status: tools.StatusOK,
		Result: fmt.Sprintf("Task state changed to: %s", params.State),
	}, nil
}
