package tui

import (
	"context"

	"github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// ChatAgentAdapter adapts chat.ChatAgent to the tui.Agent interface.
type ChatAgentAdapter struct {
	agent *agent.Agent
	state *plugin.State
}

// NewChatAgentAdapter creates a new adapter for ChatAgent.
func NewChatAgentAdapter(agent *agent.Agent, state *plugin.State) *ChatAgentAdapter {
	return &ChatAgentAdapter{
		agent: agent,
		state: state,
	}
}

// Ask sends user input to the agent and returns the answer.
func (a *ChatAgentAdapter) Ask(ctx context.Context, state *plugin.State, input string) (string, error) {
	return a.agent.Ask(ctx, input)
}

// HandleCommand processes a slash command.
func (a *ChatAgentAdapter) HandleCommand(ctx context.Context, line string, commands []plugin.ChatCommand,
	state *plugin.State,
) (*plugin.ChatCommandResponse, error) {
	return a.agent.HandleCommand(ctx, line, commands, state)
}

// FormatTokenUsage returns a human-readable string with token usage info.
func (a *ChatAgentAdapter) FormatTokenUsage() string {
	return a.agent.FormatTokenUsage()
}

// FormatTotalGeneratedTokens returns a human-readable string of total generated tokens.
func (a *ChatAgentAdapter) FormatTotalGeneratedTokens() string {
	return agent.FormatTotalGeneratedTokens()
}

// Ensure ChatAgentAdapter implements Agent interface.
var _ Agent = (*ChatAgentAdapter)(nil)
