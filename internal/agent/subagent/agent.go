package subagent

import (
	"context"
	"fmt"
	"slices"

	"github.com/pkg/errors"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/agent/summarizer"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// Agent is a subagent backed by a specific agent definition.
type Agent struct {
	*agent.BaseAgent
	name        string
	Temperature *float64
	printer     printer.Printer
	state       *plugin.State
}

// New creates a new Agent instance.
func New(agentName string, state *plugin.State) (*Agent, error) {
	a, err := state.AgentStore.Get(agentName)
	if err != nil {
		return nil, fmt.Errorf("get agent %q error: %w", agentName, err)
	}

	availableTools := slices.Clone(a.AvailableTools)
	for _, subAgent := range a.Subagents {
		_, err := state.AgentStore.Get(subAgent)
		if err != nil {
			return nil, fmt.Errorf("get subagent %q error: %w", subAgent, err)
		}
		availableTools = append(availableTools, "agent_"+agent.NormalizeAgentName(subAgent))
	}

	toolStore, err := state.ToolStore.CloneWith(a.AvailableTools...)
	if err != nil {
		return nil, errors.Wrap(err, "init tool store")
	}

	var cfg *config.Config
	if state != nil && state.Config != nil {
		cfg = state.Config.Copy()
	}

	if a.Profile != "" {
		if err = cfg.SetProfile(a.Profile); err != nil {
			return nil, fmt.Errorf("set profile %q error: %w", a.Profile, err)
		}
	}

	llmCfg := openai.DefaultConfig(cfg.ProfileParamString("llm.api_key"))
	llmCfg.BaseURL = cfg.ProfileParamString("llm.base_url")
	llmCfg.HTTPClient = state.RequesterFactory.Get()
	llmClient := openai.NewClientWithConfig(llmCfg)

	messages := []openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleSystem,
			Content: state.MaskService.Process(context.Background(), a.Prompt),
		},
	}

	baseAgent := agent.NewBaseAgent(&agent.AgentConfig{
		Config:      cfg,
		LLM:         llmClient,
		Messages:    messages,
		ToolStore:   &agent.ToolStoreWrapper{Store: toolStore},
		MaskService: &agent.MaskServiceWrapper{Service: state.MaskService},
		Summarizer:  summarizer.New(cfg),
		Printer:     state.Printer,
		LogPrefix:   "agent",
	})

	return &Agent{
		BaseAgent:   baseAgent,
		name:        agentName,
		Temperature: a.Temperature,
		printer:     state.Printer,
		state:       state,
	}, nil
}

// Ask sends the user input to the LLM, handles tool calls, and returns the final answer.
func (a *Agent) Ask(ctx context.Context, input string) (string, error) {
	a.printer.ToolCall(printer.IconRobot, "run subagent "+a.name)

	processedInput := a.ProcessInput(ctx, input)

	temperature := float32(a.Config().ProfileParamFloat64("llm.temperature"))
	if a.Temperature != nil && *a.Temperature > 0 {
		temperature = float32(*a.Temperature)
	}

	loopCfg := &agent.AskLoopConfig{
		Temperature: temperature,
		OnInfiniteLoop: func(beginIndex int, messages []openai.ChatCompletionMessage, lastAnswerContent string) (string, error) {
			return "", agent.ErrInfiniteLoop
		},
	}

	// Use StreamHandler from state if streaming is enabled
	if a.state != nil && a.state.Stream && a.state.StreamHandler != nil {
		loopCfg.StreamHandler = a.state.StreamHandler
	}

	return a.AskLoop(ctx, processedInput, loopCfg)
}
