package flow

import (
	"context"
	"errors"
	"fmt"

	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// FlowParams represents parameters for the flow tool.
type FlowParams struct {
	Message string `json:"message" jsonschema_description:"Message to process by the flow"`
}

// FlowTool provides flow invocation as LLM tool.
type FlowTool struct {
	flowName string
	state    *plugin.State
}

// NewFlowTool creates a new FlowTool instance.
func NewFlowTool(flowName string, state *plugin.State) *FlowTool {
	return &FlowTool{
		flowName: flowName,
		state:    state,
	}
}

// Name returns the tool name.
func (t *FlowTool) Name() string {
	return "flow_" + flow.NormalizeFlowName(t.flowName)
}

// Description returns the tool description.
func (t *FlowTool) Description() string {
	if t.state.FlowStore == nil {
		return fmt.Sprintf("Execute flow %s", t.flowName)
	}

	// Get flow info from store
	for _, info := range t.state.FlowStore.List() {
		if info.Name == t.flowName {
			return info.Description
		}
	}

	return fmt.Sprintf("Execute flow %s", t.flowName)
}

// Exec executes the flow tool and returns the result.
func (t *FlowTool) Exec(ctx context.Context, params *FlowParams) (any, error) {
	if params == nil {
		return nil, errors.New("invalid params")
	}

	t.state.Printer.ToolCall(printer.IconTool, "flow", "flow", t.flowName)
	t.state.Printer.SetActivity(t.flowName)
	defer t.state.Printer.SetActivity("")
	defer t.state.Printer.ToolCall(printer.IconDone, "flow: completed", "flow", t.flowName)

	t.state.Printer.PrintRaw(params.Message)

	if params.Message == "" {
		t.state.Printer.Error("flow: message is required")
		return nil, errors.New("message is required")
	}

	if t.state.FlowStore == nil {
		t.state.Printer.Error("flow: flow store is not available")
		return nil, errors.New("flow store is not available")
	}

	// Execute flow
	if err := t.state.FlowStore.Exec(ctx, t.flowName, params.Message); err != nil {
		t.state.Printer.Error("flow: failed to execute flow", "flow", t.flowName, "err", err)
		return nil, fmt.Errorf("failed to execute flow %q: %w", t.flowName, err)
	}

	return &tools.Response{
		Status: tools.StatusOK,
		Result: fmt.Sprintf("Flow %q executed successfully", t.flowName),
	}, nil
}
