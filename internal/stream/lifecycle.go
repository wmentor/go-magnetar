package stream

import (
	"context"

	"github.com/sashabaranov/go-openai"
)

// ToolLifecycleHandler is an optional extension of Handler that receives
// per-tool lifecycle events. Handlers that implement it get precise
// start/finish notifications for every tool call instead of approximating
// completion at OnComplete time. The agent detects the extension via a type
// assertion; plain Handler implementations keep working unchanged.
//
// ToolStartResult describes how the agent resolved a tool call before
// execution.
type ToolStartResult string

const (
	// ToolStartExecute means the tool call passed all checks and is being executed.
	ToolStartExecute ToolStartResult = "execute"
	// ToolStartUnknown means the requested tool is not registered.
	ToolStartUnknown ToolStartResult = "unknown"
	// ToolStartDuplicate means an identical tool call was already executed.
	ToolStartDuplicate ToolStartResult = "duplicate"
	// ToolStartRateLimited means the tool call exceeded its rate limit.
	ToolStartRateLimited ToolStartResult = "rate_limited"
)

// ToolLifecycleHandler receives per-tool execution events. All callbacks may
// be invoked concurrently from different tool execution goroutines;
// implementations must be safe for concurrent use.
type ToolLifecycleHandler interface {
	// OnToolStart is called after a tool call was resolved but before it is
	// executed. result reports whether the call will run (ToolStartExecute)
	// or was skipped (unknown tool, duplicate, rate limit).
	OnToolStart(ctx context.Context, toolCall openai.ToolCall, result ToolStartResult)

	// OnToolFinish is called when a tool call execution finished. output is
	// the raw tool result string as returned to the LLM; err is non-nil only
	// for execution-level failures (tool-level errors are encoded in output).
	OnToolFinish(ctx context.Context, toolCall openai.ToolCall, output string, err error)
}
