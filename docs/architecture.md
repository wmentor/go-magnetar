# Architecture

```
cmd/go-magnetar/main.go          — entry point; blank plugin imports
internal/
  acp/
    acp.go                       — ACP (Agent Client Protocol) JSON-RPC 2.0 server: Serve, SessionBackend, dispatch
    registry.go                  — sessionRegistry (per-connection session/guard state)
    types.go                     — JSON-RPC + ACP request/response structs
    errors.go                    — Err-prefixed sentinel errors
    guardconfig.go               — minimal plugin.Config for per-session FileGuards (cwd as the only rw rule)
    session/
      manager.go                 — ACP session manager: Manager, NewSession/Prompt/Cancel, stop reasons
      notify.go                  — stream.Handler → notify(kind, text) adapter (agent_message_chunk, tool_call, ...)
      errors.go                  — ErrUnknownSession, ErrNilState sentinel errors
  backup/
    backup.go                    — Create: ZIP archive of the config directory (--backup)
    restore.go                   — Restore: archive checks and extraction (--restore)
    errors.go                    — Err-prefixed sentinel errors
  config/config.go               — YAML config loading, printer initialization
  template/
    template.go                  — config directory creation and template synchronization (embed.FS)
  config/sum/
    sum.go                       — checksum database management for config files (SHA512, JSON)
  chunk/chunk.go                 — text chunking (UTF-8, paragraph/heading boundaries)
  plugin/
    plugin.go                    — Plugin, Hub, AgentHandle interfaces;
                                    State, LLMTool, ChatCommand, ChatCommandInput, ChatCommandResponse, ErrExit types
    registry.go                  — global registry; Register, InitAll, Stop,
                                    LLMTools, ChatCommands, SetRoot, Reset
    fileguard.go                 — FileGuard interface (sandboxed filesystem access)
    agent.go                     — Agent struct and AgentStore interface
    skill.go                     — Skill struct and SkillStore interface
  plugins/
    rag/plugin.go                — rag_save and rag_search LLM tools (init → Register)
    web/plugin.go                — web_fetch and web_search LLM tools (init → Register)
    generic/plugin.go            — file_read/list/write/exists/system_grep/LLM tools (init → Register)
      indexcmd/plugin.go           — /index chat command plugin
    chatcmd/
      help/plugin.go             — /help  (assembles output from plugin.ChatCommands())
      exit/plugin.go             — /exit  (returns plugin.ChatCommandResponse{Exit: true})
      new/plugin.go              — /new   (calls AgentHandle.Reset())
      compact/plugin.go          — /compact (calls AgentHandle.Compact())
      stat/plugin.go             — /stat  (reads AgentHandle.Messages() + Config())
      write/plugin.go            — /write (write content to file)
      version/plugin.go          — /version (print version)
      readonly/plugin.go         — /readonly (toggle readonly mode)
      timing/plugin.go           — /timing (toggle execution time display)
      fetch/plugin.go            — /fetch (fetch URL content and display/save)
      exec/plugin.go             — /exec (execute shell command)
      copy/plugin.go             — /copy (copy response to clipboard)
      revert/plugin.go           — /revert (revert to previous assistant answer)
      session/save/plugin.go     — /session.save (save conversation session to file)
      profile/plugin.go          — /profile (show/switch profile)
      edit/plugin.go             — /confluence.edit (edit Confluence page)
    agent/plugin.go              — agent_XXX LLM tools for agent invocation
    last_response/plugin.go      — last_response LLM tool (init → Register)
    jira/plugin.go               — jira_task_get LLM tool (init → Register)
    cve/plugin.go                — cve LLM tool (init → Register)
    system/plugin.go             — exec, ssh, date, system_grep LLM tools (init → Register)
    confluence/plugin.go         — confluence_page_fetch LLM tool (init → Register)
    github/plugin.go             — github_repo/file/issue/milestone/pull_request/release LLM tools
    gitlab/plugin.go             — gitlab_repo/file/tree/mr LLM tools
  cmd/
    cmd.go                       — root CLI (kong); config load; plugin.InitAll; defer Stop
  store/
    store.go                     — Store factory: NewStore(cfg) returns qdrant/chromem
  tools/
    rag/rag.go                   — RAG tools: rag_save, rag_search, dispatch (rag_search not exposed to LLM)
    rag/chromem/
      store.go                   — Chromem vector store implementation (built-in)
      tools.go                   — Chromem utilities: ParseDataDir, Preview, CosineSimilarity
    rag/qdrant/
      store.go                   — Qdrant vector store implementation
    web/fetch.go                 — web_fetch tool; HTML fetching and conversion to Markdown
    generic/generic.go           — file_read, file_list, file_write, system_grep, tools
    agent/agent.go               — agent_XXX tool for agent invocation
    lastresponse/response.go     — last_response tool for conversation history
    system/
      date/date.go               — date tool (returns current date)
      grep/grep.go               — system_grep tool (system grep/ripgrep wrapper)
    exec/exec.go                 — exec tool (shell command execution with security guard)
    ssh/ssh.go                   — ssh tool (secure shell command execution with real-time streaming output)
    confluence/
      fetch.go                   — confluence_page_fetch tool
      edit.go                    — confluence edit tool
    github/
      fetch.go                   — github_repo/file/issue/milestone/pull_request/release tools
    gitlab/
      fetch.go                   — gitlab_repo/file/tree/mr tools
    jira/
      get.go                     — jira_task_get tool
      search.go                  — jira_task_search tool
      create.go                  — jira create issue tool
  agent/
    guard/agent.go               — security guard for exec commands
    indexer/indexer.go           — indexer agent (used by /index command)
    agent.go                     — main agent, REPL, tool-use loop
    agent_handler.go             — agent handler for chat command integration
    context.go                   — agent context management
    summarizer/summarizer.go     — history compression agent
    tools.go                     — tool registration and tool store interface
    store.go                     — agent and response store interfaces
```

### Plugin lifecycle

```
main()
  └── blank imports → each plugin's init() runs
        └── plugin.Register("name", &Plugin{})
  cmd.Execute()
  ├── kong.Parse(cli, ...)             — parses flags
  ├── template.EnsureConfigDir(home)   — creates ~/.go-magnetar/ and syncs templates
  │     └── sum.Load(configDir)        — loads checksum database
  │     └── copyDir()                  — copies templates with checksum tracking
  │           └── sum.DeliverFile()    — delivers file with checksum check
  │                 └── sum.Save()     — saves checksum database
  ├── config.Load(path)                — loads YAML
  ├── printer.New(verbose)             — initializes printer
  ├── plugin.InitAll(State{Config})
  │     ├── Plugin.Init(s, hub) × N   — tools/commands/goroutines registered
  │     └── hub.start()               — goroutines launched
  ├── defer plugin.Stop()
  └── agent.Run()                      — starts REPL
```

## Skills

Skills provide specialized instructions and workflows for specific tasks. go-magnetar loads skills from these directories, in this order:

1. **User skills**: `~/.claude/skills`, `~/.agents/skills`, `~/.go-magnetar/skills`
2. **Project skills**: `.claude/skills`, `.agents/skills`, `.go-magnetar/skills` in `{current_dir}`

### Skill Loading

Skills are loaded during plugin initialization and integrated into the system:

```
plugin.InitAll(State{Config})
  └── Load skills from the user directories, then from the project directories
        └── Parse SKILL.md files
              └── Extract YAML frontmatter (name, description, disable)
                    └── Load skill content for Agent
```

### Skill Integration in Agent

When a skill is applied via `/skill <name>` command:

```
/skill <name> [optional_text]
  └── handleCommand() → ChatCommand.Execute()
        └── state.SkillStore.Get(ctx, skillName)
              └── Build synthetic messages:
                    1. User message (optional_text or default instruction)
                    2. Assistant message with tool call to "skill" tool
                    3. Tool message with skill content
              └── Return ChatCommandResponse{Messages: []ChatCompletionMessage}
                    └── TUI Update() detects msg.messages
                          └── startSendWithMessages(messages)
                                └── agent.AskWithMessages(ctx, messages, loopCfg)
                                      └── CompactIfNeeded() — compact BEFORE appending
                                      └── Append messages to history
                                      └── askLoopNonStreaming/Streaming("", ...)
                                            └── LLM processes skill as if it called the tool
```

### Skill Output Handling

Skill results are injected as synthetic messages that simulate the LLM having called the `skill` tool itself:

1. Three messages are injected: user → assistant tool call → tool result
2. The skill content appears as a tool response, not a user message
3. History compaction runs BEFORE message injection to protect skill content
4. The LLM treats the skill instructions as a tool result it retrieved
5. This produces more reliable adherence to skill instructions than plain text injection

### Skill Priority

Project skills have priority over user skills. If a skill with the same name exists in both locations, the project skill will be used. On the same level, `.go-magnetar/skills` has priority over `.agents/skills`, and `.agents/skills` over `.claude/skills`.

### Data flow: file indexing

```
/index path/to/document.md [-m <message>]
          --> os.ReadFile(filename)
          --> chunk.Split(content, cfg)
                --> splitParagraphs   — paragraph and Markdown heading boundaries
                --> greedy pack       — greedy packing up to MaxSize runes
                --> forceSplit        — for paragraphs longer than MaxSize
          --> for each chunk:
                --> rag.RagSave(chunk, prepend)
                      --> prepend + "\n" + chunk (if prepend set)
                      --> contentUUID(chunk) -\-> UUID v5 (deterministic)
                      --> embed(chunk)        -\-> []float32, promptTokens
                      --> agent.TotalGeneratedTokens.Add(promptTokens)
                      --> store.Upsert(id, vector, payload{text: chunk})
                            --> chromem: DB.AddDocument()  (built-in)
                            --> qdrant:  client.Upsert()    (external)
```

### Data flow: URL indexing

```
/index https://example.com/article [-m <message>]
         --> web.WebFetch(url)       — fetch + HTML cleanup -> Markdown
         --> chunk.Split(content, cfg)
         --> (same as for file)
```

### Data flow: URL fetching (via /fetch)

```
/fetch https://example.com [output.md]
         --> web.WebFetch(url)       — fetch + HTML cleanup -> Markdown
         --> if filename specified:  → os.WriteFile(filename, content)
         --> else:                   → display in terminal (with less if available)
```

### Data flow: chat

```
REPL --> user_input
   --> [if token threshold reached]
        --> summarizer.Compact(history)
   --> trimMessages(history) — trimming to fit context window
    --> build toolMap from plugin.LLMTools()
   --> Ask() — see [chat_agent_ask.md](./chat_agent_ask.md) for complete algorithm
         --> LLM (system prompt + history + user_input + tools)
               --> tool_call dispatched via toolMap[name].Execute(ctx, args)
                     --> search:
                           --> web_search (parallel):
                                  --> Web Search
                           --> rag_search (parallel):
                                 --> expandQuery (LLM) -> N extra phrasings
                                 --> parallel: embed+query for each phrasing
                                 --> merge by chunk ID, keep best score
                                 --> trim to search.limit
                                 --> dedup by cosine similarity
                                 --> return joined top-N texts
                                 --> store.Search(queryVector)  (chromem/qdrant)
                     --> web_fetch:  fetch -> HTML cleanup -> Readability extraction -> Markdown
                    --> file_*:     FileGuard-controlled filesystem ops
   --> output answer to stdout
```

## Vector Stores

go-magnetar supports two vector storage backends:

### Chromem (built-in)

Chromem is a dependency-free, in-memory vector store with optional persistent storage. It's the default store for local development and edge deployments.

| Feature | Description |
|---|---|
| **Persistence** | Optional (set `rag.chromem.data_dir` for disk persistence; empty = in-memory only) |
| **Dependencies** | None (built into go-magnetar) |
| **Use case** | Local development, testing, edge deployments |
| **Configuration** | `rag.store.type: chromem` (default) |

### Qdrant (external)

Qdrant is a production-grade vector database with advanced filtering, hybrid search, and scalability features.

| Feature | Description |
|---|---|
| **Persistence** | Full disk persistence |
| **Dependencies** | Requires Qdrant server (docker run qdrant/qdrant) |
| **Use case** | Production, large-scale deployments |
| **Configuration** | `rag.store.type: qdrant` |

Switch between stores via config:

```yaml
rag:
  store:
    type: chromem  # or qdrant
```

## Chunking (`internal/chunk`)

The `internal/chunk` package implements chunking optimized for RAG:

- **Paragraph boundaries** — splits on blank lines (`\n\n`).
- **Markdown headings** — each ATX heading (`# … ######`) starts a new chunk so section titles stay with their content.
- **Word-boundary snapping** — chunk and overlap boundaries are aligned to word edges; words are never cut in the middle.
- **UTF-8 safe** — all size accounting is in Unicode runes, not bytes. Cyrillic, CJK, emoji all work correctly.
- **Newline normalization** — `\r\n` and `\r` are normalized to `\n` before processing.

## File reading with line range (`internal/tools/generic`)

The `file_read` tool supports reading file contents by line range to avoid loading large files into memory:

| Parameter | Default | Description |
|---|---|---|
| `limit` | `0` | Maximum number of lines to read (`0` = read all lines) |
| `offset` | `0` | Number of lines to skip from the beginning (`0` = start from beginning) |

When both `limit` and `offset` are `0`, the entire file is read using the optimized `ReadFile` path. When either parameter is non-zero, the tool uses `bufio.Scanner` to read line-by-line without loading the entire file into memory, then returns the specified range.

### Supported file formats

The `file_read` tool supports the following file formats. See [file_codecs.md](file_codecs.md) for a complete list of supported formats and codec implementation details:

| Format | Description |
|---|---|
| `.txt` | Plain text files |
| `.md` | Markdown files |
| `.csv` | CSV files |
| `.tsv` | TSV files |
| `.docx` | Microsoft Word documents |
| `.pdf` | PDF documents |
| `.odt` | OpenOffice Writer documents |
| `.epub` | EPUB electronic books |
| `.pptx` | PowerPoint presentations |
| `.xlsx` | Excel files |


## Search replace functionality (`internal/tools/generic`)

| Parameter | Default | Description |
|---|---|---|
| `filename` | — | Path to the file to modify |
| `operations` | — | Array of search-and-replace operations |

Each operation can contain the following fields:

| Field | Type | Description |
|---|---|---|
| `search` | string | Regex pattern to search for (required) |
| `replace` | string | Replacement string (supports $1, $2, etc.) (required) |
| `before` | string | Optional context before the match (plain text, not regex) |
| `after` | string | Optional context after the match (plain text, not regex) |
| `max_len` | integer | Maximum file length allowed for this operation (0 = unlimited) |

The tool validates regex patterns, checks context constraints, verifies file size limits, and applies all successful operations sequentially. It returns success status, modified content, and a list of any errors encountered.

## Plugin System

go-magnetar uses a plugin architecture modelled after `database/sql` drivers.

### Adding a new LLM tool

1. Create `internal/plugins/mytool/plugin.go`
2. Call `plugin.Register("mytool", &Plugin{})` in `init()`
3. Implement `Init(s plugin.State, hub plugin.Hub) error` — call `hub.RegisterTool(...)`
4. Add a blank import in `cmd/go-magnetar/main.go`

### Adding a new chat command

Same pattern but call `hub.RegisterChatCommand(plugin.ChatCommand{...})` in `Init`.
Return `plugin.ChatCommandResponse{Exit: true}` to signal the REPL to quit.

The `ChatCommand.Execute` method accepts a pointer to `ChatCommandInput` struct:

```go
type ChatCommandInput struct {
    AgentHandler AgentHandle
    Args         string
    Printer      printer.Printer
    // future fields can be added here without breaking changes
}
```

Using a pointer allows:
- Making parameters optional in the future (adding new fields without breaking API)
- Avoiding struct copying during parameter passing
- Easy extension of functionality without signature changes

Example:
```go
func (p *Plugin) execute(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
    args := params.Args
    agent := params.AgentHandler
    printer := params.Printer
    
    // Access agent methods via params.AgentHandler
    msgs := agent.Messages()
    
    // Process args...
    return plugin.NopChatCommandResponse, nil
}
```

### Adding a text preprocessor

Text preprocessors allow plugins to transform user input before it's processed by the agent (commands or LLM). 
Preprocessors are applied sequentially in registration order.

1. Create a preprocessor function with signature: `func(ctx context.Context, text string) (string, error)`
2. Call `hub.RegisterPreprocessor(fn)` in your plugin's `Init()` method
3. Preprocessors run after user input is displayed but before command matching or LLM processing

Example:
```go
func (p *MyPlugin) Init(s plugin.State, hub plugin.Hub) error {
    hub.RegisterPreprocessor(func(ctx context.Context, text string) (string, error) {
        // Transform text (e.g., normalize, expand abbreviations, etc.)
        return strings.ToUpper(text), nil
    })
    return nil
}
```

## Skills

Skills provide specialized instructions and workflows for specific tasks. go-magnetar loads skills from these directories, in this order:

1. **User skills**: `~/.claude/skills`, `~/.agents/skills`, `~/.go-magnetar/skills`
2. **Project skills**: `.claude/skills`, `.agents/skills`, `.go-magnetar/skills` in `{current_dir}`

### Skill Loading

Skills are loaded during plugin initialization and integrated into the system:

```
plugin.InitAll(State{Config})
  └── Load skills from the user directories, then from the project directories
        └── Parse SKILL.md files
              └── Extract YAML frontmatter (name, description, disable)
                    └── Load skill content for Agent
```

### Skill Integration in Agent

When a skill is applied via `/skill <name>` command:

```
/skill <name> [optional_text]
  └── handleCommand() → ChatCommand.Execute()
        └── state.SkillStore.Get(ctx, skillName)
              └── Build synthetic messages:
                    1. User message (optional_text or default instruction)
                    2. Assistant message with tool call to "skill" tool
                    3. Tool message with skill content
              └── Return ChatCommandResponse{Messages: []ChatCompletionMessage}
                    └── TUI Update() detects msg.messages
                          └── startSendWithMessages(messages)
                                └── agent.AskWithMessages(ctx, messages, loopCfg)
                                      └── CompactIfNeeded() — compact BEFORE appending
                                      └── Append messages to history
                                      └── askLoopNonStreaming/Streaming("", ...)
                                            └── LLM processes skill as if it called the tool
```

### Skill Output Handling

Skill results are injected as synthetic messages that simulate the LLM having called the `skill` tool itself:

1. Three messages are injected: user → assistant tool call → tool result
2. The skill content appears as a tool response, not a user message
3. History compaction runs BEFORE message injection to protect skill content
4. The LLM treats the skill instructions as a tool result it retrieved
5. This produces more reliable adherence to skill instructions than plain text injection

### Skill Priority

Project skills have priority over user skills. If a skill with the same name exists in both locations, the project skill will be used. On the same level, `.go-magnetar/skills` has priority over `.agents/skills`, and `.agents/skills` over `.claude/skills`.

### Skills Directory Structure

```
~/.go-magnetar/skills/
├── coding/
│   └── SKILL.md
├── writing/
│   └── SKILL.md
└── make-issue/
    └── SKILL.md

project/.go-magnetar/skills/
└── project-specific/
    └── SKILL.md
```

### Key interfaces

```go
type Plugin interface {
    Init(s *State, hub Hub) error
}

type State struct {
    Config           *config.Config
    Root             FileGuard // directory-based access control; nil in the indexer context.
    Printer          printer.Printer
    ReadOnly         bool                    // if true, disable file write operations.
    SkillStore       SkillStore              // skill storage interface.
    ResponseStore    ResponseStore           // response storage interface (circular buffer with capacity DefaultResponseStoreSize).
    ToolStore        *tools.Store            // universal tool store.
    AgentStore       AgentStore              // agent storage interface.
    RequesterFactory requester.ClientFactory // HTTP client factory.
}

type Hub interface {
    RegisterChatCommand(cmd ChatCommand)
    RegisterPreprocessor(fn PreprocessorFunc)
    Go(f func(ctx context.Context))  // background goroutine; started after all Init calls
    Stop()
}

type AgentHandle interface {
    Messages() []openai.ChatCompletionMessage
    SetMessages([]openai.ChatCompletionMessage)
    Config() *config.Config
    Reconfigure()
    Compact(mode ...string) error
    Reset()
}

type ChatCommandInput struct {
    AgentHandler AgentHandle
    Args         string
    Printer      printer.Printer
    // future fields can be added here without breaking changes
}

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

type ChatCommand struct {
    Name    string
    Aliases []string
    Help    string
    Execute func(ctx context.Context, params *ChatCommandInput) (*ChatCommandResponse, error)
}

type ResponseStore interface {
    Push(response string)
    Last(idx int) (string, error)
}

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

type FlowInfo struct {
    Name        string
    Description string
    HideCommand bool
    HideTool    bool
}

type Skill struct {
    Name        string
    Description string
    Content     string
    Enable      bool
    Location    string  // Absolute path to the directory containing SKILL.md
}
```

## File Access Control

go-magnetar implements a directory-based access control system through the `FileGuard` component in `internal/security/file.go`. This system provides fine-grained control over file system access, replacing the previous `os.Root` sandboxing approach.

FileGuard evaluates file paths against configurable directory rules with three access modes (`rw`, `ro`, `deny`), uses priority-based matching (longest path wins), and enforces a deny-by-default policy.

`FileGuard` implements the `plugin.FileGuard` interface (`internal/plugin/fileguard.go`), a sandboxed-filesystem abstraction (`Name`, `Open`, `ReadFile`, `WriteFile`, `MkdirAll`, `Close`). To confine a guard to a single directory, create it with that directory as the only `rw` rule — the deny-by-default policy rejects every other path. This pattern is used by the ACP protocol core for per-session cwd sandboxing.

See [FileGuard Documentation](./security/file-guard.md) for complete details on architecture, configuration, the `Check` API, single-directory confinement, and integration examples.

## ACP Protocol Core (`internal/acp`)

The `internal/acp` package implements a transport-agnostic [Agent Client Protocol](https://agentclientprotocol.com) server speaking JSON-RPC 2.0 over newline-delimited JSON on an `io.Reader`/`io.Writer` pair. All agent work is delegated to a `SessionBackend` interface. Filesystem access for ACP sessions goes through the `plugin.FileGuard` interface: each session gets a `security.FileGuard` bound to the session cwd with the cwd registered as the only `rw` directory rule, so the guard's deny-by-default policy rejects any path outside the cwd before a file is read or written. The package is standalone; the CLI wiring lives in `internal/cmd/acp.go` (`acpFlow`, launched with `--acp`), which serves the protocol over stdio (the only supported transport).

See [acp.md](./acp.md) for the public API, supported methods, streaming updates, concurrency model, and sandbox details, and [acp_mode.md](./acp_mode.md) for the CLI usage and configuration.

## ACP Session Manager (`internal/acp/session`)

The `internal/acp/session` package implements the `acp.SessionBackend` contract on top of the chat agent: `NewManager(state, agentName)` spawns per-session `agent.Agent` instances (`NewSession` returns a UUID session ID), `Prompt` runs `agent.ProcessInput` + `agent.AskLoop` with a streaming handler that maps `stream.Handler` events to plain `notify(kind, text)` callbacks (`agent_message_chunk`, `agent_thought_chunk`, `tool_call`, `tool_call_update`), and `Cancel` cancels the in-flight prompt. Stop reasons: `end_turn`, `cancelled`, `refusal`. Prompts are serialized per session; different sessions run in parallel. The package imports `internal/acp` only for the plain-typed notify/replay contracts and is independently testable. Sessions support disk persistence (`NewManagerWithStore`, auto-save under `<config_dir>/acp-sessions/` with `updatedAt` timestamps), `LoadSession` restore with history replay, `ListSessions` (the standard ACP `session/list`: live + persisted sessions ordered by updatedAt, cwd filter, opaque-cursor pagination), `DeleteSession` (the standard ACP `session/delete`: hard delete of the history file), `SetTitle` (the standard ACP `session/set_title`; auto titles from the first user message, no LLM, announced via `session_info_update`), explicit `CloseSession` and a unified retention limit (`acp.session.max_sessions`, default 30 — most recently active sessions kept in memory and on disk, busy sessions exempt). `acpFlow` (`internal/cmd/acp.go`) constructs the manager via `session.NewManagerWithStore(state, agentName, configDir)`, sets the retention limit, closes all sessions on shutdown (`Manager.CloseAll`) and passes it as the backend to `acp.ServeWithBinder` over stdio (the only ACP transport); a compile-time assertion in that file enforces the contract.

See [acp_session.md](./acp_session.md) for the public API, notify mapping, concurrency model, and known limitations, and [acp_mode.md](./acp_mode.md) for CLI usage.

## Logging

All logs are written to `stdout` in text format using the `internal/printer` package.

Set `verbose: true` in the config for verbose output.

### Logging in Tools

For logging within tools, use `printer.ToolCall()` with the appropriate icon:

- **Success normal case**: `printer.IconTool`
- **Error case**: `printer.IconError`

**Signature**: `printer.ToolCall(icon, message, param1, value1, param2, value2, ...)`

Example:
```go
printer.ToolCall(printer.IconTool, "search", "query", query, "results", "web+rag")
printer.ToolCall(printer.IconError, "rag_save failed", "id", id, "err", err)
```

### Store Interface

All vector stores implement the `rag.Store` interface:

```go
type Store interface {
    Name() string                    // Returns "chromem" or "qdrant"
    RagSearch(query string) string   // Search and return relevant chunks
    RagSave(content string, prepend string, part int) bool  // Save chunk
}
```

The `rag.New()` factory creates the appropriate store based on `rag.store.type` from config.

## Checksum Management System

The `internal/config/sum` package implements a checksum database to protect configuration files from accidental overwrites:

### Purpose

When go-magnetar starts, it synchronizes template files to the user's config directory (`~/.go-magnetar/`). The checksum system ensures that:

1. **New files** are written without overwriting existing user configurations
2. **Modified files** are not overwritten if the user has customized them
3. **Template updates** are only applied when safe (no user changes)

### How It Works

1. **Checksum Database** (`sum.db`)
   - JSON file stored at `{configDir}/sum.db`
   - Maps relative file paths to SHA512 checksums
   - Example: `{"config.yml": "cf83e1357eefb8bdf1542850d66d8007..."}`

2. **Delivery Process**
   - When delivering a template file, the system:
     1. Loads the checksum database
     2. Computes checksum of new content
     3. Checks if target file exists
     4. Applies delivery rules:
        - File doesn't exist → Write file, add checksum
        - File exists + checksum matches → Skip (no changes)
        - File exists + checksum mismatch → Error (don't overwrite)
        - File exists + no checksum → Error (unknown file)

3. **Error Handling**
   - Delivery failures are logged as warnings
   - User modifications are preserved
   - Database save errors don't block delivery (non-blocking)

### Integration with Template System

The checksum system is used internally by `internal/template/template.go`:

```go
func deliverFileWithChecksum(baseDir string, embedPath string, localName string) error {
    data, err := templatesFS.ReadFile(embedPath)
    if err != nil {
        return err
    }

    localPath := filepath.Join(baseDir, localName)

    // Deliver file with checksum management
    return sum.DeliverFile(baseDir, embedPath, localPath, data)
}
```

### API Overview

| Function | Description |
|---|---|
| `Load(configDir)` | Load checksum database from `{configDir}/sum.db` |
| `Save(configDir)` | Save checksum database to `{configDir}/sum.db` |
| `DeliverFile(...)` | Deliver file with checksum check (main entry point) |
| `ComputeFileChecksum(filePath)` | Compute SHA512 checksum for a file |
| `ComputeFileChecksumFromBytes(content)` | Compute SHA512 checksum for byte content |

See [checksum.md](./checksum.md) for complete API documentation.
