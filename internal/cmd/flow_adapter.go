package cmd

import (
	"context"

	chat "github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// agentStoreAdapter wraps agent.Store to implement flow.AgentAdapter.
type agentStoreAdapter struct {
	store *chat.Store
	state *plugin.State
}

// newAgentStoreAdapter creates a new adapter for the agent store.
func newAgentStoreAdapter(store *chat.Store, state *plugin.State) *agentStoreAdapter {
	return &agentStoreAdapter{
		store: store,
		state: state,
	}
}

// Get retrieves an agent by name and wraps it to implement flow.Agent.
func (a *agentStoreAdapter) Get(agentName string) (flow.Agent, error) {
	// Get the agent definition from the store
	agentDef, err := a.store.Get(agentName)
	if err != nil {
		return nil, err
	}

	// Create a new agent instance using the agent package
	agent, err := chat.New(agentName, a.state, &chat.AgentOpts{FromFlow: true})
	if err != nil {
		return nil, err
	}

	return &agentWrapper{agent: agent, def: agentDef}, nil
}

// agentWrapper wraps agent.Agent to implement flow.Agent.
type agentWrapper struct {
	agent *chat.Agent
	def   *plugin.Agent
}

// Ask sends a request to the agent and returns the response.
func (w *agentWrapper) Ask(ctx context.Context, input string) (string, error) {
	return w.agent.Ask(ctx, input)
}
