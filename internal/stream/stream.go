package stream

import (
	"context"

	"github.com/sashabaranov/go-openai"
)

// Handler defines the interface for handling streaming events from LLM responses.
// Implementations can use this to process partial content, tool calls, and completion events
// as they arrive during streaming chat completion.
// All methods receive a context.Context parameter to support cancellation.
type Handler interface {
	// OnContent is called when a new text chunk is received from the LLM.
	// The content parameter contains the incremental text (not the full accumulated text).
	// Returns an error if the handler wants to abort the stream.
	OnContent(ctx context.Context, content string) error

	// OnReasoning is called when reasoning/thinking content is received.
	// This is used by models that support reasoning (e.g., deepseek-reasoner).
	// Returns an error if the handler wants to abort the stream.
	OnReasoning(ctx context.Context, content string) error

	// OnToolCall is called when a tool call is fully received and ready to be executed.
	// This is called after all chunks for this tool call have been accumulated.
	// Returns an error if the handler wants to abort the stream.
	OnToolCall(ctx context.Context, toolCall openai.ToolCall) error

	// OnComplete is called when the streaming response is successfully completed.
	OnComplete(ctx context.Context) error

	// OnError is called when an error occurs during streaming.
	OnError(ctx context.Context, err error)
}
