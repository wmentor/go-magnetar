package session

import (
	"context"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/stream"
)

// Notify kinds emitted to the ACP client. The strings are part of the public
// contract shared with the protocol core.
const (
	// KindMessageChunk carries an incremental LLM text delta.
	KindMessageChunk = "agent_message_chunk"
	// KindThoughtChunk carries an incremental reasoning delta.
	KindThoughtChunk = "agent_thought_chunk"
	// KindToolCall carries the tool name when a tool call is ready for execution.
	KindToolCall = "tool_call"
	// KindToolCallUpdate carries a tool status update ("completed").
	KindToolCallUpdate = "tool_call_update"
)

// notifyHandler adapts stream.Handler events to the plain notify callback used
// by the ACP backend contract. All callbacks are invoked synchronously in the
// handler methods; the protocol layer is responsible for serializing writes.
//
// Approximation: stream.Handler has no per-tool completion event, so
// OnComplete emits one "tool_call_update" ("completed") notification for every
// tool call reported via OnToolCall during the prompt. This marks all pending
// tool calls as completed once the agent turn finishes.
type notifyHandler struct {
	notify  func(kind, text string)
	pending []string
}

// newNotifyHandler creates a stream.Handler that forwards events to notify.
// A nil notify callback is tolerated: events are still tracked but not sent.
func newNotifyHandler(notify func(kind, text string)) stream.Handler {
	return &notifyHandler{notify: notify}
}

func (h *notifyHandler) emit(kind, text string) {
	if h.notify != nil {
		h.notify(kind, text)
	}
}

// OnContent forwards an incremental text delta as an agent message chunk.
func (h *notifyHandler) OnContent(_ context.Context, content string) error {
	h.emit(KindMessageChunk, content)
	return nil
}

// OnReasoning forwards an incremental reasoning delta as an agent thought chunk.
func (h *notifyHandler) OnReasoning(_ context.Context, content string) error {
	h.emit(KindThoughtChunk, content)
	return nil
}

// OnToolCall reports the tool name when a tool call is ready for execution.
func (h *notifyHandler) OnToolCall(_ context.Context, toolCall openai.ToolCall) error {
	h.emit(KindToolCall, toolCall.Function.Name)
	h.pending = append(h.pending, toolCall.Function.Name)
	return nil
}

// OnComplete marks all tool calls reported during the prompt as completed.
func (h *notifyHandler) OnComplete(_ context.Context) error {
	for range h.pending {
		h.emit(KindToolCallUpdate, "completed")
	}
	h.pending = nil
	return nil
}

// OnError is a no-op: prompt failures are reported via the Prompt return value
// (stop reason "refusal" plus the error), not via streaming notifications.
func (h *notifyHandler) OnError(_ context.Context, _ error) {}
