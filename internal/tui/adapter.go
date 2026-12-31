package tui

import (
	"context"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/stream"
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

// AskWithMessages injects pre-built messages into agent history and returns the answer.
func (a *ChatAgentAdapter) AskWithMessages(ctx context.Context, state *plugin.State, messages []openai.ChatCompletionMessage) (string, error) {
	// Use AskLoopWithMessages to inject messages and run the loop without appending a user message
	temperature := float32(a.agent.Config().ProfileParamFloat64("llm.temperature"))
	if a.agent.Temperature != nil && *a.agent.Temperature > 0 {
		temperature = float32(*a.agent.Temperature)
	}

	loopCfg := &agent.AskLoopConfig{
		Temperature: temperature,
		OnInfiniteLoop: func(beginIndex int, messages []openai.ChatCompletionMessage, lastAnswerContent string) (string, error) {
			return "", agent.ErrInfiniteLoop
		},
	}

	// Resolve the stream handler
	if h := stream.HandlerFromContext(ctx); h != nil {
		loopCfg.StreamHandler = h
	} else if a.state != nil && a.state.Stream && a.state.StreamHandler != nil {
		loopCfg.StreamHandler = a.state.StreamHandler
	}

	return a.agent.AskLoopWithMessages(ctx, messages, loopCfg)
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
