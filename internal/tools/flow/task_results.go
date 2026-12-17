package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// TaskResultsTool collects results from completed tasks of a specific type.
type TaskResultsTool struct {
	printer printer.Printer
}

// NewTaskResultsTool creates a new task_results tool.
func NewTaskResultsTool(p printer.Printer) *TaskResultsTool {
	return &TaskResultsTool{printer: p}
}

// TaskResultsParams defines the parameters for the task_results tool.
type TaskResultsParams struct {
	Type string `json:"type" jsonschema_description:"Task type to collect results from"`
}

// Name returns the tool name.
func (t *TaskResultsTool) Name() string {
	return "task_results"
}

// Description returns the tool description.
func (t *TaskResultsTool) Description() string {
	return "Collect results from all completed tasks of the specified type"
}

// Exec executes the task_results tool.
func (t *TaskResultsTool) Exec(ctx context.Context, params *TaskResultsParams) (any, error) {
	if params == nil {
		return nil, errors.New("invalid params")
	}

	t.printer.ToolCall(printer.IconTool, "task_results", "type", params.Type)

	if params.Type == "" {
		return nil, errors.New("task_results: type parameter is required")
	}

	// Extract engine from context
	engine := flow.EngineFromContext(ctx)
	if engine == nil {
		return nil, flow.ErrNoActiveFlow
	}

	// Find all completed tasks of the specified type
	tasks := engine.GetTasksByType(params.Type)

	var sb strings.Builder
	fmt.Fprintf(&sb, "Results from %d completed \"%s\" tasks:\n\n", len(tasks), params.Type)

	for i, task := range tasks {
		if i > 0 {
			sb.WriteString("\n")
		}

		fmt.Fprintf(&sb, "--- %s ---\n", task.ID)

		// Get the last ContextEntry
		if len(task.Context) > 0 {
			lastEntry := task.Context[len(task.Context)-1]
			sb.WriteString(lastEntry.Data)
		} else {
			sb.WriteString("(no results)")
		}

		sb.WriteString("\n")
	}

	return &tools.Response{
		Status: tools.StatusOK,
		Result: sb.String(),
	}, nil
}
