# Streaming Support

go-magnetar supports streaming responses from LLMs, allowing real-time processing of partial content as it arrives.

## Overview

Streaming is controlled at the call site, not through configuration. This provides flexibility for different use cases:
- **CLI mode** (`echo message | go-magnetar`): No streaming needed
- **TUI mode**: Streaming enabled automatically for real-time display
- **Web server**: Can use streaming for SSE (Server-Sent Events) responses
- **Batch processing**: No streaming needed

## Architecture

The streaming system consists of three main components:

1. **Stream Handler Interface** (`internal/stream/stream.go`): Defines the contract for handling streaming events
2. **Plugin State** (`internal/plugin/plugin.go`): Contains `Stream` flag and `StreamHandler` for passing to agents
3. **Agent Integration**: ChatAgent and SubAgent accept optional stream handlers

## Stream Handler Interface

The `stream.Handler` interface defines how to handle streaming events:

```go
type Handler interface {
    // OnContent is called when a new text chunk is received
    OnContent(ctx context.Context, content string) error
    
    // OnReasoning is called when reasoning/thinking content is received
    OnReasoning(ctx context.Context, content string) error
    
    // OnToolCall is called when a tool call is fully received
    OnToolCall(ctx context.Context, toolCall openai.ToolCall) error
    
    // OnComplete is called when streaming completes successfully
    OnComplete(ctx context.Context) error
    
    // OnError is called when an error occurs
    OnError(ctx context.Context, err error)
}
```

All methods receive a `context.Context` parameter to support cancellation. If the context is cancelled, handlers should return an error to abort the stream.

### Per-Tool Lifecycle Events (optional extension)

Handlers that need precise per-tool attribution (e.g. the ACP backend) can additionally implement `stream.ToolLifecycleHandler` (`internal/stream/lifecycle.go`). The agent detects it via a type assertion; plain `Handler` implementations keep working unchanged:

```go
type ToolLifecycleHandler interface {
    // OnToolStart is called after a tool call was resolved but before it is
    // executed. result reports whether the call will run (ToolStartExecute)
    // or was skipped (ToolStartUnknown / ToolStartDuplicate / ToolStartRateLimited).
    OnToolStart(ctx context.Context, toolCall openai.ToolCall, result ToolStartResult)

    // OnToolFinish is called when a tool call execution finished. output is
    // the raw tool result string as returned to the LLM.
    OnToolFinish(ctx context.Context, toolCall openai.ToolCall, output string, err error)
}
```

Lifecycle callbacks may be invoked **concurrently** from parallel tool execution goroutines; implementations must be safe for concurrent use. `OnToolStart` is emitted on every resolution path, including skipped calls (unknown tool, duplicate, rate limit), so every announced tool call receives a terminal event.

### Reasoning Content

Some models (e.g., `deepseek-reasoner`) support a "reasoning" or "thinking" mode. When enabled, the model emits reasoning tokens before the actual response. These are delivered via the `OnReasoning` callback.

In the TUI, reasoning content is displayed as a muted notice block with a 💭 emoji.

## Plugin State Integration

The `plugin.State` struct contains two fields for streaming:

```go
type State struct {
    // ... other fields ...
    Stream        bool           // if true, enable streaming for agent responses
    StreamHandler stream.Handler // handler for streaming responses
    // ... other fields ...
}
```

When `Stream` is true and `StreamHandler` is set, agents will automatically use streaming mode.

## Usage

### TUI Mode (Automatic)

The TUI automatically creates a stream handler and sets it in the state:

```go
// In internal/tui/model.go
if m.program != nil {
    handler := newTUIStreamHandler(m.program)
    m.state.Stream = true
    m.state.StreamHandler = handler
}
```

The TUI stream handler:
- Displays text content in real-time with a cursor indicator
- Accumulates reasoning/thinking content in a separate block with 💭 emoji
- Tool calls are logged by the tools themselves via `printer.ToolCall`, so the handler doesn't display them to avoid duplication

### Tool Agent Integration

The agent tool (`internal/tools/agent/agent.go`) checks the state and passes the handler:

```go
var response string
if t.state.Stream && t.state.StreamHandler != nil {
    response, err = sa.Ask(ctx, params.Message, t.state.StreamHandler)
} else {
    response, err = sa.Ask(ctx, params.Message)
}
```

### Chat Command Integration

Chat commands (`internal/plugins/chatcmd/agent/plugin.go`) also support streaming:

```go
if p.state.Stream && p.state.StreamHandler != nil {
    response, err = sa.Ask(ctx, request, p.state.StreamHandler)
} else {
    response, err = sa.Ask(ctx, request)
}
```

### Custom Stream Handler

For web servers or other integrations, implement the `stream.Handler` interface:

```go
type SSEStreamHandler struct {
    writer  http.ResponseWriter
    flusher http.Flusher
}

func (h *SSEStreamHandler) OnContent(ctx context.Context, content string) error {
    fmt.Fprintf(h.writer, "data: %s\n\n", jsonEncode(content))
    h.flusher.Flush()
    return nil
}

// ... implement other methods ...

// Use with agent
state.Stream = true
state.StreamHandler = &SSEStreamHandler{writer: w, flusher: flusher}
answer, err := agent.Ask(ctx, state, input)
```

## Context Cancellation

All handler methods receive a context parameter. If the context is cancelled (e.g., client disconnects), handlers should check `ctx.Err()` and return an error to abort the stream:

```go
func (h *MyHandler) OnContent(ctx context.Context, content string) error {
    if err := ctx.Err(); err != nil {
        return err // Abort streaming
    }
    // Process content...
    return nil
}
```

## Implementation Details

### Streaming Mode

When `StreamHandler` is provided in `AskLoopConfig`, the agent uses `CreateChatCompletionStream()` instead of `CreateChatCompletion()`. The streaming loop:

1. Receives chunks from the LLM
2. Accumulates text content and calls `OnContent()` for each chunk
3. Accumulates tool calls by index (tool calls arrive in chunks)
4. When a tool call is complete, calls `OnToolCall()`
5. After all chunks are received, executes tools and continues the loop
6. Calls `OnComplete()` when done or `OnError()` on failure

### Tool Calls in Streaming

Tool calls arrive incrementally in streaming mode. The implementation:
- Accumulates partial tool calls by their index
- Merges function name and arguments across chunks
- Calls `OnToolCall()` only when the tool call is fully received
- Tool execution happens after the stream completes

### Token Usage

Token usage is included in the last chunk when `StreamOptions.IncludeUsage` is set to `true`. The implementation automatically updates token usage statistics.

## Package Structure

```
internal/
├── stream/
│   ├── stream.go          # Handler interface definition
│   └── lifecycle.go       # ToolLifecycleHandler optional per-tool extension
├── agent/
│   ├── base.go            # AskLoop with streaming support
│   ├── stream.go          # Backward compatibility alias
│   ├── chat/agent.go      # ChatAgent.Ask with optional handler
│   └── subagent/agent.go  # SubAgent.Ask with optional handler
├── plugin/
│   └── plugin.go          # State with Stream and StreamHandler
├── tools/agent/
│   └── agent.go           # Tool agent with streaming support
├── plugins/chatcmd/agent/
│   └── plugin.go          # Chat commands with streaming support
└── tui/
    ├── stream.go          # TUI stream handler implementation
    ├── model.go           # TUI model with streaming integration
    └── adapter.go         # ChatAgent adapter for TUI
```

## Files

- `internal/stream/stream.go` — Handler interface definition
- `internal/agent/base.go` — askLoopStreaming() implementation
- `internal/agent/stream.go` — Backward compatibility alias
- `internal/agent/chat/agent.go` — ChatAgent.Ask() with optional handler
- `internal/agent/subagent/agent.go` — SubAgent.Ask() with optional handler
- `internal/plugin/plugin.go` — State with Stream and StreamHandler fields
- `internal/tools/agent/agent.go` — Tool agent with streaming support
- `internal/plugins/chatcmd/agent/plugin.go` — Chat commands with streaming support
- `internal/tui/stream.go` — TUI stream handler implementation
- `internal/tui/model.go` — TUI model with streaming integration

## Future Enhancements

Potential future improvements:
- SSE handler implementation for web server
- Progress indicators for long-running operations
- Token counting during streaming
- Streaming support for other tools and commands
