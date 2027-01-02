<img src="./docs/images/logo.jpeg" width="400px;" style="border-radius:10px">

---

<br/>

<img src="https://img.shields.io/badge/Go-1.27.5-00ADD8?style=flat" alt="Go Version"> <img src="https://img.shields.io/github/v/release/wmentor/go-magnetar?label=Release&color=00ADD8&style=flat" alt="Latest Release"> <img src="https://img.shields.io/badge/License-MIT-00ADD8?style=flat" alt="MIT License"> <img src="https://img.shields.io/badge/TUI-ON-00ADD8?style=flat" alt="TUI ON"> <img src="https://img.shields.io/badge/RAG-ON-00ADD8?style=flat" alt="RAG ON"> <img src="https://img.shields.io/badge/ACP-ON-00ADD8?style=flat" alt="ACP ON"> <img src="https://img.shields.io/badge/MCP-ON-00ADD8?style=flat" alt="MCP ON"> <img src="https://img.shields.io/github/stars/wmentor/go-magnetar?label=Stars&color=00ADD8&style=flat" alt="GitHub Stars"> <img src="https://img.shields.io/github/forks/wmentor/go-magnetar?label=Forks&color=00ADD8&style=flat" alt="GitHub Forks"> <img src="https://img.shields.io/badge/Code%20coverage-65%25-00ADD8?style=flat" alt="Code coverage">

---

<br/>

An AI-powered development environment with an integrated knowledge base, customizable skills, and a multi-agent architecture. A single standalone binary with everything included — no dependencies to install. Just download, run, and start chatting with any OpenAI-compatible LLM, execute shell commands, index documents and web pages into a local vector database, and get answers grounded in your own content. Spawn specialized subagents for coding, review, security scanning, and research. Connect to Confluence, JIRA, GitHub, and GitLab. Extend capabilities via MCP — use go-magnetar as an MCP server to expose your tools to other applications, or connect to external MCP servers as a client. Send notifications via Telegram, Slack, or SMTP.

<p align="center">
  <img src="./docs/images/demo.gif" style="max-width:800px;"/>
</p>

## Why go-magnetar?

Most terminal AI agents are either thin API wrappers or require Python, Node.js, and Docker containers just to index local files. **go-magnetar** packs a complete AI engineering environment into a **single standalone Go binary**:

- **Zero-dependency local RAG:** Embedded vector store (`chromem`) and pure-Go parsers for 15+ formats (`.pdf`, `.docx`, `.xlsx`, `.epub`, `.ipynb`, etc.) compiled right into the binary. Pair it with Ollama or LM Studio for **100% air-gapped data residency** — no external DBs or Python runtimes required.
- **Bidirectional MCP (Client & Server):** Connect to third-party MCP servers as a client, or run `go-magnetar --daemon --mcp` to expose your local knowledge base and document parsers as an MCP server for Claude Code, Cursor, or other tools.
- **Hybrid TUI + Direct Shell:** Get a rich interactive TUI (inline colored diffs, `Tab` path completion, subagents, `/readonly` guardrails) where regular shell commands (`ls`, `git`, `cat`) execute directly without wasting an LLM round-trip — plus full support for Unix pipes (`cat app.log | go-magnetar "find root cause"`).
- **Enterprise-ready out of the box:** Built-in Confluence, JIRA, GitHub, GitLab, SSH, and CVE tools alongside automatic secret masking and env stripping (`TOKEN`, `KEY`, `SECRET`).

## What it does

- **Chat** — interactive TUI with multi-turn conversation and automatic context compaction
- **Shell** — execute shell commands directly without LLM in the same line as your chat message (e.g., `ls -la`, `git status`, `cat file.txt`)
- **Index** — `/index <file|url>` adds documents to your RAG knowledge base; documents become immediately available to the AI agent for answering questions
- **Skills** — customize [agent](./docs/agent_system.md) behavior with reusable skill files for specialized tasks
- **Agents** — spawn specialized agents for complex tasks (exploration, research, parallel work)
- **Flows** — declarative [workflows](./docs/flow.md) defined in YAML that let you build execution graphs of any complexity: orchestrate agents through predefined states with stage-based execution, dynamic task creation, and deterministic routing.
- **Integrations** — Confluence, JIRA, GitHub, GitLab (all optional, disabled by default); when enabled, simply provide a URL to a page or resource, and the system automatically detects the platform and fetches the content as markdown for AI agent
- **Smart reading** - Transparent read a wide range of file formats (`.md`, `.txt`, `.csv`, `.tsv`, `.docx`, `.pdf`, `.pages`, `.odt`, `.pptx`, `.xlsx`, `.html`, `.eml`, `.epub`, `.numbers`, `.ipynb`, `.key`) and convert into markdown. For a complete list of supported formats and their available modes, see [docs/file_codecs.md](./docs/file_codecs.md).
- **MCP support** — go-magnetar works both as an MCP (Model Context Protocol) server and as an MCP client: expose your tools to other MCP-compatible applications, or connect to external MCP servers to extend the agent with third-party capabilities; see [docs/mcp_mode.md](./docs/mcp_mode.md) (server) and [docs/mcp_client.md](./docs/mcp_client.md) (client) for complete documentation
- **ACP support** — run go-magnetar as an [ACP](https://agentclientprotocol.com) (Agent Client Protocol) server (`go-magnetar --acp`), letting ACP-compatible editors and clients (Zed, Neovim plugins, JetBrains plugins) drive the chat agent as an external agent process over stdio; see [docs/acp_mode.md](./docs/acp_mode.md) for launch examples and configuration
- **Notifications** — send informational messages via SMTP, Telegram, and Slack

## Requirements

**For users (pre-built binary):**
- API key for any OpenAI-compatible provider (OpenAI, Gemini, Azure OpenAI, Ollama, Qwen, DeepSeek, etc.)

**For developers (building from source):**
- Go 1.27.5 or later

**Note for Windows users:** To run go-magnetar on MS Windows, you need either [WSL](https://learn.microsoft.com/en-us/windows/wsl/install) (Windows Subsystem for Linux) or [Cygwin](https://www.cygwin.com/). go-magnetar is built for Unix-like environments and requires these compatibility layers for native Windows execution.

## Quick start

### 1. Install

**Option A — install script (recommended):**

```bash
curl -fsSL https://raw.githubusercontent.com/wmentor/go-magnetar/master/install.sh | bash
```

This one-liner downloads the latest release, verifies the checksum, and installs the binary to `~/.local/bin`. You can also specify a version or custom installation directory:

```bash
# Install a specific version
curl -fsSL https://raw.githubusercontent.com/wmentor/go-magnetar/master/install.sh | bash -s -- --version v1.0.0

# Install to a custom directory
curl -fsSL https://raw.githubusercontent.com/wmentor/go-magnetar/master/install.sh | bash -s -- --bin-dir /usr/local/bin
```

**Why a single binary?** go-magnetar is distributed as a **single self-contained binary** with all dependencies compiled in. No need to install Go, manage dependencies, or worry about version conflicts. Just download, make executable, and run — everything you need is already there.

**Option B — manual download:**

Download a pre-built binary from [GitHub Releases](https://github.com/wmentor/go-magnetar/releases/) and place it in your `$PATH`.

**Option C — `go install`:**

```bash
go install github.com/wmentor/go-magnetar/cmd/go-magnetar@latest
```

**Option D — build from source:**

```bash
git clone https://github.com/wmentor/go-magnetar.git
cd go-magnetar
make build          # binary → bin/go-magnetar
```

### 2. Configure

**Option A — Interactive wizard (recommended for new users):**

```bash
go-magnetar --setup
```

The wizard will guide you through setting up your LLM API key, base URL, and model. It tests the API connection before saving, so you'll know immediately if your credentials work. All other configuration sections (RAG, SSH, integrations, etc.) are preserved unchanged.

> **Note:** The wizard configures the `default` profile. To configure additional profiles, edit the config file manually. See [docs/configuration.md](./docs/configuration.md) for the full configuration reference.

**Option B — Manual configuration:**

On first run, go-magnetar creates `~/.go-magnetar/config.yml` automatically.

Edit it to set your LLM API key and model:

```yaml
version: "1.0"
language: english
verbose: true
profile: default

profiles:
  default:
    llm:
      base_url: https://api.openai.com/v1
      api_key: $env:OPENAI_API_KEY   # or paste the key directly
      model: gpt-4o
      context: 128000
      temperature: 0.3
```

Environment variables with the `MAGNETAR_` prefix override corresponding configuration parameters. For example, `MAGNETAR_CONFLUENCE_READONLY` overrides `confluence.readonly`.

For a complete list of options see [docs/configuration.md](./docs/configuration.md).

### 3. Run

```bash
go-magnetar
```

This opens the interactive TUI. Type a question and press Enter:

```
> What is the capital of France?
Paris is the capital of France.

> /help
...

> ^D   ← Ctrl+D or /exit to quit
```

## Common Use Cases

### Code Review Assistant
```bash
# Review a pull request
go-magnetar "Review the changes in this PR: https://github.com/org/repo/pull/123"

# Analyze code quality
go-magnetar "Analyze the code in src/ for potential issues"
```

### Documentation Indexing
```bash
# Index your project documentation
go-magnetar
> /index docs/
> /index https://your-confluence.atlassian.net/wiki/spaces/PROJ

# Ask questions about your docs
> How do I configure the authentication module?
```

### Enterprise Integration
```bash
# Fetch and analyze JIRA issues
go-magnetar "Summarize all open bugs in PROJECT-123"

# Edit Confluence pages
go-magnetar
> /confluence.edit https://confluence.company.com/pages/123 page.md
```

### Data Residency (100% Local)
```bash
# Use with Ollama for complete air-gapped operation
# Configure in ~/.go-magnetar/config.yml:
# profiles.default.llm.base_url: http://localhost:11434/v1
# rag.store.type: chromem

go-magnetar "Analyze this sensitive document without sending data externally"
```

For more examples, see [docs/user_manual.md](./docs/user_manual.md).

## Project Context (AGENTS.md / CLAUDE.md / GEMINI.md)

If a file named `AGENTS.md`, `CLAUDE.md` or `GEMINI.md` exists in the current directory, its content is automatically loaded into the agent's system prompt. This allows you to define project-specific instructions, conventions, and context.

- **Priority**: `AGENTS.md` takes precedence over `CLAUDE.md`, and `CLAUDE.md` over `GEMINI.md`. If several of them exist, only the first one is loaded.
- **Use cases**: Custom instructions, coding standards, project-specific guidelines, API documentation, etc.

Example `AGENTS.md`:

```markdown
You are an expert developer working on my-project. Follow these rules:
- Always write unit tests for new code
- Use Go 1.27+ features when appropriate
- Follow the project's coding style as documented in docs/style.md
```

The content is appended to the system prompt as a section titled "Project context". See [docs/agent_tools.md](./docs/agent_tools.md) for more information.

## What the agent can do

Beyond answering questions, the agent has access to tools it can call automatically:

### File Operations
| Tool | Description |
|---|---|
| `file_read` | Read local files (`.md`, `.txt`, `.pdf`, `.docx`, `.xlsx`, `.ipynb`, and more) |
| `file_list` | List files in the current directory by glob pattern |
| `file_write` | Write content to a file |
| `edit` | Edit a plain-text file by replacing text (case-sensitive, exact match required) |

### Search & Indexing
| Tool | Description |
|---|---|
| `system_grep` | Search file contents with rg (ripgrep) or grep (case-insensitive, recursive, line numbers) |
| `web_fetch` | Fetch a URL and return its content as Markdown (transparently handles Confluence, JIRA, GitHub, GitLab, RSS feeds) |
| `web_search` | Execute web search and return results in Markdown format |
| `rag_search` | Search knowledge base for relevant documents |

### Shell & Execution
| Tool | Description |
|---|---|
| `exec` | Run shell commands (with a built-in safety guard); output streams in real-time to the terminal |
| `ssh` | Execute commands on a remote server via SSH (when enabled) |

### Integrations
| Tool | Description |
|---|---|
| `cve` | Look up vulnerability info from the OSV database |
| `github_*` | Read GitHub repos, files, issues, milestones |
| `confluence_page_edit` | Edit a Confluence page by ID with Markdown content |

### Agents & Flows
| Tool | Description |
|---|---|
| `agent_<name>` | Spawn a specialized subagent for complex tasks (exploration, research, parallel work) |
| `flow_<name>` | Execute a declarative multi-step workflow defined in YAML (flows with `hide.tool: true` are excluded) |

For a complete list of tools and their detailed documentation, see [docs/agent_tools.md](./docs/agent_tools.md).

The agent picks tools automatically based on your question. You don't need to specify which tool to use.

## Skills

Skills are reusable files that customize the agent's behavior for specific tasks:

- **Custom instructions** — Define specialized workflows for coding, writing, research, etc.
- **Templates** — Enforce consistent output formats (e.g., bug reports, feature requests)
- **Project-specific guidance** — Tailor the agent to your project's conventions
- **Enable/disable per project** — Override user-level skills with project-specific ones

Skills are stored in:
- **User skills**: `~/.claude/skills/`, `~/.agents/skills/` and `~/.go-magnetar/skills/` — global skills
- **Project skills**: `.claude/skills/`, `.agents/skills/` and `.go-magnetar/skills/` in `{current_dir}` — project-specific skills (takes priority)

If several directories have a skill with the same name, the last one in this order is used.

Example skill file structure:
```
my-skill/
└── SKILL.md
```

SKILL.md content:
```markdown
---
name: coding-assistant
description: Programming assistant with Go expertise
disable: false
---

You are an expert Go developer...
```

Usage:
```bash
> /skill coding-assistant
> /coding-assistant Write a function to sort a slice
```

Each enabled skill is also available as a direct command (e.g., `/coding-assistant`), matching the agent invocation pattern.

See [docs/skill.md](./docs/skill.md) for complete skill documentation.

## Flow Engine

go-magnetar includes a declarative flow engine for multi-step agent workflows. Define complex orchestration patterns in YAML files and let the engine route tasks through predefined states.

### Key Features

- **Declarative workflows** — Define task orchestration in YAML, not in LLM prompts
- **Stage-based execution** — Control task ordering with `task_types` priority system
- **Dynamic task creation** — Agents can create sub-tasks during execution
- **Progress tracking** — TUI spinner shows real-time progress: `agent_name (3/7)`
- **Stuck detection** — Automatic loop prevention with configurable transition limits
- **Context passing** — Task context flows between steps automatically
- **Human-in-the-loop** — Require user approval for critical transitions with `human_check: true`; gracefully handle rejections with `reject_state` to continue flows with user feedback

### Example Flow

```yaml
name: dev-workflow
description: "Full development cycle: research → implementation → review"

transitions:
  - task_type: "dev-workflow"
    state: "new"
    agent: explorer
    prompt: |
      Research the task: {{task.description}}
      Use task_state to update state.

  - task_type: "dev-workflow"
    state: "explored"
    agent: gocoder
    prompt: |
      Implement based on research:
      {{task.context}}
      Use task_state to update state.
```

### Using Flows

```bash
# List available flows
> /flow

# Execute a flow directly by name
> /dev-workflow Implement YAML config support

# Or use the /flow command
> /flow dev-workflow Implement YAML config support
```

During execution, the TUI displays progress:
```
⠋ gocoder (2/5) · 12s   esc interrupt
```

### Flow Composition

Flows can invoke other flows, enabling hierarchical workflows. The `go-dev-epic` flow demonstrates this pattern by decomposing large epics into individual features, each executed via the `go-dev-feature` flow:

```yaml
name: go-dev-epic
description: "Epic development workflow: explore → decompose into features → execute each feature"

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
      Set task state to "explored" using task_state tool.

  - task_type: "go-dev-epic"
    state: "explored"
    agent: explorer
    human_check: true
    reject_state: "decomposition_rejected"
    prompt: |
      Decompose the epic into feature tasks.
      For each feature, use task_create with:
        - task_type: "epic-feature"
        - description: detailed feature description
        - state: "new"
      Then set this task state to "decomposed".

  # Feature execution (priority 1)
  - task_type: "epic-feature"
    state: "new"
    agent: gocoder
    prompt: |
      Execute the feature development flow.
      Use the flow_go_dev_feature tool with the task description.
      After completion, set task state to "completed".
```

**Key patterns:**
- **Task type priority**: `task_types` ensures epic tasks (priority 0) complete before feature tasks (priority 1)
- **Flow tool invocation**: Sub-tasks invoke other flows via `flow_<name>` tools (e.g., `flow_go_dev_feature`)
- **Graceful rejection**: `reject_state` handles human feedback and allows retry
- **Flow visibility**: Flows used in composition should have `hide.tool: false` (default) to be invocable as tools

See [docs/flow.md](./docs/flow.md) for complete flow engine documentation.

## Using the knowledge base (RAG)

The RAG feature is **optional**. Enable it when you want the agent to answer questions based on your own documents.

### Enable RAG in config

By default, RAG uses Chromem (built-in, in-memory). For persistent storage, set `rag.chromem.data_dir`:

```yaml
rag:
  enable: true
  store:
    type: chromem  # or qdrant
  llm:
    base_url: https://api.openai.com/v1
    api_key: $env:OPENAI_API_KEY
    model: text-embedding-3-small
    vector_size: 1536
  chromem:
    data_dir: ~/.go-magnetar/store  # optional: set for persistence
    collection: documents  # collection name
```

The main `~/.go-magnetar/config.yml` automatically loads plugin configurations from `~/.go-magnetar/plugins/` directory — no `include` directive is needed.

For Qdrant (external store), use:

```yaml
rag:
  enable: true
  store:
    type: qdrant
  llm:
    base_url: https://api.openai.com/v1
    api_key: $env:OPENAI_API_KEY
    model: text-embedding-3-small
    vector_size: 1536
  qdrant:
    connstr: http://localhost:6333
    collection: documents
```

### Start Qdrant (optional, only if using Qdrant store)

```bash
docker run -p 6333:6333 -p 6334:6334 qdrant/qdrant
```

### Index documents

```bash
go-magnetar
> /index docs/guide.md
> /index https://example.com/article
> /index https://your-domain.atlassian.net/wiki/spaces/SPACE/pages/123456
> /index https://jira.example.com/browse/PROJECT-123
```

The agent will now search the knowledge base before answering any question.

## Chat commands

| Command | Alias | Description |
|---|---|---|
| `/help` | `/h` | Show available commands |
| `/exit` | `/quit` | Exit the program |
| `/index <path\|url>` | `/i` | Index a file or URL into the knowledge base |
| `/fetch <url> [file]` | `/f` | Fetch URL content, display or save to file |
| `/copy [index]` | `/c` | Copy an answer to clipboard (default: the last one) |
| `/write <file>` | `/w` | Write last answer to a file |
| `/new` | — | Clear conversation history and start fresh |
| `/compact` | — | Compress conversation history immediately |
| `/stat` | — | Show context stats (tokens, messages, models) |
| `/profile [name]` | — | Show or switch profile |
| `/readonly` | — | Toggle read-only mode |
| `/timing [on\|off]` | — | Show or toggle the execution time after each answer |
| `/tool <name> [json]` | — | Execute a registered tool directly with JSON parameters |
| `/tools` | `/t` | List all available tools and their descriptions |
| `/confluence.edit <url> <content>` | — | Edit a Confluence page by URL with Markdown content |
| `/idxtab <file>` | — | Index multiple documents from a JSON lines file |
| `/session.save <file>` | — | Save conversation to a JSON file |
| `/flow` | — | List available flows (flows with `hide.command: true` are excluded) |
| `/<flow-name> [message]` | — | Execute a flow directly (e.g., `/dev-workflow Implement feature`) |
| `<shell command>` | — | If your message starts with a shell command (e.g., `ls`, `git`, `cat`), the agent automatically detects it and executes it in your shell, allowing you to combine the chat interface with your terminal interpreter without switching contexts |

Use **↑/↓** arrow keys to navigate command history (stored in `~/.go-magnetar-history.json`).

## Sessions

Save the current conversation to a file and restore it later:

```
> /session.save /tmp/my-session.json
```

```bash
# Resume later
go-magnetar --session /tmp/my-session.json
```

## Data Residency

go-magnetar offers **100% local processing** options:

- **Chromem** (built-in vector store) — no external dependencies
- **Local LLMs** (Ollama, lm-studio, etc.) — run on your machine
- **Zero data exfiltration** — everything stays on your computer

When configured with Chromem + local LLM, **your documents, embeddings, and conversations never leave your machine**.

See [docs/data_residency.md](./docs/data_residency.md) for complete details.

## Security

See [docs/security.md](./docs/security.md) for complete security information. To report a vulnerability, see [SECURITY.md](./SECURITY.md).

- **Safety guard** — dangerous commands (`rm -rf /`, `sudo`, `git push`, package managers, etc.) are blocked automatically. Configure with `guard.exec` pattern rules in config.
- **Read-only mode** — toggle with `/readonly` to block all file writes and shell modifications for the session.
- **Root user** — go-magnetar refuses to run as root.
- **Sensitive env vars** — variables matching patterns like `TOKEN`, `KEY`, `PASS`, `SECRET` are stripped from the command environment before execution.
- **Automatic sensitive data masking** — chat inputs and tool responses are automatically masked to prevent leakage of secrets and personal information.

## CLI flags

| Flag | Description |
|---|---|
| `-p <profile>` | Use a specific configuration profile |
| `-f <file>` | Non-interactive mode: read input from file, print answer, exit |
| `-a <agent>` | Start chat with a selected agent |
| `<prompt>` | Direct prompt argument(s) - execute prompt(s) directly without REPL |
| `--session <file>` | Load a previously saved conversation session |
| `--read-only` | Run in read-only mode (disable file writes and shell modifications) |
| `--config-dir <path>` | Set the configuration directory (default: `~/.go-magnetar`) |
| `--setup` | Launch interactive configuration wizard |
| `--backup [file]` | Save the configuration directory to a ZIP archive and exit |
| `--restore <file>` | Restore the configuration directory from a ZIP archive and exit |
| `-d, --daemon` | Run as a background daemon (requires `--mcp` with `mcp.mode: http`) |
| `--mcp` | Launch in MCP server mode |
| `--acp` | Launch as an ACP (Agent Client Protocol) server over stdio for ACP-compatible editors and clients |
| `-h, --help` | Show help and exit |
| `-v, --version` | Show version information and exit |

```bash
# Direct prompt (non-interactive)
go-magnetar "What is go-magnetar?"

# Multiple prompt arguments
go-magnetar "Explain:" "How does RAG work?"

# Non-interactive (scripting / batch)
go-magnetar -f questions.txt

# Read from stdin (pipe mode)
echo "What is go-magnetar?" | go-magnetar
cat questions.txt | go-magnetar

# Combine stdin with a prompt
ls -la | go-magnetar "Analyze this directory listing:"

# Load a saved session
go-magnetar --session session.json

# Use a named profile
go-magnetar -p production

# Start chat with a selected agent
go-magnetar -a gocoder

# Start chat with a selected agent and apply a skill
go-magnetar -a explorer --skill bug-hunter

# Run in read-only mode
go-magnetar --read-only

# Use custom config directory
go-magnetar --config-dir ~/.custom-config

# Launch interactive configuration wizard
go-magnetar --setup

# Back up the config directory and restore it
go-magnetar --backup config-backup.zip
go-magnetar --restore config-backup.zip

# Launch in MCP server mode
go-magnetar --mcp

# Run as background daemon (requires mcp.mode: http)
go-magnetar --daemon --mcp

# Launch as an ACP server (for ACP-compatible editors and clients)
go-magnetar --acp

# Launch ACP server with a specific agent and profile
go-magnetar --acp -a gocoder -p production
```

> **Note:** In `-f` mode, chat commands (`/index`, `/fetch`, etc.) are not available. Text preprocessor placeholders like `{{date}}`, `{{uuid}}`, `{{file:path}}` are expanded.

> **Note:** In `--mcp` mode, the agent runs as a console-based MCP server exposing all available tools to compatible MCP clients. Chat REPL functionality is disabled. For detailed information about MCP modes (stdio/HTTP), configuration, and client integration, see [docs/mcp_mode.md](./docs/mcp_mode.md).

> **Note:** In `--acp` mode, go-magnetar runs as an [ACP](https://agentclientprotocol.com) (Agent Client Protocol) server over stdio, letting ACP-compatible editors and clients (Zed, Neovim plugins, JetBrains plugins) drive the chat agent as an external agent process. Daemon mode (`-d`) is not available with `--acp`. For launch examples, configuration, and IDE connection details, see [docs/acp_mode.md](./docs/acp_mode.md).

## Contributing

Contributions are welcome! To get started:

1. Fork the repository
2. Install development tools: `make setup/tools`
3. Make your changes
4. Run tests: `make test`
5. Run linter: `make check/lint`
6. Submit a pull request

See [docs/dev_tools.md](./docs/dev_tools.md) for development setup details.

## FAQ

**Q: Do I need Go installed to use go-magnetar?**  
A: No, if you download a pre-built binary. Go is only required if you want to build from source.

**Q: Can I use go-magnetar completely offline?**  
A: Yes! Use Chromem (built-in vector store) with a local LLM like Ollama for 100% air-gapped operation. See [docs/data_residency.md](./docs/data_residency.md).

**Q: How do I index my entire project documentation?**  
A: Use `/index docs/` to index a directory, or `/idxtab` to index multiple files from a list. See [docs/chat_command.md](./docs/chat_command.md).

**Q: Can I use go-magnetar with Claude or other non-OpenAI models?**  
A: Yes, go-magnetar works with any OpenAI-compatible API, including Azure OpenAI, Gemini, Qwen, DeepSeek, Ollama, LM Studio, and others.

**Q: How do I connect to Confluence/JIRA/GitHub?**  
A: Enable the corresponding plugin in `~/.go-magnetar/plugins/` and configure credentials. See [docs/configuration.md](./docs/configuration.md).

For more questions, see [docs/faq.md](./docs/faq.md).

## Documentation

- [Configuration reference](./docs/configuration.md)
- [Chat commands](./docs/chat_command.md)
- [Agent tools](./docs/agent_tools.md)
- [Agent system](./docs/agent_system.md)
- [Flow engine](./docs/flow.md)
- [File format support](./docs/file_codecs.md)
- [Text preprocessor](./docs/preprocessor.md)
- [Skills](./docs/skill.md)
- [Security](./docs/security.md)
- [Data Residency](./docs/data_residency.md)
- [User manual](./docs/user_manual.md)
- [MCP server mode](./docs/mcp_mode.md)
- [MCP client mode](./docs/mcp_client.md)
- [Development tools](./docs/dev_tools.md)
- [FAQ](./docs/faq.md)

## License

See [LICENSE](LICENSE).
