package agent

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/errors"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/agent/summarizer"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/http/requester"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/stream"
	"github.com/wmentor/go-magnetar/internal/tools"
)

const (
	NoProgressCountMax  = 4
	MaxAskLoopIteration = 100

	// CharsPerToken is a rough approximation used for context-window budget estimation.
	// OpenAI models average ~4 UTF-8 characters per token.
	CharsPerToken = 4

	// ReservedOutputFraction is the share of context budget reserved for the model reply (20%).
	ReservedOutputFraction = 5

	genericAgentName = "generic"
)

// TotalGeneratedTokens tracks the cumulative number of tokens (completion tokens
// from LLM responses and prompt tokens from embeddings) generated across all
// agents (including subagents) since the program started.
var TotalGeneratedTokens atomic.Int64

// ToolRecord identifies a tool call by name and arguments.
type ToolRecord struct {
	Name string
	Args string
}

// PrinterAdapter abstracts logging operations for agents.
type PrinterAdapter interface {
	Error(msg string, keysAndValues ...any)
	Warn(msg string, keysAndValues ...any)
	Debug(msg string, keysAndValues ...any)
	ToolCall(typeIcon string, message string, params ...any)
}

// ToolStoreAdapter abstracts tool store operations for agents.
type ToolStoreAdapter interface {
	Tools() []tools.Tool
	GetTool(name string) (tools.Tool, error)
}

// MaskServiceAdapter abstracts mask service operations for agents.
type MaskServiceAdapter interface {
	Process(ctx context.Context, input string) string
}

// AgentOpts contains optional configuration for agent creation.
type AgentOpts struct {
	// FromFlow indicates the agent is being created for flow execution.
	// When true, the task_state tool is automatically added to available tools.
	FromFlow bool
}

// AgentConfig holds common configuration for agents.
type AgentConfig struct {
	Config      *config.Config
	LLM         *openai.Client
	Messages    []openai.ChatCompletionMessage
	ToolStore   ToolStoreAdapter
	MaskService MaskServiceAdapter
	Summarizer  *summarizer.Summarizer
	Printer     PrinterAdapter
	LogPrefix   string
}

// BaseAgent provides common functionality shared between chat and subagent implementations.
type Agent struct {
	name        string
	Temperature *float64
	cfg         *config.Config
	llm         *openai.Client
	summarizer  *summarizer.Summarizer
	messages    []openai.ChatCompletionMessage

	// fullLog is the append-only archival conversation log. Unlike messages
	// (the working LLM context), it is never compacted or trimmed, so it can
	// be persisted and replayed in full (e.g. ACP session/load). It is
	// initialized lazily from messages on the first append.
	fullLog []openai.ChatCompletionMessage

	// onCompaction, when set, is called after a successful automatic
	// compaction with the working-context message counts before and after.
	onCompaction func(before, after int)

	toolStore   ToolStoreAdapter
	maskService MaskServiceAdapter
	printer     PrinterAdapter
	logPrefix   string
	state       *plugin.State
	isMain      bool

	// Token usage tracking
	lastPromptTokens     int
	lastCompletionTokens int
	lastTotalTokens      int
}

// New creates a new Agent instance.
func New(agentName string, state *plugin.State, opts *AgentOpts) (*Agent, error) {
	a, err := state.AgentStore.Get(agentName)
	if err != nil {
		return nil, fmt.Errorf("get agent %q error: %w", agentName, err)
	}

	// If agent is created for flow execution, ensure task_state and task_create tools are available.
	// Otherwise, remove them — these tools must only exist in flow context.
	availableTools := a.AvailableTools
	if opts != nil && opts.FromFlow {
		if !slices.Contains(availableTools, "task_state") {
			availableTools = append(availableTools, "task_state")
		}
		if !slices.Contains(availableTools, "task_create") {
			availableTools = append(availableTools, "task_create")
		}
	} else {
		availableTools = slices.DeleteFunc(availableTools, func(name string) bool {
			return name == "task_state" || name == "task_create"
		})
	}

	toolStore, err := state.ToolStore.CloneWith(availableTools...)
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

	language := cfg.String("language")

	systemContent := strings.ReplaceAll(a.Prompt, "{{LANGUAGE}}", language)

	if agentName == genericAgentName { //nolint:nestif // ok.
		if list, err := state.SkillStore.List(context.Background()); err == nil && len(list) > 0 {
			res := make([]*plugin.Skill, 0, len(list))
			for _, v := range list {
				if v.Enable {
					res = append(res, v)
				}
			}
			if len(res) > 0 {
				var sb strings.Builder
				sb.WriteString("\n\n<available_skills>\n")
				for _, v := range res {
					sb.WriteString("\t<skill>\n\t\t<name>")
					if err = xml.EscapeText(&sb, []byte(v.Name)); err != nil {
						return nil, fmt.Errorf("build available skills error: %w", err)
					}
					if _, err = sb.WriteString("</name>\n\t\t<description>"); err != nil {
						return nil, fmt.Errorf("build available skills error: %w", err)
					}
					if err = xml.EscapeText(&sb, []byte(v.Description)); err != nil {
						return nil, fmt.Errorf("build available skills error: %w", err)
					}
					if _, err = sb.WriteString("</description>\n\t</skill>\n"); err != nil {
						return nil, fmt.Errorf("build available skills error: %w", err)
					}
				}
				sb.WriteString("</available_skills>\n")
				systemContent += sb.String()
			}
		}
	}

	if a.LoadContext {
		if name, content, ok := loadProjectContext(state.Root); ok {
			systemContent = systemContent + "\n\n# Project context (from " + name + ")\n\n" + string(content)
		}
	}

	llmCfg := openai.DefaultConfig(cfg.ProfileParamString("llm.api_key"))
	llmCfg.BaseURL = cfg.ProfileParamString("llm.base_url")
	llmCfg.HTTPClient = state.RequesterFactory.GetRetrier()
	llmClient := openai.NewClientWithConfig(llmCfg)

	messages := []openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleSystem,
			Content: state.MaskService.Process(context.Background(), systemContent),
		},
	}

	return &Agent{
		name:        agentName,
		Temperature: a.Temperature,
		cfg:         cfg,
		llm:         llmClient,
		summarizer:  summarizer.New(cfg, state.Printer, state.RequesterFactory),
		messages:    messages,
		toolStore:   &ToolStoreWrapper{Store: toolStore},
		maskService: &MaskServiceWrapper{Service: state.MaskService},
		printer:     state.Printer,
		logPrefix:   "agent",
		state:       state,
	}, nil
}

// NewBaseAgent creates a new BaseAgent from the given configuration.
func NewBaseAgent(ac *AgentConfig) *Agent {
	return &Agent{
		cfg:         ac.Config,
		llm:         ac.LLM,
		summarizer:  ac.Summarizer,
		messages:    ac.Messages,
		toolStore:   ac.ToolStore,
		maskService: ac.MaskService,
		printer:     ac.Printer,
		logPrefix:   ac.LogPrefix,
	}
}

// Name returns the agent's name.
func (b *Agent) Name() string {
	return b.name
}

// Messages returns the current working message history (the LLM context,
// possibly compacted).
func (b *Agent) Messages() []openai.ChatCompletionMessage {
	return b.messages
}

// SetMessages replaces the message history and resets the archival full log
// to the same content (used on session restore and explicit history resets).
func (b *Agent) SetMessages(msgs []openai.ChatCompletionMessage) {
	b.messages = msgs
	b.fullLog = append([]openai.ChatCompletionMessage(nil), msgs...)
}

// FullMessages returns the append-only archival conversation log. It is
// never compacted or trimmed, so it contains the complete history since the
// last SetMessages (session creation or restore).
//
// The returned slice is the internal storage: callers must treat it as
// read-only (copy before mutating), like Messages().
func (b *Agent) FullMessages() []openai.ChatCompletionMessage {
	if b.fullLog == nil {
		return b.messages
	}
	return b.fullLog
}

// SetOnCompaction installs a callback invoked after a successful automatic
// compaction with the working-context message counts before and after.
// Passing nil removes the callback. Not safe to call concurrently with a
// running ask loop; install it before starting prompts.
func (b *Agent) SetOnCompaction(fn func(before, after int)) {
	b.onCompaction = fn
}

// appendMessage appends a message to both the working context and the
// archival full log. The full log is initialized lazily from the current
// working context so agents constructed via NewBaseAgent (without an
// explicit SetMessages) still archive their initial history.
func (b *Agent) appendMessage(msg openai.ChatCompletionMessage) {
	b.ensureFullLog()
	b.messages = append(b.messages, msg)
	b.fullLog = append(b.fullLog, msg)
}

// Config returns the agent's configuration.
func (b *Agent) Config() *config.Config {
	return b.cfg
}

// SetLLM replaces the LLM client (used for reconfiguration).
func (b *Agent) SetLLM(llm *openai.Client) {
	b.llm = llm
}

// Summarizer returns the agent's summarizer instance.
func (b *Agent) Summarizer() *summarizer.Summarizer {
	return b.summarizer
}

// ProcessInput processes the given input through the mask service.
func (b *Agent) ProcessInput(ctx context.Context, input string) string {
	if b.maskService == nil {
		return input
	}
	return b.maskService.Process(ctx, input)
}

// TokenUsage returns the token usage statistics from the last LLM request.
// Returns promptTokens, completionTokens, totalTokens.
func (b *Agent) TokenUsage() (int, int, int) {
	return b.lastPromptTokens, b.lastCompletionTokens, b.lastTotalTokens
}

// ContextUsagePercent returns the percentage of context window used based on the last request.
// Returns 0 if context size is not configured.
func (b *Agent) ContextUsagePercent() int {
	contextSize := b.cfg.ProfileParamInt("llm.context")
	if contextSize <= 0 || b.lastPromptTokens == 0 {
		return 0
	}
	return (b.lastPromptTokens * 100) / contextSize
}

// FormatTokenUsage returns a human-readable string like "52.5K (25%)".
func (b *Agent) FormatTokenUsage() string {
	if b.lastPromptTokens == 0 {
		return ""
	}

	// Format tokens as K if >= 1000
	var tokenStr string
	if b.lastPromptTokens >= 1000 {
		k := float64(b.lastPromptTokens) / 1000.0
		if k == float64(int(k)) {
			tokenStr = fmt.Sprintf("%.0fK", k)
		} else {
			tokenStr = fmt.Sprintf("%.1fK", k)
		}
	} else {
		tokenStr = fmt.Sprintf("%d", b.lastPromptTokens)
	}

	// Add percentage if context is configured
	percent := b.ContextUsagePercent()
	if percent > 0 {
		return fmt.Sprintf("%s (%d%%)", tokenStr, percent)
	}
	return tokenStr
}

// updateTokenUsage updates the token usage statistics from an LLM response.
func (b *Agent) updateTokenUsage(usage openai.Usage) {
	b.lastPromptTokens = usage.PromptTokens
	b.lastCompletionTokens = usage.CompletionTokens
	b.lastTotalTokens = usage.TotalTokens

	// Accumulate completion tokens globally (main agent + all subagents).
	if usage.CompletionTokens > 0 {
		TotalGeneratedTokens.Add(int64(usage.CompletionTokens))
	}
}

// FormatTotalGeneratedTokens returns a human-readable string of total generated tokens
// (e.g., "15.2K", "3.2M"). Returns empty string if no tokens were generated.
func FormatTotalGeneratedTokens() string {
	total := TotalGeneratedTokens.Load()
	if total == 0 {
		return ""
	}
	return FormatTokenCount(total)
}

// FormatTokenCount formats a token count as a human-readable string (e.g., "15.2K", "3.2M").
func FormatTokenCount(count int64) string {
	switch {
	case count >= 1_000_000:
		m := float64(count) / 1_000_000.0
		if m == float64(int(m)) {
			return fmt.Sprintf("%.0fM", m)
		}
		return fmt.Sprintf("%.1fM", m)
	case count >= 1_000:
		k := float64(count) / 1_000.0
		if k == float64(int(k)) {
			return fmt.Sprintf("%.0fK", k)
		}
		return fmt.Sprintf("%.1fK", k)
	default:
		return fmt.Sprintf("%d", count)
	}
}

// FormatGeneratedTokens returns a human-readable string of total generated tokens.
func (b *Agent) FormatGeneratedTokens() string {
	return FormatTotalGeneratedTokens()
}

// EstimateTokens returns a rough token count for a single message.
func EstimateTokens(m openai.ChatCompletionMessage) int {
	chars := len(m.Role) + len(m.Content)
	// Only text parts are counted; image parts contribute ~0 to this rough
	// estimate (acceptable — real usage counters take over after the first
	// LLM response).
	for _, part := range m.MultiContent {
		chars += len(part.Text)
	}
	for _, tc := range m.ToolCalls {
		chars += len(tc.Function.Name) + len(tc.Function.Arguments)
	}
	t := max(chars/CharsPerToken, 1)
	return t
}

// TrimMessages returns a copy of messages that fits within the context window.
func (b *Agent) TrimMessages(reservedOutputTokens int) []openai.ChatCompletionMessage {
	if b.cfg.ProfileParamInt("llm.context") <= 0 {
		return b.messages
	}
	if len(b.messages) == 0 {
		return b.messages
	}

	budget := b.cfg.ProfileParamInt("llm.context") - reservedOutputTokens
	if budget <= 0 {
		budget = b.cfg.ProfileParamInt("llm.context")
	}

	system := b.messages[0]
	budget -= EstimateTokens(system)

	tail := b.messages[1:]
	keep := make([]openai.ChatCompletionMessage, 0, len(tail))
	for _, t := range slices.Backward(tail) {
		cost := EstimateTokens(t)
		if budget-cost < 0 {
			break
		}
		budget -= cost
		keep = append(keep, t)
	}

	for l, r := 0, len(keep)-1; l < r; l, r = l+1, r-1 {
		keep[l], keep[r] = keep[r], keep[l]
	}

	// The kept slice is a contiguous suffix of the history, so tool responses
	// always follow their assistant tool_calls message — except at the very
	// start: leading role=tool messages are orphans whose originating assistant
	// message was dropped by the budget. Strip them so the boundary never
	// splits an assistant tool_calls message from its tool responses.
	orphaned := 0
	for orphaned < len(keep) && keep[orphaned].Role == openai.ChatMessageRoleTool {
		orphaned++
	}
	keep = keep[orphaned:]

	// A cancelled turn can leave a trailing assistant tool_calls message
	// whose tool responses were never appended (the prompt was cancelled
	// mid-turn and the partial history was persisted). Such a dangling
	// chain is rejected by OpenAI-compatible APIs, so drop it here.
	keep = dropDanglingToolCalls(keep)

	trimmed := make([]openai.ChatCompletionMessage, 0, 1+len(keep))
	trimmed = append(trimmed, system)
	trimmed = append(trimmed, keep...)

	if dropped := len(tail) - len(keep); dropped > 0 { // includes stripped orphan tool messages
		b.printer.Debug(b.logPrefix+": trimmed message history to fit context window",
			"dropped", dropped, "kept", len(keep))
	}

	return trimmed
}

// dropDanglingToolCalls removes trailing incomplete tool-call chains: an
// assistant tool_calls message whose responses are missing entirely or only
// partially present at the end of msgs (a cancelled turn can persist such a
// chain). Complete chains earlier in the history are preserved.
func dropDanglingToolCalls(msgs []openai.ChatCompletionMessage) []openai.ChatCompletionMessage {
	for len(msgs) > 0 {
		// Find the last non-tool message; everything after it is a run of
		// tool responses belonging to it (contiguous suffix invariant).
		i := len(msgs) - 1
		for i >= 0 && msgs[i].Role == openai.ChatMessageRoleTool {
			i--
		}
		if i < 0 {
			// Only tool messages remain — all orphans.
			return nil
		}

		last := msgs[i]
		if last.Role != openai.ChatMessageRoleAssistant || len(last.ToolCalls) == 0 {
			break
		}

		answered := make(map[string]bool, len(msgs)-i-1)
		for _, t := range msgs[i+1:] {
			answered[t.ToolCallID] = true
		}
		complete := true
		for _, tc := range last.ToolCalls {
			if !answered[tc.ID] {
				complete = false
				break
			}
		}
		if complete {
			break
		}

		// Drop the incomplete chain and re-check: an earlier chain may
		// also have been left incomplete by a previous cancellation.
		msgs = msgs[:i]
	}

	return msgs
}

// CompactIfNeeded checks whether the message history has reached the compaction
// threshold and, if so, replaces messages with a summarized version.
func (b *Agent) CompactIfNeeded(ctx context.Context) {
	if b.summarizer == nil {
		return
	}

	// Use real prompt token count from last request if available, otherwise fall back to estimation
	needsCompaction := false
	if b.lastPromptTokens > 0 {
		threshold := b.compactionThreshold()
		if threshold > 0 && b.lastPromptTokens >= threshold {
			needsCompaction = true
		}
	} else {
		// Fall back to estimation-based compaction
		needsCompaction = b.summarizer.NeedsCompaction(b.messages)
	}

	if !needsCompaction {
		return
	}

	before := len(b.messages)

	// Snapshot the archival log BEFORE replacing the working context: for
	// agents constructed with pre-populated history (no SetMessages), the
	// lazy fullLog init in appendMessage would otherwise capture the
	// already-compacted context and lose the pre-compaction history.
	b.ensureFullLog()

	compacted, err := b.summarizer.Compact(ctx, b.messages)
	if err != nil {
		b.printer.Error(b.logPrefix+": history compaction failed, continuing with full history", "err", err)
		return
	}

	// A no-op compaction (e.g. the boundary alignment consumed the whole
	// history) must not reset counters or announce a compaction event.
	if len(compacted) >= before {
		return
	}

	// Only the working context is compacted; the archival full log keeps
	// the complete history for persistence and replay.
	b.messages = compacted

	// Reset token usage after compaction since the message history changed
	b.lastPromptTokens = 0
	b.lastCompletionTokens = 0
	b.lastTotalTokens = 0

	if b.onCompaction != nil {
		b.onCompaction(before, len(compacted))
	}
}

// replaceWorkingContext replaces only the working LLM context, leaving the
// archival full log untouched (used by manual compaction via AgentHandle).
func (b *Agent) replaceWorkingContext(msgs []openai.ChatCompletionMessage) {
	b.ensureFullLog()
	b.messages = msgs
}

// ensureFullLog initializes the archival log from the current working
// context if it has not been initialized yet.
func (b *Agent) ensureFullLog() {
	if b.fullLog == nil {
		b.fullLog = append([]openai.ChatCompletionMessage(nil), b.messages...)
	}
}

// compactionThreshold returns the token threshold for triggering compaction.
func (b *Agent) compactionThreshold() int {
	// Try to get explicit threshold from config (absolute token count)
	if cfgThreshold := b.cfg.Int("compact.threshold"); cfgThreshold > 0 {
		return cfgThreshold
	}
	// Otherwise use threshold_ratio of context window
	if cfgContext := b.cfg.ProfileParamInt("llm.context"); cfgContext > 0 {
		ratio := b.cfg.Float64("compact.threshold_ratio")
		return int(float64(cfgContext) * ratio)
	}
	return 0
}

// AskLoopConfig holds configuration for the Ask loop.
type AskLoopConfig struct {
	// Temperature is the LLM temperature (can be overridden per-agent).
	Temperature float32
	// StreamHandler enables streaming mode when non-nil.
	// When set, the LLM response will be streamed and events will be sent to the handler.
	StreamHandler stream.Handler
	// OnInfiniteLoop is called when an infinite loop is detected.
	// If nil, the default behavior is to return the last answer content.
	// If provided, it should return the content and error to return.
	OnInfiniteLoop func(beginIndex int, messages []openai.ChatCompletionMessage, lastAnswerContent string) (string, error)
}

// AskLoop executes the common ask loop logic.
// userInput should already be processed by MaskService if needed.
// If loopCfg.StreamHandler is non-nil, streaming mode is used.
func (b *Agent) AskLoop(ctx context.Context, userInput string, loopCfg *AskLoopConfig) (string, error) {
	if loopCfg.StreamHandler != nil {
		return b.askLoopStreaming(ctx, userInput, loopCfg)
	}
	return b.askLoopNonStreaming(ctx, userInput, loopCfg)
}

// AskLoopWithMessages executes the ask loop with pre-built messages already injected.
// Unlike AskLoop, this method does not append a user message - the messages parameter
// should already contain the complete message sequence to send to the LLM.
// If loopCfg.StreamHandler is non-nil, streaming mode is used.
func (b *Agent) AskLoopWithMessages(ctx context.Context, messages []openai.ChatCompletionMessage, loopCfg *AskLoopConfig) (string, error) {
	// Compact BEFORE appending synthetic messages to ensure they are not compacted away
	b.CompactIfNeeded(ctx)

	// Append pre-built messages to history
	for _, msg := range messages {
		b.appendMessage(msg)
	}

	// Call the regular loop with empty userInput to skip user message append
	if loopCfg.StreamHandler != nil {
		return b.askLoopStreaming(ctx, "", loopCfg)
	}
	return b.askLoopNonStreaming(ctx, "", loopCfg)
}

// askLoopNonStreaming executes the ask loop using non-streaming API calls.
func (b *Agent) askLoopNonStreaming(ctx context.Context, userInput string, loopCfg *AskLoopConfig) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()

	select {
	case <-ctx.Done():
		return "", fmt.Errorf("%s: context cancelled: %w", b.logPrefix, ctx.Err())
	default:
	}

	b.CompactIfNeeded(ctx)

	// Only append user message if userInput is not empty
	// (empty means messages were already injected via AskLoopWithMessages)
	if userInput != "" {
		b.appendMessage(openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: userInput,
		})
	}

	beginIndex := len(b.messages)

	// Build tool list from registered plugins.
	tools := make([]openai.Tool, 0, 32)

	for _, t := range b.toolStore.Tools() {
		def := t.Definition()
		tools = append(tools, def)
	}

	noProgressCount := 0

	lastAnswerContent := ""

	alreadyDoneToolCalls := map[ToolRecord]struct{}{}
	allToolCallStat := map[ToolRecord]int{}

	var agentCounter atomic.Int64

	// toolMu serializes sequential tool calls within this ask loop only.
	// It must be loop-local: a tool may launch nested agents (agent_* or
	// flow_* tools) whose own loops take their own locks. A shared global
	// lock would deadlock when a nested agent calls a sequential tool while
	// the outer loop still holds the lock for the launching tool.
	var toolMu sync.RWMutex

	for range MaxAskLoopIteration {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("%s: context cancelled: %w", b.logPrefix, ctx.Err())
		default:
		}

		reserved := 0
		if b.cfg.ProfileParamInt("llm.context") > 0 {
			reserved = b.cfg.ProfileParamInt("llm.context") / ReservedOutputFraction
		}
		trimmed := b.TrimMessages(reserved)

		// When the search tool call limit has been reached, send the request
		// without any tools so the LLM is forced to produce a final text answer
		// instead of attempting further tool calls (which would loop forever).
		activeTools := tools

		resp, err := b.llm.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
			Model:           b.cfg.ProfileParamString("llm.model"),
			Messages:        trimmed,
			Tools:           activeTools,
			Temperature:     loopCfg.Temperature,
			TopP:            float32(b.cfg.ProfileParamFloat64("llm.top_p")),
			ReasoningEffort: b.cfg.ProfileParamString("llm.reasoning_effort"),
		})
		if err != nil {
			return "", fmt.Errorf("%s: LLM request failed: %w", b.logPrefix, err)
		}

		// Update token usage statistics
		b.updateTokenUsage(resp.Usage)

		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("%s: empty response from LLM", b.logPrefix)
		}

		choice := resp.Choices[0]
		b.appendMessage(choice.Message)

		if choice.FinishReason == openai.FinishReasonLength {
			b.printer.Error(b.logPrefix + ": LLM response was truncated (finish_reason=length); the answer may be incomplete")
			// Return whatever content we have; continuing would just repeat the same truncated response
			return choice.Message.Content, nil
		}

		if b.printer != nil && strings.TrimSpace(choice.Message.Content) == "" && len(choice.Message.ToolCalls) == 0 {
			b.printer.Warn(b.logPrefix + ": LLM returned an empty response (no content and no tool calls)")
		}

		// Some OpenAI-compatible providers (e.g. GLM) return finish_reason
		// "stop" together with tool calls, so branch on the presence of tool
		// calls rather than on finish_reason alone.
		if len(choice.Message.ToolCalls) > 0 || choice.FinishReason == openai.FinishReasonToolCalls { //nolint:nestif // later.
			type toolResult struct {
				toolCall openai.ToolCall
				result   string
				err      error
			}

			results := make(chan toolResult, len(choice.Message.ToolCalls))

			var wg sync.WaitGroup

			// executeTool runs a single tool call and sends the result to results.
			executeTool := func(tc openai.ToolCall) {
				name := tc.Function.Name
				args := tc.Function.Arguments

				var result string
				if tool, err := b.toolStore.GetTool(name); err == nil {
					if !tool.IsAgent {
						if tool.Sequential {
							toolMu.Lock()
							defer toolMu.Unlock()
						} else {
							toolMu.RLock()
							defer toolMu.RUnlock()
						}
					} else {
						if err := WaitCanRun(ctx, &agentCounter, false); err != nil {
							result = fmt.Sprintf("run agent error: %s", err.Error())
							results <- toolResult{toolCall: tc, result: result}
							return
						}
						defer func() {
							agentCounter.Add(-1)
						}()
					}
					result = tool.Execute(ctx, []byte(args))
				} else {
					result = "error: unknown tool " + name
				}

				results <- toolResult{toolCall: tc, result: result}
			}

			// Split tool calls into parallel and sequential buckets.
			// Sequential tools (e.g. edit, file_write) must not run
			// concurrently because they mutate shared state (the filesystem).
			var toolCalls []openai.ToolCall

			for _, toolCall := range choice.Message.ToolCalls {
				toolKey := ToolRecord{Name: toolCall.Function.Name, Args: toolCall.Function.Arguments}

				tool, err := b.toolStore.GetTool(toolCall.Function.Name)
				if err != nil {
					b.appendMessage(openai.ChatCompletionMessage{
						Role:       openai.ChatMessageRoleTool,
						Content:    "error: unknown tool " + toolCall.Function.Name,
						ToolCallID: toolCall.ID,
					})
					b.printer.Error("unknown tool call", "tool", toolKey.Name, "args", toolKey.Args)
					continue
				}

				if tool.RateLimit == 0 {
					if _, has := alreadyDoneToolCalls[toolKey]; has {
						b.appendMessage(openai.ChatCompletionMessage{
							Role:       openai.ChatMessageRoleTool,
							Content:    LoopToolResponse,
							ToolCallID: toolCall.ID,
						})
						b.printer.Warn("llm require double tool call", "tool", toolKey.Name, "args", toolKey.Args)
						continue
					}
					alreadyDoneToolCalls[toolKey] = struct{}{}
				}

				// Determine the rate limit key: use ToolKey if UseToolKey is true, otherwise use Name
				rateLimitKey := ToolRecord{Name: toolCall.Function.Name}
				if tool.UseToolKey {
					rateLimitKey = toolKey
				}

				allToolCallStat[rateLimitKey]++
				if tool.RateLimit > 0 && tool.RateLimit < allToolCallStat[rateLimitKey] {
					b.appendMessage(openai.ChatCompletionMessage{
						Role:       openai.ChatMessageRoleTool,
						Content:    LoopToolResponse,
						ToolCallID: toolCall.ID,
					})
					b.printer.Warn("tool call limit reached", "tool", toolKey.Name, "args", toolKey.Args)
					continue
				}

				toolCalls = append(toolCalls, toolCall)
			}

			noProgressCount++

			// Run parallel tools concurrently.
			for _, tc := range toolCalls {
				noProgressCount = 0
				wg.Add(1)
				go func(tc openai.ToolCall) {
					defer wg.Done()
					executeTool(tc)
				}(tc)
			}
			wg.Wait()

			close(results)

			for r := range results {
				message := r.result
				if r.err != nil {
					b.printer.Error(b.logPrefix+": tool execution failed", "tool", r.toolCall.Function.Name, "err", r.err)
					message = r.err.Error()
				}

				b.appendMessage(openai.ChatCompletionMessage{
					Role:       openai.ChatMessageRoleTool,
					Content:    message,
					ToolCallID: r.toolCall.ID,
				})
			}

			lastAnswerContent = choice.Message.Content

			if noProgressCount >= NoProgressCountMax {
				b.printer.Warn("broke potential infinite loop")
				if beginIndex < len(b.messages) {
					b.messages = b.messages[:beginIndex]
				}
				if loopCfg.OnInfiniteLoop != nil {
					return loopCfg.OnInfiniteLoop(beginIndex, b.messages, lastAnswerContent)
				}
				return lastAnswerContent, nil
			}

			continue
		}

		return choice.Message.Content, nil
	}

	b.printer.Warn("broke potential infinite loop")
	if beginIndex < len(b.messages) {
		b.messages = b.messages[:beginIndex]
	}
	if loopCfg.OnInfiniteLoop != nil {
		return loopCfg.OnInfiniteLoop(beginIndex, b.messages, lastAnswerContent)
	}
	return lastAnswerContent, nil
}

// askLoopStreaming executes the ask loop using streaming API calls.
func (b *Agent) askLoopStreaming(ctx context.Context, userInput string, loopCfg *AskLoopConfig) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()

	b.CompactIfNeeded(ctx)

	// Only append user message if userInput is not empty
	// (empty means messages were already injected via AskLoopWithMessages)
	if userInput != "" {
		b.appendMessage(openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: userInput,
		})
	}

	beginIndex := len(b.messages)

	// Build tool list from registered plugins.
	tools := make([]openai.Tool, 0, 32)

	for _, t := range b.toolStore.Tools() {
		def := t.Definition()
		tools = append(tools, def)
	}

	noProgressCount := 0
	lastAnswerContent := ""
	alreadyDoneToolCalls := map[ToolRecord]struct{}{}
	allToolCallStat := map[ToolRecord]int{}
	var agentCounter atomic.Int64

	// toolMu serializes sequential tool calls within this ask loop only.
	// It must be loop-local: a tool may launch nested agents (agent_* or
	// flow_* tools) whose own loops take their own locks. A shared global
	// lock would deadlock when a nested agent calls a sequential tool while
	// the outer loop still holds the lock for the launching tool.
	var toolMu sync.RWMutex

	// Optional per-tool lifecycle events (start/finish) for handlers that
	// need precise tool attribution (e.g. the ACP backend). Captured here
	// because the package name stream is shadowed by a local variable below.
	lifecycle, _ := loopCfg.StreamHandler.(stream.ToolLifecycleHandler)

	notifyToolStart := func(ctx context.Context, tc openai.ToolCall, result stream.ToolStartResult) {
		if lifecycle != nil {
			lifecycle.OnToolStart(ctx, tc, result)
		}
	}

	for range MaxAskLoopIteration {
		// Check for context cancellation before starting new iteration
		if err := ctx.Err(); err != nil {
			loopCfg.StreamHandler.OnError(ctx, err)
			return "", fmt.Errorf("%s: context cancelled: %w", b.logPrefix, err)
		}

		reserved := 0
		if b.cfg.ProfileParamInt("llm.context") > 0 {
			reserved = b.cfg.ProfileParamInt("llm.context") / ReservedOutputFraction
		}
		trimmed := b.TrimMessages(reserved)

		activeTools := tools

		llmStream, err := b.llm.CreateChatCompletionStream(ctx, openai.ChatCompletionRequest{
			Model:           b.cfg.ProfileParamString("llm.model"),
			Messages:        trimmed,
			Tools:           activeTools,
			Temperature:     loopCfg.Temperature,
			TopP:            float32(b.cfg.ProfileParamFloat64("llm.top_p")),
			ReasoningEffort: b.cfg.ProfileParamString("llm.reasoning_effort"),
			StreamOptions:   &openai.StreamOptions{IncludeUsage: true},
		})
		if err != nil {
			loopCfg.StreamHandler.OnError(ctx, fmt.Errorf("%s: LLM stream request failed: %w", b.logPrefix, err))
			return "", fmt.Errorf("%s: LLM stream request failed: %w", b.logPrefix, err)
		}

		// Accumulate streamed content and tool calls
		var fullContent strings.Builder
		var finishReason openai.FinishReason
		toolCallsMap := make(map[int]*openai.ToolCall) // index -> tool call accumulator

		for {
			response, err := llmStream.Recv()
			if err != nil {
				llmStream.Close()
				if errors.Is(err, io.EOF) {
					break
				}
				// Check if context was cancelled
				if ctx.Err() != nil {
					loopCfg.StreamHandler.OnError(ctx, ctx.Err())
					return "", fmt.Errorf("%s: context cancelled during stream: %w", b.logPrefix, ctx.Err())
				}
				loopCfg.StreamHandler.OnError(ctx, fmt.Errorf("%s: stream receive error: %w", b.logPrefix, err))
				return "", fmt.Errorf("%s: stream receive error: %w", b.logPrefix, err)
			}

			if len(response.Choices) == 0 {
				// Update token usage if present (usually in the last chunk)
				if response.Usage != nil {
					b.updateTokenUsage(*response.Usage)
				}
				continue
			}

			choice := response.Choices[0]
			delta := choice.Delta
			// Some OpenAI-compatible providers send extra chunks with an empty
			// finish_reason after the chunk that carries it. Keep the last
			// non-empty value so tool calls are not silently dropped.
			if choice.FinishReason != "" {
				finishReason = choice.FinishReason
			}

			// Accumulate text content
			if delta.Content != "" {
				fullContent.WriteString(delta.Content)
				if err := loopCfg.StreamHandler.OnContent(ctx, delta.Content); err != nil {
					llmStream.Close()
					// Check if handler error is due to context cancellation
					if ctx.Err() != nil {
						loopCfg.StreamHandler.OnError(ctx, ctx.Err())
						return "", fmt.Errorf("%s: context cancelled in handler: %w", b.logPrefix, ctx.Err())
					}
					loopCfg.StreamHandler.OnError(ctx, fmt.Errorf("%s: stream handler error: %w", b.logPrefix, err))
					return "", fmt.Errorf("%s: stream handler error: %w", b.logPrefix, err)
				}
			}

			// Handle reasoning content
			if strings.TrimSpace(delta.ReasoningContent) != "" {
				if err := loopCfg.StreamHandler.OnReasoning(ctx, delta.ReasoningContent); err != nil {
					llmStream.Close()
					if ctx.Err() != nil {
						loopCfg.StreamHandler.OnError(ctx, ctx.Err())
						return "", fmt.Errorf("%s: context cancelled in handler: %w", b.logPrefix, ctx.Err())
					}
					loopCfg.StreamHandler.OnError(ctx, fmt.Errorf("%s: stream handler reasoning error: %w", b.logPrefix, err))
					return "", fmt.Errorf("%s: stream handler reasoning error: %w", b.logPrefix, err)
				}
			}

			// Accumulate tool calls by index
			for _, tc := range delta.ToolCalls {
				var idx int
				if tc.Index != nil {
					idx = *tc.Index
				}
				if existing, ok := toolCallsMap[idx]; ok {
					// Accumulate partial tool call
					existing.Function.Arguments += tc.Function.Arguments
					if tc.Function.Name != "" {
						existing.Function.Name = tc.Function.Name
					}
					if tc.ID != "" {
						existing.ID = tc.ID
					}
					if tc.Type != "" {
						existing.Type = tc.Type
					}
				} else {
					// New tool call; streamed chunks may omit the type, default to function
					toolType := tc.Type
					if toolType == "" {
						toolType = openai.ToolTypeFunction
					}
					toolCallsMap[idx] = &openai.ToolCall{
						Index: tc.Index,
						ID:    tc.ID,
						Type:  toolType,
						Function: openai.FunctionCall{
							Name:      tc.Function.Name,
							Arguments: tc.Function.Arguments,
						},
					}
				}
			}

			// Update token usage if present
			if response.Usage != nil {
				b.updateTokenUsage(*response.Usage)
			}
		}

		llmStream.Close()

		// Convert tool calls map to slice
		toolCalls := make([]openai.ToolCall, 0, len(toolCallsMap))
		for _, tc := range toolCallsMap {
			toolCalls = append(toolCalls, *tc)
		}

		// Create the assistant message
		assistantMessage := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleAssistant,
			Content: fullContent.String(),
		}
		if len(toolCalls) > 0 {
			assistantMessage.ToolCalls = toolCalls
		}

		b.appendMessage(assistantMessage)

		if finishReason == openai.FinishReasonLength {
			b.printer.Error(b.logPrefix + ": LLM response was truncated (finish_reason=length); the answer may be incomplete")
			_ = loopCfg.StreamHandler.OnComplete(ctx)
			return fullContent.String(), nil
		}

		if b.printer != nil && strings.TrimSpace(fullContent.String()) == "" && len(toolCalls) == 0 {
			b.printer.Warn(b.logPrefix + ": LLM returned an empty response (no content and no tool calls)")
		}

		// Some OpenAI-compatible providers (e.g. GLM) return finish_reason
		// "stop" together with tool calls, so branch on the presence of tool
		// calls rather than on finish_reason alone.
		if len(toolCalls) > 0 || finishReason == openai.FinishReasonToolCalls { //nolint:nestif // later
			type toolResult struct {
				toolCall openai.ToolCall
				result   string
				err      error
			}

			results := make(chan toolResult, len(toolCalls))
			var wg sync.WaitGroup

			// Notify handler about tool calls before execution
			for _, tc := range toolCalls {
				if err := loopCfg.StreamHandler.OnToolCall(ctx, tc); err != nil {
					// Check if error is due to context cancellation
					if ctx.Err() != nil {
						loopCfg.StreamHandler.OnError(ctx, ctx.Err())
						return "", fmt.Errorf("%s: context cancelled in tool call handler: %w", b.logPrefix, ctx.Err())
					}
					b.printer.Error(b.logPrefix+": stream handler tool call error", "tool", tc.Function.Name, "err", err)
				}
			}

			// executeTool runs a single tool call and sends the result to results.
			executeTool := func(tc openai.ToolCall) {
				name := tc.Function.Name
				args := tc.Function.Arguments

				var result string
				if tool, err := b.toolStore.GetTool(name); err == nil {
					if !tool.IsAgent {
						if tool.Sequential {
							toolMu.Lock()
							defer toolMu.Unlock()
						} else {
							toolMu.RLock()
							defer toolMu.RUnlock()
						}
					} else {
						if err := WaitCanRun(ctx, &agentCounter, false); err != nil {
							result = fmt.Sprintf("run agent error: %s", err.Error())
							if lifecycle != nil {
								lifecycle.OnToolFinish(ctx, tc, result, err)
							}
							results <- toolResult{toolCall: tc, result: result, err: err}
							return
						}
						defer func() {
							agentCounter.Add(-1)
						}()
					}
					result = tool.Execute(ctx, []byte(args))
				} else {
					result = "error: unknown tool " + name
				}

				if lifecycle != nil {
					lifecycle.OnToolFinish(ctx, tc, result, nil)
				}

				results <- toolResult{toolCall: tc, result: result}
			}

			var filteredToolCalls []openai.ToolCall

			for _, toolCall := range toolCalls {
				toolKey := ToolRecord{Name: toolCall.Function.Name, Args: toolCall.Function.Arguments}

				tool, err := b.toolStore.GetTool(toolCall.Function.Name)
				if err != nil {
					b.appendMessage(openai.ChatCompletionMessage{
						Role:       openai.ChatMessageRoleTool,
						Content:    "error: unknown tool " + toolCall.Function.Name,
						ToolCallID: toolCall.ID,
					})
					b.printer.Error("unknown tool call", "tool", toolKey.Name, "args", toolKey.Args)
					notifyToolStart(ctx, toolCall, stream.ToolStartUnknown)
					continue
				}

				if tool.RateLimit == 0 {
					if _, has := alreadyDoneToolCalls[toolKey]; has {
						b.appendMessage(openai.ChatCompletionMessage{
							Role:       openai.ChatMessageRoleTool,
							Content:    LoopToolResponse,
							ToolCallID: toolCall.ID,
						})
						b.printer.Warn("llm require double tool call", "tool", toolKey.Name, "args", toolKey.Args)
						notifyToolStart(ctx, toolCall, stream.ToolStartDuplicate)
						continue
					}
					alreadyDoneToolCalls[toolKey] = struct{}{}
				}

				rateLimitKey := ToolRecord{Name: toolCall.Function.Name}
				if tool.UseToolKey {
					rateLimitKey = toolKey
				}

				allToolCallStat[rateLimitKey]++
				if tool.RateLimit > 0 && tool.RateLimit < allToolCallStat[rateLimitKey] {
					b.appendMessage(openai.ChatCompletionMessage{
						Role:       openai.ChatMessageRoleTool,
						Content:    LoopToolResponse,
						ToolCallID: toolCall.ID,
					})
					b.printer.Warn("tool call limit reached", "tool", toolKey.Name, "args", toolKey.Args)
					notifyToolStart(ctx, toolCall, stream.ToolStartRateLimited)
					continue
				}

				filteredToolCalls = append(filteredToolCalls, toolCall)
				notifyToolStart(ctx, toolCall, stream.ToolStartExecute)
			}

			noProgressCount++

			// Run parallel tools concurrently.
			for _, tc := range filteredToolCalls {
				noProgressCount = 0
				wg.Add(1)
				go func(tc openai.ToolCall) {
					defer wg.Done()
					executeTool(tc)
				}(tc)
			}
			wg.Wait()

			close(results)

			for r := range results {
				message := r.result
				if r.err != nil {
					b.printer.Error(b.logPrefix+": tool execution failed", "tool", r.toolCall.Function.Name, "err", r.err)
					message = r.err.Error()
				}

				b.appendMessage(openai.ChatCompletionMessage{
					Role:       openai.ChatMessageRoleTool,
					Content:    message,
					ToolCallID: r.toolCall.ID,
				})
			}

			lastAnswerContent = fullContent.String()

			if noProgressCount >= NoProgressCountMax {
				b.printer.Warn("broke potential infinite loop")
				if beginIndex < len(b.messages) {
					b.messages = b.messages[:beginIndex]
				}
				_ = loopCfg.StreamHandler.OnComplete(ctx)
				if loopCfg.OnInfiniteLoop != nil {
					return loopCfg.OnInfiniteLoop(beginIndex, b.messages, lastAnswerContent)
				}
				return lastAnswerContent, nil
			}

			continue
		}

		// Final text response
		_ = loopCfg.StreamHandler.OnComplete(ctx)
		return fullContent.String(), nil
	}

	b.printer.Warn("broke potential infinite loop")
	if beginIndex < len(b.messages) {
		b.messages = b.messages[:beginIndex]
	}
	_ = loopCfg.StreamHandler.OnComplete(ctx)
	if loopCfg.OnInfiniteLoop != nil {
		return loopCfg.OnInfiniteLoop(beginIndex, b.messages, lastAnswerContent)
	}
	return lastAnswerContent, nil
}

// GlobalPrinterAdapter wraps the global printer functions to implement PrinterAdapter.
type GlobalPrinterAdapter struct{}

func (GlobalPrinterAdapter) Error(msg string, keysAndValues ...any) {
	printer.Error(msg, keysAndValues...)
}

func (GlobalPrinterAdapter) Warn(msg string, keysAndValues ...any) {
	printer.Warn(msg, keysAndValues...)
}

func (GlobalPrinterAdapter) Debug(msg string, keysAndValues ...any) {
	printer.Debug(msg, keysAndValues...)
}

func (GlobalPrinterAdapter) ToolCall(typeIcon string, message string, params ...any) {
	printer.ToolCall(typeIcon, message, params...)
}

func (GlobalPrinterAdapter) SetActivity(name string) {
	printer.SetActivity(name)
}

// ToolStoreWrapper wraps *tools.Store to implement ToolStoreAdapter.
type ToolStoreWrapper struct {
	Store *tools.Store
}

func (t *ToolStoreWrapper) Tools() []tools.Tool {
	return t.Store.Tools()
}

func (t *ToolStoreWrapper) GetTool(name string) (tools.Tool, error) {
	return t.Store.GetTool(name)
}

// MaskServiceWrapper wraps plugin.MaskService to implement MaskServiceAdapter.
type MaskServiceWrapper struct {
	Service plugin.MaskService
}

func (m *MaskServiceWrapper) Process(ctx context.Context, input string) string {
	return m.Service.Process(ctx, input)
}

// Ask sends the user input to the LLM, handles tool calls, and returns the final answer.
func (b *Agent) Ask(ctx context.Context, input string) (string, error) {
	if !b.isMain {
		b.printer.ToolCall(printer.IconRobot, "run subagent "+b.name)
	}

	processedInput := b.ProcessInput(ctx, input)

	temperature := float32(b.Config().ProfileParamFloat64("llm.temperature"))
	if b.Temperature != nil && *b.Temperature > 0 {
		temperature = float32(*b.Temperature)
	}

	loopCfg := &AskLoopConfig{
		Temperature: temperature,
		OnInfiniteLoop: func(beginIndex int, messages []openai.ChatCompletionMessage, lastAnswerContent string) (string, error) {
			return "", ErrInfiniteLoop
		},
	}

	// Resolve the stream handler: a per-request handler installed in the
	// context (ACP prompts, so nested agents stream into the same session)
	// takes precedence over the global state handler (TUI mode).
	if h := stream.HandlerFromContext(ctx); h != nil {
		loopCfg.StreamHandler = h
	} else if b.state != nil && b.state.Stream && b.state.StreamHandler != nil {
		loopCfg.StreamHandler = b.state.StreamHandler
	}

	return b.AskLoop(ctx, processedInput, loopCfg)
}

func (b *Agent) SetMainFlag(flag bool) {
	b.isMain = flag
}

func (b *Agent) Reconfigure() {
	llmCfg := openai.DefaultConfig(b.Config().ProfileParamString("llm.api_key"))
	llmCfg.BaseURL = b.Config().ProfileParamString("llm.base_url")
	llmCfg.HTTPClient = requester.NewFactory(b.Config(), b.state.Printer).Get()
	b.SetLLM(openai.NewClientWithConfig(llmCfg))
}

// HandleCommand processes a slash-command entered by the user.
// Returns (*plugin.ChatCommandResponse, error).
func (b *Agent) HandleCommand(ctx context.Context, line string, knownCommands []plugin.ChatCommand,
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
			handle := &agentHandle{a: b}
			cmdInput := &plugin.ChatCommandInput{
				AgentHandler:  handle,
				Args:          args,
				Printer:       printer.GetDefault(),
				StreamHandler: state.StreamHandler,
			}
			resp, err := cmd.Execute(ctx, cmdInput)
			if err != nil {
				printer.Error("chat: command error", "cmd", cmd.Name, "err", err)
				return nil, err
			}
			return resp, nil
		}
	}

	// Check if the command name matches a flow name (direct flow invocation)
	if state != nil && state.FlowStore != nil {
		flows := state.FlowStore.List()
		for _, flow := range flows {
			if strings.EqualFold(name, flow.Name) {
				// Execute the flow directly
				if err := state.FlowStore.Exec(ctx, flow.Name, args); err != nil {
					return &plugin.ChatCommandResponse{
						Stdout: fmt.Sprintf("Flow execution failed: %v", err),
						NoLog:  true,
					}, nil
				}
				return &plugin.ChatCommandResponse{
					Stdout: fmt.Sprintf("Flow '%s' completed successfully", flow.Name),
					NoLog:  true,
				}, nil
			}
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
