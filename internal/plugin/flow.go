package plugin

import "context"

// FlowInfo contains basic information about a flow for listing.
type FlowInfo struct {
	Name        string
	Description string
	HideCommand bool
	HideTool    bool
}

// FlowStore is the interface for flow storage and execution.
type FlowStore interface {
	// List returns all enabled (non-disabled) flows.
	List() []FlowInfo
	// Exec executes a flow by name with the given input.
	Exec(ctx context.Context, flowName string, input string) error
	// Restore restores a flow from a checkpoint file and continues execution.
	Restore(ctx context.Context, checkpointPath string) error
}
