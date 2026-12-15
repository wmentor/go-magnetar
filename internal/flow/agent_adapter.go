package flow

import "context"

// AgentAdapter abstracts agent access to avoid circular dependencies.
// The flow package uses this interface instead of importing the agent package directly.
type AgentAdapter interface {
	// Get retrieves an agent by name.
	Get(agentName string) (Agent, error)
}

// Agent represents a runnable agent that can process requests.
type Agent interface {
	// Ask sends a request to the agent and returns the response.
	Ask(ctx context.Context, input string) (string, error)
}
