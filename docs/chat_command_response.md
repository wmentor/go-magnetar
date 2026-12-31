# Chat Command Response Processing

## Overview

Chat commands in go-magnetar can return two types of output:

1. **Stdout** - User-visible output displayed in the terminal
2. **Content** - Content passed to the AI agent for further processing

## How It Works

### ChatCommandResponse Structure

```go
type ChatCommandResponse struct {
    Content  string                         // If not empty, passed to the LLM for processing
    Stdout   string                         // If not empty, printed to the user
    Exit     bool                           // Exit flag
    Clear    bool                           // Clear the terminal screen
    NoLog    bool                           // Don't save response to store
    Streamed bool                           // Response was already streamed via StreamHandler
    Raw      bool                           // If true, Stdout is rendered as raw text (no markdown)
    Language string                         // Programming language for syntax highlighting
    Messages []openai.ChatCompletionMessage // Pre-built messages to inject into agent history
}
```

**Note on Content vs Messages:** If both `Content` and `Messages` are set, the TUI displays a warning and `Messages` takes precedence (`Content` is ignored). Use `Messages` when you need to inject multiple messages (e.g., synthetic tool calls) rather than a single user message.

### Processing Flow

1. **Command Execution**: When a chat command is executed (e.g., `/skill skill-name`), it returns a `ChatCommandResponse`

2. **Stdout Handling**: If `Stdout` is not empty, it's displayed to the user in the terminal

3. **Content Handling**: If `Content` is not empty, it's automatically sent to the AI agent for processing

4. **Combined Output**: A command can return both `Stdout` and `Content`:
   - First, `Stdout` is displayed to the user
   - Then, `Content` is sent to the agent
   - The agent's response is displayed after

### Example: /skill Command

```go
// Build synthetic messages that simulate the LLM calling the skill tool
messages := []openai.ChatCompletionMessage{
    {Role: openai.ChatMessageRoleUser, Content: "Use skill instructions"},
    {
        Role: openai.ChatMessageRoleAssistant,
        ToolCalls: []openai.ToolCall{{
            ID:   "call_123",
            Type: openai.ToolTypeFunction,
            Function: openai.FunctionCall{
                Name:      "skill",
                Arguments: `{"name":"coding"}`,
            },
        }},
    },
    {
        Role:       openai.ChatMessageRoleTool,
        ToolCallID: "call_123",
        Name:       "skill",
        Content:    "Skill content here...",
    },
}

return &plugin.ChatCommandResponse{
    Stdout:   "Loaded skill: coding\n\n",  // User sees this
    Messages: messages,                     // Injected into conversation
}, nil
```

When you run `/skill coding`:
1. User sees: "Loaded skill: coding"
2. Three synthetic messages are injected into the conversation history
3. The LLM processes the skill content as if it had called the tool itself
4. The LLM's response is displayed

### Implementation Details

The TUI handles this in `internal/tui/model.go`:

```go
func (m *model) handleCommand(line string) tea.Cmd {
    return func() tea.Msg {
        resp, err := m.agent.HandleCommand(line, plugin.ChatCommands(), m.state)
        if err != nil {
            return sendResultMsg{err: err}
        }
        if resp != nil {
            return sendResultMsg{
                answer:   resp.Stdout,   // Displayed to user
                clear:    resp.Clear,
                content:  resp.Content,  // Sent to agent (if no Messages)
                messages: resp.Messages, // Pre-built messages (takes precedence)
            }
        }
        return sendResultMsg{}
    }
}
```

In the `Update` function:

```go
case sendResultMsg:
    // ... display answer if present ...
    
    // If there are pre-built messages, inject them
    if len(msg.messages) > 0 {
        m.busy = true
        m.busySince = time.Now()
        m.spin.Style = lipgloss.NewStyle().Foreground(colDotThinking)
        return m, m.startSendWithMessages(msg.messages)
    }
    
    // Otherwise, if there's content to send to the agent, do it now
    if msg.content != "" {
        m.busy = true
        m.busySince = time.Now()
        m.spin.Style = lipgloss.NewStyle().Foreground(colDotThinking)
        return m, m.startSend(msg.content)
    }
```

## Use Cases

### 1. Display Only (Stdout)

Commands that only display information:

```go
return &plugin.ChatCommandResponse{
    Stdout: "Help text here...",
}, nil
```

### 2. Agent Processing Only (Content)

Commands that prepare content for the agent:

```go
return &plugin.ChatCommandResponse{
    Content: "Process this data...",
}, nil
```

### 3. Combined (Stdout + Content)

Commands that inform the user and trigger agent action:

```go
return &plugin.ChatCommandResponse{
    Stdout:  "Loading configuration...",
    Content: configData,
}, nil
```

### 4. Pre-built Messages (Messages)

Commands that need to inject multiple messages into the conversation history, such as synthetic tool calls:

```go
messages := []openai.ChatCompletionMessage{
    {Role: openai.ChatMessageRoleUser, Content: "Use skill instructions"},
    {
        Role: openai.ChatMessageRoleAssistant,
        ToolCalls: []openai.ToolCall{{
            ID:   "call_123",
            Type: openai.ToolTypeFunction,
            Function: openai.FunctionCall{
                Name:      "skill",
                Arguments: `{"name":"coding"}`,
            },
        }},
    },
    {
        Role:       openai.ChatMessageRoleTool,
        ToolCallID: "call_123",
        Name:       "skill",
        Content:    "Skill content here...",
    },
}

return &plugin.ChatCommandResponse{
    Stdout:   "Loaded skill: coding",
    Messages: messages,
}, nil
```

**When to use Messages vs Content:**
- Use `Content` for simple cases where you want to send a single user message to the LLM
- Use `Messages` when you need to inject multiple messages (e.g., user + assistant tool call + tool result) to simulate a specific conversation pattern
- Messages are injected after history compaction runs, protecting them from being immediately compacted away

## Testing

Tests verify that:
- `sendResultMsg` can carry both `answer` and `content`
- `ChatCommandResponse` supports both `Stdout` and `Content`
- Content is properly passed to the agent when present

See `internal/tui/command_content_test.go` for examples.
