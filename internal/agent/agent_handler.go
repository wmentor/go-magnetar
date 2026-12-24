package agent

import (
	"context"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// --- AgentHandle implementation ---

// agentHandle is a private adapter that exposes ChatAgent internals to chat
// command plugins through the plugin.AgentHandle interface.
type agentHandle struct {
	a *Agent
}

func (h *agentHandle) Reconfigure() {
	h.a.Reconfigure()
}

func (h *agentHandle) Messages() []openai.ChatCompletionMessage {
	out := make([]openai.ChatCompletionMessage, len(h.a.Messages()))
	copy(out, h.a.Messages())
	return out
}

func (h *agentHandle) FullMessages() []openai.ChatCompletionMessage {
	full := h.a.FullMessages()
	out := make([]openai.ChatCompletionMessage, len(full))
	copy(out, full)
	return out
}

func (h *agentHandle) SetMessages(msgs []openai.ChatCompletionMessage) {
	h.a.SetMessages(msgs)
}

func (h *agentHandle) Config() *config.Config {
	return h.a.Config()
}

func (h *agentHandle) Compact(ctx context.Context, mode ...string) error {
	compacted, err := h.a.Summarizer().Compact(ctx, h.a.Messages(), mode...)
	if err != nil {
		return err
	}
	// Replace only the working context: the archival full log must survive
	// manual compaction (ACP persistence and replay read the full log).
	h.a.replaceWorkingContext(compacted)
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
