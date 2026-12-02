package chat

import (
	"context"
	_ "embed"
	"os"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/agent/summarizer"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/http/requester"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

//go:embed prompt.txt
var systemPrompt []byte

// projectContextFiles lists project context files in priority order; the first one found is loaded.
var projectContextFiles = []string{"AGENTS.md", "CLAUDE.md"}

// loadProjectContext returns the name and content of the first existing project context file in root.
func loadProjectContext(root *os.Root) (string, []byte, bool) {
	if root == nil {
		return "", nil, false
	}
	for _, name := range projectContextFiles {
		if content, err := root.ReadFile(name); err == nil {
			return name, content, true
		}
	}
	return "", nil, false
}

// ChatAgent is an interactive REPL-based chat agent backed by a RAG knowledge base.
type ChatAgent struct {
	*agent.BaseAgent
}

// New creates a new ChatAgent instance.
func New(cfg *config.Config, root *os.Root, toolStore *tools.Store, maskService plugin.MaskService) (*ChatAgent, error) {
	llmCfg := openai.DefaultConfig(cfg.ProfileParamString("llm.api_key"))
	llmCfg.BaseURL = cfg.ProfileParamString("llm.base_url")
	llmCfg.HTTPClient = requester.NewFactory(cfg).Get()
	llmClient := openai.NewClientWithConfig(llmCfg)

	language := cfg.String("language")

	systemContent := strings.ReplaceAll(string(systemPrompt), "{{LANGUAGE}}", language)

	if name, content, ok := loadProjectContext(root); ok {
		systemContent = systemContent + "\n\n# Project context (from " + name + ")\n\n" + string(content)
	}

	messages := []openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleSystem,
			Content: maskService.Process(context.Background(), systemContent),
		},
	}

	baseAgent := agent.NewBaseAgent(&agent.AgentConfig{
		Config:      cfg,
		LLM:         llmClient,
		Messages:    messages,
		ToolStore:   &agent.ToolStoreWrapper{Store: toolStore},
		MaskService: &agent.MaskServiceWrapper{Service: maskService},
		Summarizer:  summarizer.New(cfg),
		Printer:     agent.GlobalPrinterAdapter{},
		LogPrefix:   "chat",
	})

	return &ChatAgent{
		BaseAgent: baseAgent,
	}, nil
}

func (a *ChatAgent) Reconfigure() {
	llmCfg := openai.DefaultConfig(a.Config().ProfileParamString("llm.api_key"))
	llmCfg.BaseURL = a.Config().ProfileParamString("llm.base_url")
	llmCfg.HTTPClient = requester.NewFactory(a.Config()).Get()
	a.SetLLM(openai.NewClientWithConfig(llmCfg))
}

// --- AgentHandle implementation ---

// agentHandle is a private adapter that exposes ChatAgent internals to chat
// command plugins through the plugin.AgentHandle interface.
type agentHandle struct {
	a *ChatAgent
}

func (h *agentHandle) Reconfigure() {
	h.a.Reconfigure()
}

func (h *agentHandle) Messages() []openai.ChatCompletionMessage {
	out := make([]openai.ChatCompletionMessage, len(h.a.Messages()))
	copy(out, h.a.Messages())
	return out
}

func (h *agentHandle) SetMessages(msgs []openai.ChatCompletionMessage) {
	h.a.SetMessages(msgs)
}

func (h *agentHandle) Config() *config.Config {
	return h.a.Config()
}

func (h *agentHandle) Compact(mode ...string) error {
	compacted, err := h.a.Summarizer().Compact(h.a.Messages(), mode...)
	if err != nil {
		return err
	}
	h.a.SetMessages(compacted)
	return nil
}

func (h *agentHandle) Reset() {
	printer.Info("chat: starting new session, clearing context")
	msgs := h.a.Messages()
	h.a.SetMessages([]openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleSystem,
			Content: msgs[0].Content, // preserve the current system prompt
		},
	})
}

func (h *agentHandle) TokenUsage() (int, int, int) {
	return h.a.TokenUsage()
}

// Ask send the user input to the LLM, handles tool calls, and returns the final answer.
func (a *ChatAgent) Ask(ctx context.Context, state *plugin.State, userInput string) (string, error) {
	processedInput := state.MaskService.Process(ctx, userInput)

	loopCfg := &agent.AskLoopConfig{
		Temperature: float32(a.Config().ProfileParamFloat64("llm.temperature")),
	}

	// Use StreamHandler from state if streaming is enabled
	if state.Stream && state.StreamHandler != nil {
		loopCfg.StreamHandler = state.StreamHandler
	}

	return a.AskLoop(ctx, processedInput, loopCfg)
}

// HandleCommand processes a slash-command entered by the user.
// Returns (*plugin.ChatCommandResponse, error).
func (a *ChatAgent) HandleCommand(ctx context.Context, line string, knownCommands []plugin.ChatCommand,
	state *plugin.State,
) (*plugin.ChatCommandResponse, error) {
	trimLine := strings.TrimSpace(line)

	// Strip leading "/" and split into name + args.
	trimmed := strings.TrimPrefix(trimLine, "/")
	parts := strings.SplitN(trimmed, " ", 2)
	name := strings.ToLower(parts[0])
	args := ""
	if len(parts) == 2 {
		args = strings.TrimSpace(parts[1])
	}

	for _, cmd := range knownCommands {
		if matchCommand(name, cmd) {
			handle := &agentHandle{a: a}
			cmdInput := &plugin.ChatCommandInput{
				AgentHandler: handle,
				Args:         args,
				Printer:      printer.GetDefault(),
			}
			resp, err := cmd.Execute(ctx, cmdInput)
			if err != nil {
				printer.Error("chat: command error", "cmd", cmd.Name, "err", err)
				return nil, err
			}
			return resp, nil
		}
	}
	return nil, plugin.ErrNoCommand
}

// matchCommand reports whether name matches cmd.Name or any of its aliases
// (case-insensitive).
func matchCommand(name string, cmd plugin.ChatCommand) bool {
	if strings.EqualFold(name, cmd.Name) {
		return true
	}
	for _, alias := range cmd.Aliases {
		if strings.EqualFold(name, alias) {
			return true
		}
	}
	return false
}
