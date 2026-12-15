package flow

import (
	"context"
	"errors"
	"fmt"

	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// TaskCreateTool allows agents to create new tasks within a flow.
type TaskCreateTool struct {
	printer printer.Printer
}

// NewTaskCreateTool creates a new task_create tool.
func NewTaskCreateTool(p printer.Printer) *TaskCreateTool {
	return &TaskCreateTool{
		printer: p,
	}
}

// TaskCreateParams defines the parameters for the task_create tool.
type TaskCreateParams struct {
	TaskType    string `json:"task_type" jsonschema_description:"Type of the task (must match a task_type in flow transitions)"`
	Description string `json:"description" jsonschema_description:"Task description explaining what needs to be done"`
	State       string `json:"state" jsonschema_description:"Initial state of the task (defaults to 'new' if empty)"`
}

// Name returns the tool name.
func (t *TaskCreateTool) Name() string {
	return "task_create"
}

// Description returns the tool description.
func (t *TaskCreateTool) Description() string {
	return "Create a new task within the current flow. The task will be picked up by the flow engine and processed according to matching transitions."
}

// Exec executes the task_create tool.
func (t *TaskCreateTool) Exec(ctx context.Context, params *TaskCreateParams) (any, error) {
	if params == nil {
		return nil, errors.New("invalid params")
	}

	t.printer.ToolCall(printer.IconTool, "task_create", "type", params.TaskType)

	// Extract engine from context
	engine := flow.EngineFromContext(ctx)
	if engine == nil {
		return nil, flow.ErrNoActiveFlow
	}

	// Validate params
	if params.TaskType == "" {
		return nil, errors.New("task_create: task_type is required")
	}
	if params.Description == "" {
		return nil, errors.New("task_create: description is required")
	}

	// Create task
	taskID, err := engine.CreateTask(params.TaskType, params.Description, params.State)
	if err != nil {
		return nil, fmt.Errorf("task_create: failed to create task: %w", err)
	}

	return &tools.Response{
		Status: tools.StatusOK,
		Result: fmt.Sprintf("Task created: %s", taskID),
	}, nil
}
