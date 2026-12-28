# Agent system

## Overview

The agent system in go-magnetar is built around a **single central Agent** that manages user interaction through REPL, and **specialized Subagents** that can be invoked to perform specific tasks.

Key components:

```
go-magnetar/
├── Agent (internal/agent/agent.go)
│   └── Main REPL agent handling user input
├── Agent Tools (internal/tools/agent/)
│   └── Specialized agents invoked via tool calls
├── Store (internal/agent/store.go)
│   └── Agent repository loaded from .md files
├── ExecGuard (internal/security/exec.go)
│   └── Pattern-based command security
├── Indexer (internal/agent/indexer/indexer.go)
│   └── Document indexing agent for RAG
└── Summarizer (internal/agent/summarizer/summarizer.go)
    └── Conversation history compression
```

## Types of Agents

### 1. Agent (`internal/agent/agent.go`)

- **Main REPL agent**
- Manages conversations, processes instructions, calls tools
- Uses system prompt with project context templates (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`)
- Supports: web search, RAG search, file operations, exec commands, history compression

### 2. Agent Tools (`internal/tools/agent/`)

- **Specialized agents** defined in `.md` files
- Have their own prompts and tool sets
- Invoked through:
  - `agent_<name>` tools (automatically when LLM determines a specialized agent is needed)
  - `/agent <name> [request]` (manual invocation)
- Support recursion (one agent can call another)

### 3. Indexer Agent (`internal/agent/indexer/indexer.go:15`)

- **Document indexing to RAG**
- Loads files, URLs, splits into chunks
- Saves embeddings to Chromem/Qdrant
- Used by `/index` command

### 4. Summarizer (`internal/agent/summarizer/summarizer.go`)

- **Conversation history compression**
- Two modes: `soft` (keeps recent messages) and `full` (summarizes everything)
- Invoked by `/compact` command and automatically by `Agent.CompactIfNeeded` when the token threshold is reached
- Constructed via `New(cfg, printer, clientFactory)` — uses the injected `Printer` for diagnostics and the shared `RequesterFactory` HTTP client (no per-summarizer transport)
- In `soft` mode the head/tail boundary is aligned so an assistant `tool_calls` message is never separated from its `tool` responses (no orphan tool messages in the LLM request)
- The summarization transcript includes tool calls (name + arguments) and multi-part text content
- Compaction replaces only the agent's working context (`Messages()`); the append-only archival log (`FullMessages()`) is never compacted — ACP persistence and `session/load` replay use the full log

## Agent Store

### Storage Location

Agents are stored in two directories:
- **User agents**: `~/.go-magnetar/agents/` — global agents
- **Project agents**: `{current_dir}/.go-magnetar/agents/` — project-specific agents (takes priority)

### File Format

Agents are stored as Markdown files with YAML frontmatter:

```markdown
---
name: security-analyzer
description: Analyzes GitHub repositories for security issues
profile: default
tools:
  - github_repo
  - github_issue
  - github_pr
disable: false
context: true
---
You are a security expert. Always use search tools first, then delegate to subagents.
```

The frontmatter block must start at the very beginning of the file (no content before the opening `---`). Line endings and encoding are normalized before parsing (`internal/agent/store.go`, `AddAgent`):

- CRLF (`\r\n`) and lone CR (`\r`) line endings are converted to LF (`\n`)
- A leading UTF-8 BOM is stripped

This means agent files authored on Windows (CRLF) or saved with a BOM are parsed correctly. Files with content before the frontmatter or without a frontmatter block are rejected with a `parse agent spec failed: invalid frontmatter` error.

**YAML Fields:**

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Unique agent name |
| `description` | string | Agent description |
| `profile` | string | Profile name for agent-specific configuration (optional) |
| `tools` | []string | List of available tools |
| `disable` | bool | Disable the agent |
| `hide.command` | bool | Hide agent from chat commands (still available as tool) |
| `hide.tool` | bool | Hide agent from tool registration (no `agent_<name>` tool created) |
| `context` | bool | Load project context |
| `temperature` | float64 | LLM temperature for response generation (overrides profile default) |

### Loading Process

1. `AgentStore` recursively scans `~/.go-magnetar/agents` and project-specific directories
2. Parses `.md` files: normalizes line endings (CRLF/CR → LF), strips UTF-8 BOM, then parses YAML frontmatter + content
3. Stores in `map[string]*plugin.Agent`
4. Accessible via `state.AgentStore.Get(agentName)`

## Creating Agents

### Step-by-Step Guide

1. **Create agent file** in `~/.go-magnetar/agents/` or `{project}/.go-magnetar/agents/`

2. **Define YAML frontmatter** with agent metadata

3. **Write agent prompt** in the content section

4. **Register tools** in the `tools` list (must match available tool names)

### Example Agent

```markdown
---
name: security-analyzer
description: Analyzes GitHub repositories for security vulnerabilities
profile: production
tools:
  - github_repo
  - github_issue
  - github_pull_request
  - web_search
disable: false
context: true
---
You are a security expert. Analyze repositories for vulnerabilities and security issues.

When analyzing a GitHub repository:
1. Use web_search to gather general information about security best practices
2. Use github_repo to fetch repository information
3. Use github_issue and github_pull_request to analyze security-related issues
4. Provide comprehensive security analysis with actionable recommendations
```

### Hidden Agents

Agents can be hidden from chat commands and/or tool registration. This is useful for internal processing agents that shouldn't be directly invoked by users or exposed as tools to other agents.

#### Hiding from Chat Commands (`hide.command`)

Agents can be hidden from chat commands while remaining available as tools for other agents:

```markdown
---
name: internal-processor
description: Internal data processing agent
tools:
  - file_read
  - system_grep
hide:
  command: true
---
You are an internal processing agent that analyzes data...
```

**Behavior with `hide.command: true`:**
- ❌ Not listed in `/agent` command output
- ❌ No dedicated `/agent-name` chat command registered
- ✅ Still available as `agent_internal_processor` tool for other agents
- ✅ Can be invoked programmatically via `AgentStore.Get()`

#### Hiding from Tool Registration (`hide.tool`)

Agents can be hidden from tool registration to prevent them from being exposed as `agent_<name>` tools to other agents. This is useful for flow-only agents that should only be invoked by the flow engine:

```markdown
---
name: flow-step-processor
description: Internal flow step processor
tools:
  - file_read
  - system_grep
hide:
  tool: true
---
You are an internal flow step processor...
```

**Behavior with `hide.tool: true`:**
- ❌ No `agent_flow_step_processor` tool registered
- ✅ Still listed in `/agent` command output (unless `hide.command: true`)
- ✅ Can be invoked by flow engine steps
- ✅ Can be invoked programmatically via `AgentStore.Get()`

#### Combining Both Hide Options

You can combine both options to create agents that are completely hidden from the user interface and tool system:

```markdown
---
name: internal-flow-agent
description: Internal flow-only agent
tools:
  - file_read
  - system_grep
hide:
  command: true
  tool: true
---
You are an internal flow-only agent...
```

**Behavior with both `hide.command: true` and `hide.tool: true`:**
- ❌ Not listed in `/agent` command output
- ❌ No dedicated `/agent-name` chat command registered
- ❌ No `agent_internal_flow_agent` tool registered
- ✅ Can be invoked by flow engine steps
- ✅ Can be invoked programmatically via `AgentStore.Get()`

This allows you to create specialized internal agents for specific tasks without cluttering the user interface or LLM context with tools that are meant only for flow execution.

### Profile Configuration

Agents can be configured with different profiles to customize their behavior. The `profile` field in the YAML frontmatter specifies which profile configuration to use:

```markdown
---
name: security-analyzer
description: Analyzes GitHub repositories for security vulnerabilities
profile: production
tools:
  - github_repo
  - github_issue
  - web_search
disable: false
---
```

Profile-specific settings are loaded from the configuration file under `profiles.{profile_name}.` section. This allows agents to use different LLM models, temperature settings, or other parameters based on the profile.

## Calling Agents

### Method 1: Through `agent_<name>` tools (automatic)

The LLM automatically invokes specialized agents when appropriate:

```
User: Can you analyze this GitHub repository for security issues?
Agent: [Uses agent_security_analyzer tool to delegate to security-analyzer agent]
```

**Mechanism:**
1. At startup, go-magnetar generates a dedicated tool for each available agent (e.g., `agent_security_analyzer`)
2. LLM sees these tools in the tool schema with agent descriptions
3. Calls the appropriate tool (e.g., `agent_security_analyzer(message="analyze security issues")`)
4. The agent uses its tools (`github_repo`, `github_issue`)
5. Returns result to main agent

### Method 2: Through `/agent` command (manual)

```bash
# Invoking agent manually
> /agent security-analyzer analyze this repo for vulnerabilities

# Agents can call other agents
> /agent code-reviewer review the changes in this PR
```

**Command code:**
```go
// internal/plugins/chatcmd/agent/plugin.go:56
agent, err := state.AgentStore.Get(agentName)
response, err = agent.Ask(request)
```

### Method 3: Recursive agent chains

**Call chain:**
```
User → security-analyzer → code-reviewer → unit-test-generator
```

Agents can call other agents through their tool calls (e.g., `agent_code_reviewer`).

### Method 4: Programmatic API

```go
// Get agent
agent, err := state.AgentStore.Get("security-analyzer")

// Check profile
profile := agent.Profile // "production"

// Get available tools
tools := agent.AvailableTools // ["github_repo", "github_issue"]

// Create deep copy
agentCopy := agent.Copy()
```

## Architecture Patterns

### 1. Strategy Pattern — Compression Modes

```go
// internal/agent/summarizer/summarizer.go:72
func (s *Summarizer) Compact(messages []openai.ChatCompletionMessage, mode ...string) {
    switch effectiveMode {
    case ModeCompact: return s.compactFull(messages)
    case ModeSoft:    return s.compactSoft(messages)
    }
}
```

### 2. Factory Pattern — Agent Creation

```go
// internal/agent/store.go:28
func (st *Store) Get(agentName string) (*plugin.Agent, error) {
    // ...
}
```

### 3. Adapter Pattern — AgentHandle

```go
// internal/plugin/plugin.go
type AgentHandle interface {
    Messages() []openai.ChatCompletionMessage     // working context (may be compacted)
    FullMessages() []openai.ChatCompletionMessage // archival full log (never compacted)
    SetMessages([]openai.ChatCompletionMessage)
    Config() *config.Config
    // ...
}
```

`Messages()` returns the working LLM context, which compaction may replace with a summary. `FullMessages()` returns the append-only archival log — `/session.save` and ACP persistence use it so the complete history survives compaction. Both return defensive copies.

### 4. Composite Pattern — Agent Hierarchy

```go
// internal/plugin/agent.go:14
type Agent struct {
    Name           string
    Description    string
    Prompt         string
    Profile        string
    AvailableTools []string
    Disable        bool
    HideCommand    bool
    HideTool       bool
    LoadContext    bool
    Temperature    *float64
}
```

### 5. Repository Pattern — AgentStore

```go
// internal/agent/store.go:28
type Store struct {
    dirs   []string
    agents map[string]*plugin.Agent
}

func (st *Store) Get(agentName string) (*plugin.Agent, error)
func (st *Store) List() []*plugin.Agent
func (st *Store) Filter(agents []string) (plugin.AgentStore, error)
```

## Best Practices

### Naming Conventions
- Use lowercase with hyphens: `security-analyzer`, `code-reviewer`
- Make names descriptive and specific
- Avoid generic names like `helper` or `assistant`

### Tool Selection
- Only include tools the agent actually needs
- Document which tools are essential vs optional
- Avoid tool overload — 3-5 tools is ideal

### Agent Chains
- Keep chains shallow (2-3 levels max)
- Document delegation logic in agent descriptions
- Use clear, descriptive agent names for chain steps

### Error Handling
- Agents should handle tool failures gracefully
- Provide fallback strategies when tools fail
- Log errors for debugging

## Examples

### Security Analyzer

```markdown
---
name: security-analyzer
description: Analyzes repositories for security vulnerabilities
profile: default
tools:
  - github_repo
  - github_issue
  - web_search
disable: false
---
You are a security expert. Analyze repositories for vulnerabilities and provide recommendations.
```

### Code Reviewer

```markdown
---
name: code-reviewer
description: Performs code reviews and suggests improvements
profile: default
tools:
  - github_file
  - github_pull_request
  - web_search
disable: false
---
You are a code review expert. Analyze code changes and suggest improvements for security, performance, and maintainability.
```

### Unit Test Generator

```markdown
---
name: unit-test-generator
description: Generates unit tests for code
profile: default
tools:
  - github_file
  - file_write
  - web_search
disable: false
---
You are a test generation expert. Create comprehensive unit tests for the provided code.
```

## Agent Architecture Diagram

```
┌─────────────────────────────────────────────────────────────┐
│                       Agent (REPL)                          │
│  - User input                                                │
│  - Tool dispatch (web_search, rag_search, file_write, ...) │
│  - LLM loop with tool calls                                  │
└───────────────────────┬─────────────────────────────────────┘
                        │
        ┌───────────────┼───────────────┐
        ▼               ▼               ▼
   ┌───────────┐  ┌───────────┐  ┌──────────────┐
   │  Agent    │  │ ExecGuard │  │   Summarizer │
   │  Tool     │  │ (security)│  │     (Compact)│
   └─────┬─────┘  └───────────┘  └──────────────┘
         │
         ▼
   ┌──────────────┐
   │  Agent Tools │
   └──────┬───────┘
          │
   ┌──────┴───────┐
   ▼              ▼
┌────────┐   ┌──────────┐
│ Tools  │   │ Agents  │
└────────┘   └──────────┘
```

## Summary

The agent system in go-magnetar provides a flexible, extensible architecture for specialized AI tasks. By combining:

1. **Centralized Agent** for general-purpose interaction
2. **Specialized Agents** for specific domains (invoked via tool calls)
3. **Automated delegation** via tool calls to agent tools (agent_<name>)
4. **Manual invocation** via `/agent` command

The system enables powerful, modular AI workflows while maintaining clean separation of concerns and reusability.
