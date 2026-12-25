# go-magnetar

Multi-agent TUI: agents, knowledge base, MCP server, codecs and security

## Requirements

- Go 1.27.5
- API key for OpenAI-compatible LLM and embedding model
- Development tools: run `make setup/tools` to install all development tools (see [docs/dev_tools.md](./docs/dev_tools.md))

**Note:** Qdrant is **no longer required**. The default vector store is **Chromem** (built-in, in-memory with optional persistence). Qdrant is available as an optional external store for production deployments.

- All documentation, comments, and technical writing must be written in English only

### Vector Stores

go-magnetar supports two vector storage backends for RAG:

#### Chromem (default)

- **Built-in**: No external dependencies required
- **In-memory by default**: Store exists only during session (when `rag.chromem.data_dir` is empty)
- **Persistent mode**: Set `rag.chromem.data_dir` to persist vectors to disk
- **Use case**: Local development, testing, edge deployments
- **Configuration**: `rag.store.type: chromem` (default)

#### Qdrant (external)

- **External server**: Requires running Qdrant container
- **Full persistence**: Automatic disk persistence with advanced filtering
- **Use case**: Production, large-scale deployments
- **Configuration**: `rag.store.type: qdrant`

Switch between stores via config:
```yaml
rag:
  store:
    type: chromem  # or qdrant
```

See [docs/architecture.md](./docs/architecture.md) for vector store architecture details.

## Build

```bash
make setup/tools  # install all development tools (see docs/dev_tools.md)
make build        # binary -> bin/go-magnetar
make run/tidy     # synchronize go.mod / go.sum
make check/lint   # golangci-lint (falls back if not installed)
make clean        # remove bin/
```

## Configuration

See [docs/configuration.md](./docs/configuration.md) for complete configuration options.

### Profile parameters

When accessing profile-specific parameters in plugins, use the `ProfileParam*` helper methods. These automatically prepend the `profiles.{profile_name}.` prefix based on the currently selected profile.

Environment variables can be referenced in any string parameter using the `$env:VAR_NAME` syntax.

| Method | Type | Description |
|---|---|---|
| `ProfileParamString(key string) string` | string | Returns string value for the given key |
| `ProfileParamInt(key string) int` | int | Returns integer value for the given key |
| `ProfileParamFloat64(key string) float64` | float64 | Returns float64 value for the given key |
| `ProfileParamBool(key string) bool` | bool | Returns boolean value for the given key |

**Important:** In the `key` parameter, specify only the path portion after `profiles.{profile_name}.`. For example:
- To access `profiles.default.llm.api_key`, call `cfg.ProfileParamString("llm.api_key")`
- To access `profiles.default.llm.temperature`, call `cfg.ProfileParamFloat64("llm.temperature")`

The `profiles.{profile_name}.` prefix is automatically added based on the `profile` field in the configuration.

### Environment Variables

String parameters (including profile parameters) support the `$env:VAR_NAME` syntax to reference environment variables:

```go
apiKey := cfg.ProfileParamString("llm.api_key")  // Resolves $env:OPENAI_API_KEY from config
```

File contents can be substituted using the `$file:filename` syntax:

```go
apiKey := cfg.ProfileParamString("llm.api_key")  // Resolves $file:secrets/api_key.txt from config
```

Environment variables can be used in file paths:

```go
apiKey := cfg.ProfileParamString("llm.api_key")  // Resolves $file:$env:API_KEY_FILE from config
```

Example usage in a plugin:

```go
func (p *MyPlugin) Init(s plugin.State, hub plugin.Hub) error {
    cfg := s.Config()
    
    // Automatically resolves to profiles.default.llm.api_key (resolves $env:OPENAI_API_KEY)
    apiKey := cfg.ProfileParamString("llm.api_key")
    
    // Automatically resolves to profiles.default.llm.temperature
    temperature := cfg.ProfileParamFloat64("llm.temperature")
    
    // Automatically resolves to profiles.default.llm.context
    context := cfg.ProfileParamInt("llm.context")
    
    // Automatically resolves to profiles.default.llm.model
    model := cfg.ProfileParamString("llm.model")
    
    // ...
}
```

## CLI

Configuration files are automatically created in `~/.go-magnetar/` on first run with default plugin configurations.

Plugin configurations are disabled by default. To enable a plugin, set `enable: true` in its configuration file.

### `-p/--profile` — select configuration profile

```
go-magnetar -p <profile_name>
```

The `-p` flag overrides the profile specified in the configuration file. This allows switching between different configurations (e.g., `default`, `production`, `development`) without modifying the config file.

### `--skill` — apply skill at startup

```
go-magnetar --skill <skill_name>
go-magnetar --skill <skill_name> -f <input-file>
go-magnetar -p <profile> --skill <skill_name> -f <input-file>
```

Applies a skill immediately when starting the agent. Loads and activates the specified skill before processing input. Skills are loaded from:
- **User skills**: `~/.go-magnetar/skills/` — global skills
- **Project skills**: `{current_dir}/.go-magnetar/skills/` — project-specific skills (takes priority)

### `-f/--file` — non-interactive mode

```
go-magnetar -f <input-file>
```

Reads input from the specified file, sends it to the agent, prints the answer, and exits. This mode is useful for scripting and batch processing.

go-magnetar has a **single unified command** — `agent` — which provides an interactive REPL. The indexer functionality is now a chat command (`/index`).

### Environment Variables

Configuration values can reference environment variables using the `$env:VAR_NAME` syntax.
This is useful for sensitive data like API keys to keep them out of your config files.

```bash
export OPENAI_API_KEY="sk-..."
export EMBEDDING_API_KEY="sk-..."
```

```yaml
llm:
  api_key: $env:OPENAI_API_KEY
  base_url: https://api.openai.com/v1

rag:
  llm:
    api_key: $env:EMBEDDING_API_KEY
```

### File Content Substitution

You can also substitute file contents using the `$file:filename` syntax.
This is useful for loading secrets or large text blocks from external files.

```yaml
llm:
  api_key: $file:secrets/api_key.txt
  base_url: https://api.openai.com/v1
```

File contents are substituted at read time. If a file is not found, it will be replaced with an empty string.
Environment variables can be used in file paths to dynamically resolve filenames.

```yaml
llm:
  api_key: $file:$env:API_KEY_FILE
  base_url: https://api.openai.com/v1
```

## strings.Builder with fmt.Fprintf

When building strings with `strings.Builder` and `fmt.Fprintf`, pass a pointer to the builder:

```go
var sb strings.Builder
fmt.Fprintf(&sb, "Hello %s\n", name)
fmt.Fprintf(&sb, "Value: %d\n", value)
result := sb.String()
```

`fmt.Fprintf` accepts an `io.Writer`, and `*strings.Builder` implements this interface. Always use `&sb` (pointer), not `sb` (value).

**Incorrect:**
```go
sb.WriteString(fmt.Sprintf("Hello %s\n", name))  // Creates intermediate string
```

**Correct:**
```go
fmt.Fprintf(&sb, "Hello %s\n", name)  // Direct write, no intermediate allocation
```

## Chat Agent (Unified REPL)

The agent provides an interactive REPL with multi-turn conversation support and integrated document indexing.

```bash
./bin/go-magnetar -c my-config.yaml agent
# or via Makefile (uses configs/config.yaml):
make run
```

### Working with the agent

```
> What is go-magnetar?
go-magnetar is a RAG-based knowledge base tool...

> /index docs/guide.md or docs/report.odt
Indexed 15 chunks from docs/guide.md or docs/report.odt

> What commands does it support?
It supports the /index command and chat commands like /help, /exit...
```

Exit — `Ctrl+D` (EOF) or `/exit` command. Empty lines are ignored.

See [docs/chat_command.md](./docs/chat_command.md) for complete documentation on chat commands.

Commands are dispatched in `handleCommand` (`internal/agent/chat/agent.go`) by iterating over `plugin.ChatCommands()`. Input is split into `name` + `args` on the first space; matching is case-insensitive against `Name` and `Aliases`. Commands are never added to the message history.

### Command history

The chat agent maintains command history in `~/.go-magnetar-history.json`. Use **↑/↓** arrows to navigate through previous commands. History is persisted across sessions and limited to 200 entries.

### Indexing via chat

The `/index` command replaces the separate indexer CLI subcommand:

| Command | Aliases | Description |
|---|---|---|
| `/index <path|url> [-m <message>]` | `/i` | Index file or URL into RAG knowledge base (auto-detects URL vs file) |

The command auto-detects whether the argument is a file path or URL based on protocol prefix. Supports `-m <message>` to prepend context to each chunk.

### Fetching from URLs

The `/fetch` command retrieves and displays content from URLs:

| Command | Aliases | Description |
|---|---|---|
| `/fetch <url> [file]` | `/f` | Fetch content from URL, display or save to file |

The command cleans HTML content and converts it to Markdown. If a filename is provided, the content is saved to that file; otherwise, it's displayed in the terminal (using `less` if available).

Example:
```bash
> /fetch https://example.com/article
> /fetch https://example.com/article output.md
```

### Testing

go-magnetar uses the **[Bubble Tea](https://github.com/charmbracelet/bubbletea)** framework for its interactive REPL, which requires a real terminal interface with keyboard input. Therefore, **you cannot test go-magnetar by piping data to stdin**.

The Bubble Tea program uses `tea.WithOutput(os.Stderr)` and expects interactive key presses to collect user input via `readInput()` function. Attempting to pipe or redirect input (e.g., `echo "test" | go-magnetar agent`) will not work because Bubble Tea takes control of stdin for keyboard events.

To test go-magnetar, run it interactively:

```bash
./bin/go-magnetar -c my-config.yaml agent
> /help
> What is go-magnetar?
```

### Non-interactive mode

For scripting and batch processing, use the `-f`/`--file` flag:

```bash
go-magnetar -f <input-file>
```

### Loading saved sessions

Use the `--session` flag to load a previously saved conversation session:

```bash
go-magnetar --session <session-file.json>
```

The session file contains the full conversation history in JSON format. This is useful for resuming interrupted conversations or restoring previous contexts.

This mode reads input from the specified file, sends it to the agent, prints the answer, and exits.

> **Note:** In `-f/--file` mode, text preprocessors are applied but chat commands (e.g., `/readonly`, `/fetch`, `/index`) are not available. See [docs/preprocessor.md](./docs/preprocessor.md) for a complete reference on available placeholders.

### Search strategy

The agent calls the unified `search` tool, which executes `web_search` and `rag_search` in parallel and merges the results. When the `search` tool returns relevant results, the answer is formed exclusively based on those results. If the `search` tool provides no relevant results, the agent explicitly states this.

### Search tool call limit

To prevent infinite loops, each user request is limited to a maximum number of search-related tool calls. The unified `search` tool counts as 1 search call (not 2 separate calls). By default, the limit is 10 calls per request. When the limit is exceeded, an error message is sent to the LLM and no more search tools are invoked for that request.

### Chat agent tools

See [docs/agent_tools.md](./docs/agent_tools.md) for a complete list of available tools, search strategy, and search tool call limits.

## Flow Engine

Flow engine enables multi-step agent workflows defined in YAML files (`.go-magnetar/flows/*.yml`). Each flow consists of tasks that transition through states, with agents processing each step.

### Human-in-the-Loop

Transitions can require human approval by setting `human_check: true`. The agent executes first, then the engine pauses and prompts the user via `printer.Ask()` to review the agent's work. Accepted responses: `yes`, `y`, `ok`, `approve` (case-insensitive).

**Default behavior**: Any other response returns `ErrApprovalRejected` and stops the flow.

**Graceful rejection**: Use `reject_state` to specify an alternative state when approval is rejected. The user's response is saved to task context and the flow continues:

```yaml
transitions:
  - task_type: "dev-workflow"
    state: "implemented"
    agent: reviewer
    human_check: true  # Review agent runs first, then human approves
    reject_state: "rejected"  # Transition to "rejected" state if approval fails
    prompt: |
      Review: {{task.context}}
  
  - task_type: "dev-workflow"
    state: "rejected"
    agent: mediator
    prompt: |
      User rejected the review. Feedback:
      {{task.context}}
      
      Decide next steps based on user feedback.
```

When `reject_state` is set:
- User is informed that their response will be saved as feedback
- Task state changes to the specified value (e.g., "rejected")
- User's response text is added to task context with source "approval_rejected"
- Flow continues by finding a transition for the new state

**Transition counter behavior**: When approval is rejected, the transition counter for the original state is rolled back (not incremented). The target state's counter (the state the agent tried to transition to via `task_state`) is never incremented because the flow never reaches it. This ensures rejected transitions don't count against the stuck detection limit.

See [docs/flow.md](./docs/flow.md) for complete human-in-the-loop documentation.

### Data Passing Between Steps

**CRITICAL**: Understanding how data flows between steps is essential for writing correct flow prompts.

The flow engine automatically saves the **agent's text response** to `task.Context`:

```go
// In internal/flow/engine.go, executeTask():
response, err := agent.Ask(ctx, prompt)
task.Context = append(task.Context, ContextEntry{
    Source: transition.Agent,
    Data:   response,  // Agent's text response is saved here
})
```

The `task_results` tool reads the **last** `ContextEntry` from each completed task:

```go
// In internal/tools/flow/task_results.go:
lastEntry := task.Context[len(task.Context)-1]
sb.WriteString(lastEntry.Data)
```

**Therefore: the agent's text response is the ONLY channel for passing data to subsequent steps.**

### Writing Flow Step Prompts

When writing prompts for flow steps that produce output for aggregation:

**CORRECT pattern:**
```yaml
prompt: |
  Analyze the code and find bugs.
  
  Steps:
  1. Read files and analyze for issues.
  2. Return ALL findings as your text response in structured format.
  3. Call task_state with state="completed" (no context parameter needed).
  
  IMPORTANT: Your text response is automatically saved and will be read
  by the aggregation step. Include ALL findings in your response.
```

**INCORRECT pattern (DO NOT USE):**
```yaml
prompt: |
  Analyze the code and find bugs.
  
  Steps:
  1. Read files and analyze for issues.
  2. Call task_state with state="completed" and context="bug reports here".
  3. Return EMPTY response.
  
  # WRONG: task_state context is NOT read by task_results!
  # The agent's text response is what gets passed to the next step.
```

### task_state vs task_results

| Tool | Purpose | Data Flow |
|---|---|---|
| `task_state` | Change task state (e.g., "new" → "completed") | The `context` parameter is saved to `task.Context`, but `task_results` reads the **last** entry, which is the agent's text response |
| `task_results` | Collect results from completed tasks | Reads the **last** `ContextEntry` from each task, which is the agent's text response |

**Key insight**: Even though `task_state` can save data via the `context` parameter, this data is **NOT** what `task_results` reads. The agent's text response is always the last entry and is what gets aggregated.

### Example: Scan Flow

See `.go-magnetar/flows/scan-flow.yml` for a working example:

1. **Stage 1 (Decomposition)**: Explorer agent creates sub-tasks for each package
2. **Stage 2 (Analysis)**: Flow-code-scan agent analyzes each package and returns findings as text response
3. **Stage 3 (Aggregation)**: Flow-code-scan-result agent uses `task_results` to collect all findings and generate a report

The scan-flow demonstrates the correct pattern: agents return findings in their text response, which is automatically saved and collected by `task_results`.

### Flow Progress Display

During flow execution, the TUI spinner displays task progress in the format `agent_name (done/total)`:

```
⠋ agent_name (3/7) · 12s   esc interrupt
```

- **done**: Number of tasks in terminal states (completed, aborted, stuck)
- **total**: Total number of tasks in the flow
- Progress is automatically calculated and updated as tasks complete
- The progress indicator is only shown during flow execution; in non-flow contexts, the display remains unchanged

The flow engine calls `printer.SetFlowProgress(done, total)` to report progress in the following scenarios:
- **Before agent execution**: In `executeTask()` before the agent starts processing
- **Task creation**: In `CreateTask()` when new tasks are dynamically added (immediately updates the total count)
- **State changes**: In `ChangeState()` when task states change (immediately updates the done count)
- **Flow completion**: Reset to `(0, 0)` via `defer` in `Engine.Run()` when the flow completes

This ensures the spinner always reflects the current state of the flow, even when tasks are dynamically created or states change during agent execution.

### Flow Composition

A single flow can orchestrate hierarchical workflows via multiple task types with priority ordering. The `go-dev-epic` flow demonstrates this pattern: it explores the epic once, decomposes it into feature sub-tasks, and inlines the `go-dev-feature` pipeline under the `epic-feature` task type (no per-feature exploration, no `flow_go_dev_feature` invocation):

```yaml
name: go-dev-epic
description: "Epic development workflow: explore → decompose into features → implement/review/document each feature (no per-feature exploration)"

task_types:
  - go-dev-epic      # Priority 0: epic-level tasks
  - epic-feature     # Priority 1: feature sub-tasks

transitions:
  # Epic exploration and decomposition (priority 0)
  - task_type: "go-dev-epic"
    state: "new"
    agent: explorer
    human_check: true
    reject_state: "new"
    prompt: |
      Explore the epic: {{task.description}}
      Summarize findings in your text response (saved to task context).
      Set task state to "explored" using task_state tool.

  - task_type: "go-dev-epic"
    state: "explored"
    agent: explorer
    human_check: true
    reject_state: "decomposition_rejected"
    prompt: |
      Decompose the epic into feature tasks.
      Exploration findings: {{task.context}}
      For each feature, use task_create with:
        - task_type: "epic-feature"
        - state: "explored" (skips per-feature exploration — analysis done at epic level)
        - description: fully self-contained; embed ALL exploration findings
          (sub-tasks start with an EMPTY context — task_create has no context param)
      Then set this task state to "decomposed".

  # decomposition_rejected → explorer adjusts plan from {{task.context}} feedback,
  # returns to "explored"; decomposed → explorer marks "completed".

  # Feature execution (priority 1): inlined go-dev-feature pipeline starting at "explored"
  - task_type: "epic-feature"
    state: "explored"
    agent: gocoder
    max_transitions: 6
    prompt: |
      Implement the feature using the exploration findings embedded in the task description.
      Task: {{task.description}}
      Context: {{task.context}}
      When done, set task state to "implemented" using task_state tool.

  # implemented → review(6) → reviewed | needs_work
  # needs_work → gocoder(5) → implemented
  # reviewed → docs-writer → documented
  # documented → review(4, human_check, reject_state "explored")
  #              → completed | needs_doc_review | needs_code_fix
  # needs_doc_review → docs-writer(3) → documented
  # needs_code_fix → gocoder(3) → documented
```

**Key patterns:**
- **Task type priority**: `task_types` ensures epic tasks (priority 0) complete before feature tasks (priority 1)
- **Inlined pipeline**: `epic-feature` transitions mirror the `go-dev-feature` pipeline starting at `"explored"` — no child-flow tool invocation, so gocoder does not need `flow_go_dev_feature` in its frontmatter
- **Skip redundant exploration**: Sub-tasks are created directly with `state: "explored"` since analysis is done at epic level
- **Description as data carrier**: `task_create` has no `context` parameter and sub-task context starts empty, so all exploration findings must be embedded in each sub-task description
- **Graceful rejection**: `reject_state` handles human feedback and allows retry (`decomposition_rejected` at epic level; final feature review rejects straight back to `"explored"` → gocoder)

Invoking child flows via `flow_<name>` tools remains a valid alternative composition pattern, but the calling agent needs the flow tool in its frontmatter and the child flow always starts at state `"new"` (re-running exploration).

See [docs/flow.md](./docs/flow.md) for complete flow composition documentation.

### Flow-Only Agents

Agents used exclusively as flow steps can suppress their `agent_<name>` tool registration to reduce LLM context clutter. Set `hide.tool: true` in the agent's YAML frontmatter:

```yaml
---
name: flow-scanner
description: Scans targets for vulnerabilities
hide:
  tool: true
---
```

Combine with `hide.command: true` to completely hide an agent from both the chat interface and the tool system. See [docs/agent_system.md](./docs/agent_system.md) for details.

### Hiding Flows

Flows can be hidden from the LLM tool registry and/or the chat command listing using the `hide` section in the flow YAML:

```yaml
name: internal-workflow
description: Internal workflow not exposed to LLM

hide:
  tool: true     # Don't register as flow_<name> tool
  command: true  # Don't show in /flow listing
```

**Behavior:**
- `hide.tool: true` — The flow is not registered as a `flow_<name>` tool, so the LLM cannot invoke it directly
- `hide.command: true` — The flow is not shown in the `/flow` command listing, but can still be executed via `/flow <name>` if the user knows the name
- Both parameters default to `false` if not specified
- Hidden flows can still be executed programmatically via `FlowStore.Exec()`

This is useful for:
- Internal workflows that should only be triggered by other flows
- Experimental flows not yet ready for general use
- Reducing LLM context by hiding rarely-used flows

## Tool Architecture

**IMPORTANT**: Tools must be added using the plugin registration pattern described below. Direct modifications to core agent code are not acceptable.

### Overview

The tool system in go-magnetar follows a two-layer architecture:

1. **Tool package** (`internal/tools/<name>/`) — contains the tool logic and implementation
2. **Plugin package** (`internal/plugins/<name>/`) — registers tools with the agent

### Adding a New Tool

To add a new tool to go-magnetar, you must create two packages:

#### 1. Tool Package (`internal/tools/<toolname>`)

Tool packages are organized based on the tool name:

- **Simple tool names** (e.g., `cve`, `web_search`): `internal/tools/<toolname>/`
- **Compound tool names** (e.g., `file_read`): `internal/tools/file/read/`

Create a new directory with the appropriate structure:

- `<tool_name>.go` — Single tool implementation with `Fetch*` method for this tool
- `<tool_name>_test.go` — Unit tests for this tool
- `types.go` — Shared parameter structs and response types (optional, if multiple tools share types)

**IMPORTANT**: Each tool must be in its own file named `<tool_name>.go`. For example:
- `cve.go` — Contains `FetchVulnerability` method for `cve` tool (package: `cve`)
- `github_repo.go` — Contains `FetchRepository` method for `github_repo` tool (package: `github_repo`)
- `read.go` — Contains `Exec` method for `file_read` tool (package: `read`)

This separation ensures:
- Clear organization and discoverability of tools
- Independent testing for each tool
- Easier code maintenance and reviews
- Follows Go conventions for single-responsibility files

**Requirements for tool packages:**

- Must define a `Params` struct with JSON tags for OpenAI-compatible schema
  - **IMPORTANT**: Use `jsonschema_description` tag for parameter descriptions to provide clear guidance to the LLM
  - Example: `ID string \`json:"id" jsonschema_description:"Vulnerability identifier with any valid OSV database prefix (e.g., CVE-, GO-, etc.)"\``
- Must implement a `Fetch*` method that takes `context.Context` and `*Params` and returns `(any, error)`
- Must return a `tools.Response` struct with `Status` and `Result` fields
- Must use `printer.ToolCall` for logging tool invocations
- **IMPORTANT**: Each tool receives a `printer.Printer` interface via `NewTool(cfg, p printer.Printer, clientFactory)`. **Never use global functions** from the `printer` package (e.g., `printer.ToolCall()`). Always use the injected `Printer` interface instance to ensure proper testability and dependency injection.
- Must use `errors.Wrap` or `fmt.Errorf` with context for error handling
- Must use `*strings.Builder` with `fmt.Fprintf` for efficient string building
- **HTTP client usage**: Never create `http.Client` directly. Always use `requester.ClientFactory` from `plugin.State.RequesterFactory`:
  - Get client: `client := s.RequesterFactory.Get()`
  - Use client: `resp, err := client.Do(request)`
  - Return client: `defer s.RequesterFactory.Put(client)`

**Example tool implementation (`internal/tools/cve/fetch.go`):**

```go
package cve

import (
    "context"
    "errors"
    "fmt"
    "io"
    "net/http"
    "strings"
    "time"

    "github.com/wmentor/go-magnetar/internal/config"
    "github.com/wmentor/go-magnetar/internal/http/requester"
    "github.com/wmentor/go-magnetar/internal/printer"
    "github.com/wmentor/go-magnetar/internal/tools"
)

const cveDefaultTimeout = 30 * time.Second

type Tool struct {
    cfg           *config.Config
    printer       printer.Printer
    clientFactory requester.ClientFactory
}

func NewTool(cfg *config.Config, p printer.Printer, clientFactory requester.ClientFactory) *Tool {
    return &Tool{
        cfg:           cfg,
        printer:       p,
        clientFactory: clientFactory,
    }
}

type Params struct {
    ID string `json:"id" jsonschema_description:"Vulnerability identifier with any valid OSV database prefix (e.g., CVE-, GO-, etc.)"`
}

func (t *Tool) Name() string {
    return "cve"
}

func (t *Tool) Description() string {
    return "Lookup vulnerability information from OSV database using any valid OSV database identifier (CVE-, " +
        "GO-, GHSA-, OSV-, GSD-, ALPINE-, and many more)"
}

func (t *Tool) FetchVulnerability(ctx context.Context, params *Params) (any, error) {
    ctx, cancel := context.WithTimeout(ctx, cveDefaultTimeout)
    defer cancel()

    if params == nil {
        return nil, errors.New("invalid params")
    }

    t.printer.ToolCall(printer.IconSearch, "cve", "id", params.ID)

    parsedID, err := parseCVEID(params.ID)
    if err != nil {
        return nil, fmt.Errorf("cve: failed to parse identifier: %w", err)
    }

    apiURL := fmt.Sprintf("https://api.osv.dev/v1/vulns/%s", parsedID)

    client := t.clientFactory.Get()
    defer t.clientFactory.Put(client)

    request, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, http.NoBody)
    if err != nil {
        return nil, fmt.Errorf("cve: create http request error: %w", err)
    }

    resp, err := client.Do(request)
    if err != nil {
        return nil, fmt.Errorf("cve: failed to fetch vulnerability %s: %w", parsedID, err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        body, _ := io.ReadAll(resp.Body)
        return nil, fmt.Errorf("cve: vulnerability %s returned status %d: %s", parsedID, resp.StatusCode, string(body))
    }

    body, err := io.ReadAll(resp.Body)
    if err != nil {
        return nil, fmt.Errorf("cve: failed to read response body: %w", err)
    }

    var vulnData Vulnerability
    if err := json.Unmarshal(body, &vulnData); err != nil {
        return nil, fmt.Errorf("cve: failed to parse response: %w", err)
    }

    return &tools.Response{
        Status: tools.StatusOK,
        Result: formatVulnerabilityMarkdown(&vulnData),
    }, nil
}

func formatVulnerabilityMarkdown(vuln *Vulnerability) string {
    if vuln == nil {
        return ""
    }

    var sb strings.Builder
    fmt.Fprintf(&sb, "# %s\n\n", vuln.ID)
    // ... format other fields
    return sb.String()
}
```

#### 2. Plugin Package (`internal/plugins/<toolname>`)

Create a new directory `internal/plugins/<toolname>` with `plugin.go`:

**IMPORTANT**: Use `s.ToolStore.Register()` in the plugin's `Init()` method to register tools. This is the **only** way to add tools to go-magnetar.

```go
package cveplugin

import (
    "github.com/wmentor/go-magnetar/internal/plugin"
    "github.com/wmentor/go-magnetar/internal/tools/cve"
)

func init() {
    plugin.Register("cve", &Plugin{})
}

type Plugin struct {
    state *plugin.State
    tool  *cve.Tool
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
    p.state = s
    // Pass Printer and RequesterFactory to the tool for proper dependency injection
    // Printer is used for logging tool calls and other messages
    // RequesterFactory is used for HTTP client management
    p.tool = cve.NewTool(s.Config, s.Printer, s.RequesterFactory)
    s.ToolStore.Register(p.tool.Name(), p.tool.Description(), p.tool.FetchVulnerability)
    return nil
}
```

**IMPORTANT**: Use `s.ToolStore.Register()` with the following parameters:
- `name` — Tool name (returned by `Name()` method)
- `description` — Tool description (returned by `Description()` method)
- `execFunc` — The `Fetch*` method that executes the tool (e.g., `FetchVulnerability`)

**HTTP Client Management**: When the tool needs to perform HTTP requests:
1. Get client: `client := t.clientFactory.Get()`
2. Use client: `resp, err := client.Do(request)`
3. Return client: `defer t.clientFactory.Put(client)`

**Example file structure (`internal/tools/cve/`):**
```
internal/tools/cve/
  fetch.go                # Contains FetchVulnerability method
  parse_cveid.go          # Helper functions
  types.go                # Vulnerability types (optional)
  fetch_test.go           # Unit tests
  parse_cveid_test.go     # Helper function tests
internal/plugins/cve/
  plugin.go               # Registers the tool
```

**Example file structure (`internal/tools/file/read/`):**
```
internal/tools/file/read/
  read.go                 # Contains Exec method
  read_test.go            # Unit tests
internal/plugins/file/
  plugin.go               # Registers the file_read tool via tools.Store.Register
```

### Tool Naming Conventions

- Tool name: lowercase, underscore-separated (e.g., `file_read`, `web_search`, `cve`)
- **Plugin package naming**: For compound tools (e.g., `file_read`), the plugin is named after the **first segment** (`fileplugin`), not the full tool name. This plugin registers **all** tools starting with that segment.
- Tool struct: `Tool` (in tool package)
- Plugin struct: `Plugin`
- File names: `<tool_name>.go` for implementation, `<tool_name>_test.go` for tests

### Testing

- All tests must start with `t.Parallel()`
- All helper functions must be marked with `t.Helper()`
- Test files must be named `<tool_name>_test.go`
- Each tool's tests must be in the same package as the tool implementation
- **Table-driven tests are mandatory** for all test cases. Use the following pattern:

```go
func TestExample(t *testing.T) {
    t.Parallel()

    tests := []struct {
        name    string
        input   string
        want    string
        wantErr bool
    }{
        {
            name:    "valid input",
            input:   "valid-value",
            want:    "expected-output",
            wantErr: false,
        },
        {
            name:    "invalid input",
            input:   "",
            want:    "",
            wantErr: true,
        },
        // Add more test cases...
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            t.Helper()
            // Test logic here
        })
    }
}
```

- Run tests with `make test`

### Parameter Descriptions

**IMPORTANT**: Each parameter in the `Params` struct must have a `jsonschema_description` tag that clearly describes what the parameter does and any constraints.

**Example:**
```go
type Params struct {
    ID string `json:"id" jsonschema_description:"Vulnerability identifier with any valid OSV database prefix (e.g., CVE-, GO-, etc.)"`
    Repo string `json:"repo" jsonschema_description:"GitHub repository URL (e.g., 'https://github.com/owner/repo' or 'owner/repo')"`
    Query string `json:"query" jsonschema_description:"Search query for the knowledge base"`
}
```

The `jsonschema_description` is used by OpenAI's tool calling API to provide context to the LLM about what each parameter does.

### HTTP Client Usage

**IMPORTANT**: When your tool needs to make HTTP requests, you must use the `requester.ClientFactory` pattern:

```go
// Get client from factory
client := t.clientFactory.Get()
defer t.clientFactory.Put(client)

// Use the client for HTTP requests
request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
if err != nil {
    return nil, fmt.Errorf("request creation error: %w", err)
}

resp, err := client.Do(request)
if err != nil {
    return nil, fmt.Errorf("HTTP request error: %w", err)
}
defer resp.Body.Close()
```

This pattern ensures proper client pooling and resource management.

### Error Handling

**IMPORTANT**: Tools must use proper error handling with context wrapping using `fmt.Errorf` with `%w` verb. **DO NOT** use `t.printer.Error()` with error values and return `tools.Response` with error strings — this is an anti-pattern inherited from the old `generic` tools.

**CORRECT pattern (using error wrapping):**
```go
func (t *Tool) Exec(ctx context.Context, params *Params) (any, error) {
    if params == nil {
        return nil, errors.New("invalid params")
    }

    t.printer.ToolCall(printer.IconTool, "my_tool", "param", params.Value)

    result, err := doSomething(params.Value)
    if err != nil {
        t.printer.Error("my_tool: failed to do something", "param", params.Value, "err", err)
        return nil, fmt.Errorf("my_tool: failed to do something: %w", err)
    }

    return &tools.Response{
        Status: tools.StatusOK,
        Result: result,
    }, nil
}
```

**INCORRECT pattern (DO NOT USE):**
```go
// WRONG: Using t.printer.Error with returned tools.Response for errors
func Exec() {
    if err != nil {
        t.printer.Error("my_tool: failed", "err", err)
        return &tools.Response{
            Status: tools.StatusOK,
            Result: fmt.Sprintf("error: %v", err),
        }, nil  // This is wrong!
    }
}
```

**Why this matters:**
- Error wrapping with `%w` preserves the error chain for debugging
- The tool store automatically converts errors to the correct response format
- Consistent error handling across all tools
- Proper error propagation through the call stack

### Printer Usage

**IMPORTANT**: Each tool receives a `printer.Printer` interface instance via the `NewTool()` constructor. **Never use global functions** from the `printer` package (e.g., `printer.ToolCall()`, `printer.Info()`, `printer.Error()`).

**Correct pattern:**
```go
type Tool struct {
    cfg     *config.Config
    printer printer.Printer
}

func (t *Tool) FetchSomething(ctx context.Context, params *Params) (any, error) {
    t.printer.ToolCall(printer.IconSearch, "my_tool", "param", params.Value)
    t.printer.Info("Processing request")
    t.printer.Error("An error occurred")
    // ...
}
```

**Incorrect pattern (DO NOT USE):**
```go
// WRONG: Using global function instead of interface
func FetchSomething() {
    printer.ToolCall(printer.IconSearch, "my_tool", "param", value)
    // ...
}
```

Using the `Printer` interface ensures:
- Proper dependency injection for testability
- Correct behavior in concurrent scenarios
- Consistent logging across all tools
- Ability to mock printer in unit tests

### Documentation

Each tool must have corresponding documentation in `docs/`:
- `tool_<toolname>.md` — Detailed tool documentation
- Update `docs/agent_tools.md` to include the new tool
- Update this section (`AGENTS.md`) with the new tool architecture

See [docs/agent_tools.md](./docs/agent_tools.md) for a complete list of available tools and their documentation.

## Security restrictions

See [docs/security.md](./docs/security.md) for complete security information.

## Indexer (via `/index` command)

The indexer reads `.md`, `.txt`, `.csv`, `.tsv`, `.docx`, `.pdf`, `.odt`, `.pptx`, `.xlsx`, and `.html` files or web pages (by URL), splits content into overlapping chunks respecting paragraph and Markdown heading boundaries, computes embedding vectors and stores them in Chromem (default) or Qdrant. Each chunk is identified by a deterministic UUID v5 derived from its content — re-indexing the same file does not create duplicates.

See [docs/file_codecs.md](./docs/file_codecs.md) for a complete list of supported file formats and codec implementation details.

**Note:** If you need to read a file directly in your code, use the `internal/codec` package instead of format-specific packages.

### Index a single file

```bash
./bin/go-magnetar -c my-config.yaml agent
> /index path/to/document.md
> /index path/to/document.docx
> /index path/to/document.pdf
```

### Index a URL

```bash
./bin/go-magnetar -c my-config.yaml agent
> /index https://example.com/article

# From Confluence URL (standard or short link)
> /index https://your-domain.atlassian.net/wiki/spaces/SPACE/pages/123456

# From JIRA issue URL
> /index https://jira.example.com/browse/PROJECT-123

# From GitHub issue URL
> /index https://github.com/wmentor/go-magnetar/issues/7

# From GitHub milestone URL
> /index https://github.com/golang/go/milestone/278
```

### Prepend message to chunks

```bash
./bin/go-magnetar -c my-config.yaml agent
> /index path/to/document.md -m "Custom context or metadata"
```

The `-m` option prepends the specified message to each chunk for improved search quality.

### Indexing multiple files via `/idxtab`

The `/idxtab` command indexes multiple documents from a JSON lines file:

```bash
./bin/go-magnetar -c my-config.yaml agent
> /idxtab configs/cmd_idxtab.txt
```

Each line should have format: `{"source":"path|url","message":"text"}`

**Example file** (`configs/cmd_idxtab.txt`):

```json
{"source":"docs/guide.md","message":"API docs"}
{"source":"https://example.com/article","message":""}
{"source":"docs/api.md","message":"API reference"}
{"source":"https://your-domain.atlassian.net/wiki/spaces/SPACE/pages/123456","message":""}
{"source":"https://jira.example.com/browse/PROJECT-123","message":""}
```

The command processes entries sequentially, auto-detects URLs vs file paths, and supports prepending context via the `message` field. Errors for individual entries don't stop processing — they are logged and skipped.

### Duplicate handling

Each chunk's ID is UUID v5 derived from its text (`uuid.NewSHA1`). Repeated calls to `rag_save` with the same content perform `Upsert` to the same ID — the existing point is overwritten, not duplicated.

## Architecture

See [docs/architecture.md](./architecture.md) for complete architecture documentation.

## MCP Client

go-magnetar can connect to external MCP (Model Context Protocol) servers and expose their tools to the chat agent. This allows extending go-magnetar with third-party capabilities without writing Go code.

### Package Structure

The MCP client implementation is organized into three packages:

| Package | Responsibility |
|---|---|
| `internal/mcp/` | Core types (`Config`, `RemoteTool`), `Client` (single connection wrapper), `Manager` (manages multiple connections) |
| `internal/mcp/storage/` | Loads and validates YAML configs from `<config_dir>/mcp/*.yml` |
| `internal/plugins/mcpclient/` | Plugin that connects to servers and registers tools via `ToolStore.RegisterWithSchema` |

**Storage initialization**: The MCP storage is created and loaded in `internal/cmd/cmd.go`, then passed to plugins via `plugin.State.MCPStorage`. This separation allows the storage to be initialized once at startup and shared across the application.

**Plugin interfaces**: The `plugin` package defines two types to avoid circular dependencies:
- `plugin.MCP` — mirrors `mcp.Config` with fields: `Name`, `Enable`, `Type`, `URL`, `Command`, `Env`
- `plugin.MCPStorage` — interface with `Load(mcpDir string) error` and `Enabled() []MCP` methods

The `internal/mcp/storage.Storage` type implements `plugin.MCPStorage`, converting internal `mcp.Config` to `plugin.MCP` when returning enabled configs.

### Configuration

MCP servers are configured via individual YAML files in `<config_dir>/mcp/` (typically `~/.go-magnetar/mcp/`). Each file describes a single server:

```yaml
mcp:
  name: myMCP          # unique identifier, used as tool-name prefix
  enable: true         # set to false to skip this server
  type: stdio          # "stdio" or "http"
  command: ["node", "server.js"]   # required for stdio
  env:                 # optional env vars for subprocess
    API_KEY: $env:MY_API_KEY
  # url: http://localhost:8080/mcp   # required for http
```

Validation rules (enforced by `internal/mcp/storage`):
- `name` must be non-empty → `ErrEmptyName`
- `type` must be `stdio` or `http` → `ErrInvalidType`
- `stdio` configs require non-empty `command` → `ErrEmptyCommand`
- `http` configs require non-empty `url` → `ErrEmptyURL`

Files that fail validation are logged and skipped; other files continue to load.

### Tool Registration

The MCP client plugin uses `ToolStore.RegisterWithSchema()` to register remote tools with their pre-built JSON schemas (as reported by the MCP server via `tools/list`). This differs from the standard `Register()` method which generates schemas from Go types.

**Tool naming pattern**: `{mcp.name}_{originalToolName}`

For example, if a server named `fs` exposes a tool called `read_file`, the agent sees it as `fs_read_file`. This namespacing:
- Prevents collisions between tools with the same name on different servers
- Prevents collisions with built-in go-magnetar tools
- Makes it obvious which server owns a tool

**Registration flow**:
1. **Storage loading** (in `internal/cmd/cmd.go`):
   - `mcpstorage.New(printer)` creates a new storage instance
   - `mcpStore.Load(mcpDir)` scans `<config_dir>/mcp/*.yml` and validates each file
   - `state.MCPStorage = mcpStore` passes the loaded storage to plugins
2. **Plugin initialization** (in `internal/plugins/mcpclient/plugin.go`):
   - Plugin retrieves enabled configs via `s.MCPStorage.Enabled()`
   - Converts `plugin.MCP` configs to `mcp.Config` for the manager
   - `Manager.ConnectAll()` creates a `Client` for each enabled config and connects
   - `Manager.AllTools()` collects tools from all connected clients
   - For each `RemoteTool`, the plugin:
     - Converts the MCP tool's `InputSchema` to `json.RawMessage`
     - Creates an exec function that calls `Client.CallTool()`
     - Calls `ToolStore.RegisterWithSchema(name, description, inputSchema, execFunc)`
3. **Shutdown**: `Manager.Close()` terminates all connections

### Adding New MCP Servers

To add a new MCP server:
1. Create a YAML file in `<config_dir>/mcp/` (e.g., `~/.go-magnetar/mcp/myserver.yml`)
2. Set `enable: true` and configure `type`, `command` (for stdio) or `url` (for http)
3. Restart go-magnetar — the server's tools are automatically discovered and registered

No code changes required. The MCP client plugin is always active and loads configs at startup.

### Lifecycle

- Connections are established once during plugin `Init`, before the agent starts
- A failed connection for one server does not prevent other servers from connecting
- On shutdown (context cancellation), `Manager.Close` terminates every subprocess and closes every session
- Stdio subprocesses are killed with `SIGKILL` and reaped via `cmd.Wait`

See [docs/mcp_client.md](./docs/mcp_client.md) for complete MCP client documentation, including examples and troubleshooting.

## ACP Server

go-magnetar can run as an ACP (Agent Client Protocol, https://agentclientprotocol.com) server, letting ACP-compatible editors and clients (Zed, Neovim plugins, JetBrains plugins) drive the chat agent as an external agent process.

- **Launch**: `go-magnetar --acp` (`Globals.ACP` in `internal/cmd/cmd.go`). The agent is selected with `-a/--agent` (default `generic`), the profile with `-p`, the config dir with `--config-dir` / `MAGNETAR_CONFIG_DIR` (default `~/.go-magnetar`).
- **Configuration**: `acp.*` keys in `<config_dir>/plugins/acp.yml` (template: `internal/template/templates/plugins/acp.yml`): `acp.mode` (`stdio` default, or `http`), `acp.server.host` (template: `localhost`), `acp.server.port` (default `12124`, distinct from MCP's `8080`), `acp.server.tls`/`cert`/`key`, `acp.server.endpoint` (default `/acp`).
- **Transports**: stdio — newline-delimited JSON-RPC 2.0 on stdin/stdout (stdout carries only protocol traffic); http — ndjson JSON-RPC over POST (no WebSocket). Daemon mode (`-d`) is allowed only with `acp.mode: http`.
- **Packages**: `internal/acp` (protocol core), `internal/acp/session` (session manager bridging `internal/agent`), `internal/cmd/acp.go` (`acpFlow`, mirrors `internal/cmd/mcp.go`).
- **Shared HTTP session registry**: `acp.SessionRegistry` (`internal/acp/registry.go`) + `acp.ServeWithRegistry` keep session state (canonical cwd + `FileGuard` per session ID) in a mutex-protected, process-scoped registry. In HTTP mode `acpFlow` creates one registry shared by every POST, so `session/prompt`, `session/cancel` and `fs/*` work across POSTs; guards are closed exactly once via `registry.CloseAll()` on shutdown, never per POST. `Serve`/`ServeWithBinder` keep their signatures and per-connection semantics (stdio unchanged).
- **Session persistence backend**: `internal/acp/session` supports disk persistence via `session.NewManagerWithStore(state, agentName, configDir)` — histories are auto-saved atomically to `<config_dir>/acp-sessions/<sessionID>.json` after `end_turn`/`cancelled` prompts, and `Manager.LoadSession` restores them under a client-requested canonical UUID with cwd security checks. `acpFlow` uses `NewManagerWithStore`, so the `session/load` RPC method works end-to-end in `--acp` mode (capability `loadSession: true`, full history replay before the response). `NewManager` keeps persistence disabled for embedders.
- **Session lifecycle**: `Manager.CloseSession` removes idle sessions (busy sessions refused with `ErrSessionBusy`, unknown IDs idempotent no-op) and closes their `FileGuard` exactly once. A unified retention limit (`acp.session.max_sessions`, default `30`, `0` disables) keeps the most recently active sessions in memory (older idle sessions evicted on registration) and the most recently updated history files on disk (older files pruned after every save); busy sessions are always exempt. Evicted-but-kept histories remain loadable via `session/load`. `Manager.CloseAll` runs on `acpFlow` shutdown: cancels in-flight prompts, closes all guards.
- **Session listing and deletion (standard ACP)**: `Manager.ListSessions` implements `acp.SessionLister` and `Manager.DeleteSession` implements `acp.SessionDeleter`, enabling the standard `session/list` / `session/delete` RPC methods and the `sessionCapabilities.list` / `sessionCapabilities.delete` capabilities. Listing returns live + persisted sessions in the ACP SessionInfo shape (`sessionId`, `cwd`, `updatedAt`, `_meta: {live, busy, persisted}`), most recently updated first, with canonical-cwd filter and opaque-cursor pagination (page size 50); corrupt history files are skipped. Deletion is a hard delete: the history file is removed from disk and a live session closed (busy refused, unknown IDs idempotent success). `Manager.SetTitle` implements `acp.SessionTitler` (`session/set_title`, `sessionCapabilities.title`): titles are auto-generated from the first user message (80-rune word-boundary truncation, no LLM), immutable afterwards, manually overridable, persisted in the envelope and announced via `session_info_update`.
- **Terminal authentication (ACP registry requirement)**: `internal/acp/auth.go` defines the optional `acp.AuthProvider` backend extension (`AuthMethods`/`AuthRequired`/`Authenticate`) and `TerminalAuthDescriptor`. `*session.Manager` implements it (`internal/acp/session/auth.go`): `initialize` advertises the `terminal-setup` method (`type: "terminal"`, `args: ["--setup"]`) only when the client declares `clientCapabilities.auth.terminal: true`; while the active profile has no usable `llm.api_key` (empty/`YOUR_API_KEY`, `$env:`/`$file:` resolved), `session/new`/`session/load` fail with ACP `AUTH_REQUIRED` (-32000) carrying the auth methods in error data. The client runs the existing `--setup` wizard in an interactive terminal (exit 0 only after a verified API test — `configure.ErrSetupNotVerified` otherwise), then reconnects. `authenticate` rejects every methodId (`ErrInvalidAuthMethod`): terminal auth is out-of-band. HTTP-mode servers need a restart after setup (config loaded once at startup).
- **Security caveats**: guarded commands (`ExecGuard` "ask" rules and unmatched commands) trigger an outgoing `session/request_permission` request to the client — the human approves in the IDE; rejection/cancellation/shutdown deny (fail-closed). Approval is routed via `plugin.AskService` (printer-based in TUI/CLI, ACP-based in `--acp` mode). `fs/read_text_file` / `fs/write_text_file` are restricted to the session cwd; no image/audio prompt content. In HTTP mode permission request/response must travel within the same POST stream (use stdio for full support).

See [docs/acp_mode.md](./docs/acp_mode.md) for launch examples, the full config reference, IDE connection examples, and limitations; [docs/acp.md](./docs/acp.md) and [docs/acp_session.md](./docs/acp_session.md) cover the protocol core and session manager.

## Skills

Skills are reusable files that customize the agent's behavior for specific tasks. They allow you to define specialized instructions, enforce output formats, and tailor the agent to project-specific conventions.

Skills are loaded from two locations:
- **User skills**: `~/.go-magnetar/skills/` — global skills
- **Project skills**: `{current_dir}/.go-magnetar/skills/` — project-specific skills (takes priority)

See [docs/skill.md](./docs/skill.md) for complete skill documentation.

## Dependencies

See [docs/dependencies.md](./dependencies.md) for a complete list of dependencies.

## Security restrictions

See [docs/security.md](./docs/security.md) for complete security information.

## Code Style

**IMPORTANT**: All code comments must be written in English!

**IMPORTANT**: When returning errors returned by other functions/methods, use `errors.Wrap` from `github.com/pkg/errors` or `fmt.Errorf` to add context.

**IMPORTANT**: For custom errors in new packages, define them as global variables with `Err` prefix (e.g., `ErrRefRequired`) in `internal/<package>/errors.go`.

**IMPORTANT**: README.md MUST be written in English!

**IMPORTANT**: After adding new features, run the linter via `make check/lint` and fix all warnings.

**IMPORTANT**: Use `any` instead of `interface{}` for modern Go style (Go 1.18+). They are equivalent, but `any` is more concise and readable.

## Unit tests

**IMPORTANT**: All tests must start with `t.Parallel()` to enable concurrent test execution.

**IMPORTANT**: All helper functions for tests must be marked with `t.Helper()` to provide better error context.

**IMPORTANT**: After adding new functionality, run unit tests via `make test` and fix any failures.

## Tools

Use `go doc` to explore packages and symbols:

- `go doc <pkg>` -- list public structs, functions, and methods of a package.
- `go doc <pkg>.<Sym>` -- show documentation for a specific symbol.
- `go doc -src <pkg>.<Sym>` -- show full source code of a symbol.
- `go doc -u <pkg>` -- include unexported symbols.
- `go doc -all <pkg>` -- show full documentation for all symbols in a package.

Prefer `gopls` over `grep` for finding usages and references:

- `gopls references <file>:<line>:<col>` -- find all callers/references of a symbol.
- `gopls definition <file>:<line>:<col>` -- jump to a symbol's definition.
- `gopls implementation <file>:<line>:<col>` -- find implementations of an interface.
- `gopls callers <file>:<line>:<col>` -- find callers of a function.
- `gopls call_hierarchy <file>:<line>:<col>` -- display full call hierarchy.
- `gopls workspace_symbol <query>` -- search symbols across the workspace.
- `gopls signature <file>:<line>:<col>` -- show a function's signature.
- `gopls symbols <file>` -- list symbols in a file.

## Important Rules

**IMPORTANT**: Never edit `CHANGELOG.md` manually. Changelog entries are automatically generated and managed by the release process.
```
