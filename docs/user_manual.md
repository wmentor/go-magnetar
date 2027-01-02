# go-magnetar User Manual

## Description

go-magnetar is an AI-powered development environment with an integrated knowledge base, customizable skills, and a multi-agent architecture. A single standalone binary with everything included — no dependencies to install. Just download, run, and start chatting with any OpenAI-compatible LLM, execute shell commands, index documents and web pages into a local vector database, and get answers grounded in your own content. Spawn specialized subagents for coding, review, security scanning, and research. Connect to Confluence, JIRA, GitHub, and GitLab. Extend capabilities via MCP — use go-magnetar as an MCP server to expose your tools to other applications, or connect to external MCP servers as a client. Send notifications via Telegram, Slack, or SMTP.

## What it does

- **Chat** — interactive REPL with multi-turn conversation and automatic context compaction
- **Shell** — execute shell commands directly without LLM in the same line as your chat message (e.g., `ls -la`, `git status`, `cat file.txt`)
- **Index** — `/index <file|url>` adds documents to your RAG knowledge base; documents become immediately available to the AI agent for answering questions
- **Skills** — customize agent behavior with reusable skill files for specialized tasks
- **Subagents** — spawn specialized agents for complex tasks (exploration, research, parallel work)
- **Flows** — declarative [workflows](./flow.md) defined in YAML that let you build execution graphs of any complexity: orchestrate agents through predefined states with stage-based execution, dynamic task creation, and deterministic routing.
- **Integrations** — Confluence, JIRA, GitHub, GitLab (all optional, disabled by default); when enabled, simply provide a URL to a page or resource, and the system automatically detects the platform and fetches the content as markdown for AI agent
- **Smart reading** - Transparent read a wide range of file formats (`.md`, `.txt`, `.csv`, `.tsv`, `.docx`, `.pdf`, `.pages`, `.odt`, `.pptx`, `.xlsx`, `.html`, `.eml`, `.epub`, `.numbers`, `.ipynb`, `.key`) and convert into markdown. For a complete list of supported formats and their available modes, see [file_codecs.md](file_codecs.md).
- **MCP support** — go-magnetar works both as an MCP (Model Context Protocol) server and as an MCP client: expose your tools to other MCP-compatible applications, or connect to external MCP servers to extend the agent with third-party capabilities; see [docs/mcp_mode.md](./mcp_mode.md) (server) and [docs/mcp_client.md](./mcp_client.md) (client) for complete documentation
- **ACP support** — run go-magnetar as an [ACP](https://agentclientprotocol.com) (Agent Client Protocol) server (`go-magnetar --acp`), letting ACP-compatible editors and clients (Zed, Neovim plugins, JetBrains plugins) drive the chat agent as an external agent process over stdio; see [acp_mode.md](./acp_mode.md) for launch examples and configuration
- **Notifications** — send informational messages via SMTP, Telegram, and Slack

## Skills

Skills are reusable files that customize the agent's behavior for specific tasks:

### What are Skills?

Skills are Markdown files that contain specialized instructions, templates, and workflows for the agent. They allow you to:

- **Define custom instructions** — Teach the agent specialized knowledge or workflows ( coding, writing, research, etc.)
- **Enforce output formats** — Use templates to ensure consistent issue reports, documentation, etc.
- **Project-specific customization** — Override user-level skills with project-specific behavior
- **Toggle per session** — Enable/disable skills as needed

### Where are Skills Stored?

Skills are loaded from these directories:

- **User skills**: `~/.claude/skills/`, `~/.agents/skills/` and `~/.go-magnetar/skills/` — global skills available across all projects
- **Project skills**: `.claude/skills/`, `.agents/skills/` and `.go-magnetar/skills/` in `{current_dir}` — project-specific skills (takes priority)

If several directories have a skill with the same name, the last one in this order is used.

### Skill Format

Each skill is stored in a directory containing a `SKILL.md` file:

```
my-skill/
└── SKILL.md
```

SKILL.md content structure:
```markdown
---
name: skill-name
description: Brief description
disable: false
---

[Skill content goes here]
```

### Using Skills

Activate a skill using the `/skill` command:

```bash
> /skill coding-assistant
```

The skill content is injected into the conversation as synthetic tool call messages, making the LLM treat it as a tool result it retrieved itself. This produces more reliable adherence to skill instructions than plain text injection.

### Skill Priority

Project skills always override user skills when a conflict occurs. If the same skill exists in both locations, the project-level skill takes precedence.

> **Note:** Skills currently only support the `SKILL.md` file. Supporting files and scripts will be added in future releases.

See [docs/skill.md](./skill.md) for complete skill documentation.

## Requirements

- Go 1.27.5
- API key for any OpenAI-compatible provider (for LLM, embedding model, and optionally for web content cleaning)

**Note for Windows users:** To run go-magnetar on MS Windows, you need either [WSL](https://learn.microsoft.com/en-us/windows/wsl/install) (Windows Subsystem for Linux) or [Cygwin](https://www.cygwin.com/). go-magnetar is built for Unix-like environments and requires these compatibility layers for native Windows execution.

### Vector Stores

go-magnetar supports two vector storage backends:

#### Chromem (default)

- **Built-in**: No external dependencies required
- **In-memory by default**: Store exists only during session (when `rag.chromem.data_dir` is empty)
- **Persistent mode**: Set `rag.chromem.data_dir` to persist vectors to disk
- **Use case**: Local development, testing, edge deployments

#### Qdrant (external)

- **External server**: Requires running Qdrant container
- **Full persistence**: Automatic disk persistence with advanced filtering
- **Use case**: Production, large-scale deployments

Switch between stores via config:
```yaml
rag:
  store:
    type: chromem  # or qdrant
```

See [docs/architecture.md](./architecture.md) for vector store architecture details.

## Quick Start

### 1. Build the Binary

```bash
make build
```

The binary will be placed at `bin/go-magnetar`.

### 2. Configuration

**Option A — Interactive wizard (recommended):**

```bash
./bin/go-magnetar --setup
```

The wizard guides you through setting up your LLM API key, base URL, and model. It tests the API connection before saving.

**Option B — Manual configuration:**

See [configuration.md](./configuration.md) for complete configuration options.

### 3. Index Documents

```bash
./bin/go-magnetar
> /index docs/guide.md

# From URL (web page)
> /index https://example.com/article

# From Confluence URL
> /index https://your-domain.atlassian.net/wiki/spaces/SPACE/pages/123456

# From JIRA issue URL
> /index https://jira.example.com/browse/PROJECT-123

# From GitLab merge request URL
> /index https://gitlab.example.com/namespace/project/-/merge_requests/123

# From GitHub URL (repository, file, or tree)
> /index https://github.com/owner/repo
```

> Web pages are cleaned of ads and navigation, then processed through readability extraction and converted to Markdown before being indexed. Confluence pages are also indexed via the `confluence` block. JIRA issues are indexed via the `jira` block.

### 4. Fetch Content from URLs

The `/fetch` command retrieves content from URLs, cleans HTML, and displays it in the terminal:

```bash
./bin/go-magnetar
> /fetch https://example.com/article

# Save to file
> /fetch https://example.com/article output.md
```

The command cleans HTML content and converts it to Markdown. If a filename is provided, the content is saved to that file; otherwise, it's displayed in the terminal (using `less` if available).

### 5. Ask Questions

```bash
./bin/go-magnetar
```

```
> What is go-magnetar?
go-magnetar is a RAG-based knowledge base tool...

> What commands does it support?
It supports the /index and /fetch commands and chat commands like /help, /exit...

> ^D
```

## CLI

Configuration file is always loaded from `~/.go-magnetar/config.yml` or a custom directory set via `--config-dir` flag or `MAGNETAR_CONFIG_DIR` environment variable.

### `-p/--profile` — select configuration profile

```
go-magnetar -p <profile_name>
```

The `-p` flag overrides the profile specified in the configuration file. This allows switching between different configurations (e.g., `default`, `production`, `development`) without modifying the config file. If the config has no profile with that name, go-magnetar prints an error and exits.

### `-f/--file` — non-interactive mode

```
go-magnetar -f <input-file>
```

Reads input from the specified file, sends it to the agent, prints the answer, and exits. This mode is useful for scripting and batch processing.

> **Note:** In `-f/--file` mode, text preprocessors are applied but chat commands (e.g., `/readonly`, `/fetch`, `/index`) are not available. The text preprocessor expands placeholders like `{{home}}`, `{{uuid}}`, `{{date}}`, `{{now}}`, and `{{file:filename}}`.

### `-a/--agent` — start chat with a selected agent

```
go-magnetar -a <agent>
```

Starts the interactive chat with a selected agent. Available agents: `generic`, `review`, `gocoder`, `docs_writer`, `security_scanner`, `unix_cli_ux_auditor`, `explorer`, `make_issue`, `manager`.

> **Note:** The `-a` flag can be combined with other flags like `-p` (profile) and `--skill` (skill).

### `-d/--daemon` — run as background daemon

```
go-magnetar --daemon --mcp
```

Run go-magnetar as a background daemon in detached mode. This is useful for long-running server processes.

> **Note:** Daemon mode is only available for MCP servers running over HTTP/HTTPS. Use `--daemon --mcp` with `mcp.mode: http`. ACP mode is stdio-only and cannot run as a daemon. See [mcp_mode.md](./mcp_mode.md) and [acp_mode.md](./acp_mode.md).

### `--acp` — launch in ACP server mode

```
go-magnetar --acp
go-magnetar -a gocoder --acp
```

Launches go-magnetar as an Agent Client Protocol (ACP) server for ACP-compatible editors and clients. Sessions use the agent selected with `-a/--agent`. Stdout carries only JSON-RPC protocol messages. The only transport is stdio (newline-delimited JSON-RPC 2.0 on stdin/stdout). Daemon mode (`-d`) is not available with `--acp`. See [acp_mode.md](./acp_mode.md) for configuration and IDE connection examples.

### `--timing` — print execution time

```
go-magnetar --timing
```

Prints the execution time after every answer (`— Execution time: 1.234s`). The flag only sets the starting value: the `/timing on|off` chat command still turns the display on and off during the session.

### `--config-dir` — set configuration directory

```
go-magnetar --config-dir <path>
```

Set the configuration directory where config files and user skills/agents are stored. Default is `~/.go-magnetar`. Can also be set via `MAGNETAR_CONFIG_DIR` environment variable.

Example:
```bash
# Use custom config directory
go-magnetar --config-dir ~/.custom-config

# Or set via environment variable
export MAGNETAR_CONFIG_DIR=~/.custom-config
go-magnetar
```

### `--setup` — interactive configuration wizard

```
go-magnetar --setup
```

Launches an interactive wizard that guides you through setting up your LLM configuration. The wizard:

- Loads existing configuration from `<config-dir>/config.yml` (creates defaults if the file doesn't exist)
- Prompts for API key, base URL, and model (current values shown in brackets, press Enter to keep)
- Tests API connectivity with a minimal request to verify credentials
- Preserves all other configuration sections (RAG, SSH, GitLab, GitHub, IMAP, MCP, ACP, guard, etc.) unchanged
- Saves the updated configuration with secure file permissions (0600)

Example session:
```
📝 Configuration wizard

Current settings will be shown in brackets.
Press Enter to keep the current value.

API key [****abcd]
Enter API key (or press Enter to keep current): sk-newkey123
Base URL [https://api.openai.com/v1]
Enter base URL (or press Enter to keep current):
Model [gpt-4o]
Enter model name (or press Enter to keep current):

Testing API connection...
✅ API test successful

✅ Configuration saved to /home/user/.go-magnetar/config.yml
```

> **Note:** The wizard configures the `default` profile. To configure additional profiles, edit the config file manually. See [configuration.md](./configuration.md) for the full configuration reference.

### `--backup` / `--restore` — back up and restore the configuration directory

```
go-magnetar --backup [file]
go-magnetar --restore <file>
```

`--backup` saves the configuration directory to a ZIP archive, and `--restore` extracts such an archive into it. Both exit without starting the agent. Without a file name, `--backup` creates a timestamped archive in the current directory. The archive can contain API keys, so store it safely. See [CLI Reference](./cli_reference.md#backup-and-restore) for details.

## Commands

### Interactive chat

```
go-magnetar
```

The REPL reads questions from stdin. Press `Ctrl+D` to exit.

#### Chat commands

See [docs/chat_command.md](./chat_command.md) for complete documentation on chat commands.

#### Text preprocessing

## Text preprocessing

See [preprocessor.md](./preprocessor.md) for a complete reference on text preprocessors and available placeholders.

## Command history

Use **↑/↓** arrows to navigate through previously entered commands. History is persisted in `~/.go-magnetar-history.json` and limited to 200 entries.

### Chat tools

See [docs/agent_tools.md](./agent_tools.md) for a complete list of available tools, search strategy, and search tool call limits.

| Tool | Description |
|---|---|
| `agent` | Spawn a specialized subagent for complex tasks (exploration, research, parallel work) |

## Data Residency

go-magnetar offers **100% local processing** options:

- **Chromem** (built-in vector store) — no external dependencies
- **Local LLMs** (Ollama, lm-studio, etc.) — run on your machine
- **Zero data exfiltration** — everything stays on your computer

When configured with Chromem + local LLM, **your documents, embeddings, and conversations never leave your machine**.

See [docs/data_residency.md](./data_residency.md) for complete details.

## Security restrictions

See [docs/security.md](./security.md) for complete security information.

## Search tool call limit

To prevent infinite loops, each user request is limited to a maximum number of search-related tool calls (`search` + `web_fetch`). The unified `search` tool counts as 1 search call (not 2 separate calls). By default, the limit is 20 calls per request. When the limit is exceeded, an error message is sent to the LLM and no more search tools are invoked for that request.

See [chat_agent_ask.md](./chat_agent_ask.md) for complete documentation on the Ask method, including tool categorization, protection mechanisms, and full algorithm description.



## Chunking

Text is split into overlapping chunks:

- **Paragraph boundaries** — splits on blank lines (`\n\n`).
- **Markdown heading boundaries** — each heading starts a new chunk so section titles stay with their content.
- **Word-boundary snapping** — boundaries are aligned to word edges; no word is ever cut mid-character.
- **UTF-8 safe** — works correctly with Cyrillic, CJK, emoji.

Default values: `size = 512` runes, `overlap = 64` runes (~12.5 %).

## Search Tuning

Four parameters control retrieval quality:

| Parameter | Default | Effect |
|---|---|---|
| `rag.search.limit` | `10` | How many candidate chunks vectore store returns per query |
| `rag.search.threshold` | `0.40` | Minimum cosine similarity; lower = more results but more noise |
| `rag.search.multi_query` | `2` | Extra query reformulations generated by the LLM and searched in parallel. Improves recall when the index uses different phrasing than the user's question |
| `rag.search.dedup_threshold` | `0.95` | Near-duplicate suppression: drops the lower-scoring chunk when two results are too similar. Keeps the context window efficient |

### Recommendations

For a dense, single-topic knowledge base (technical documentation):
- `threshold: 0.40–0.45`, `multi_query: 1–2`, `dedup_threshold: 0.95`

For mixed-topic or large bases:
- `threshold: 0.25–0.35`, `multi_query: 2–3`, `dedup_threshold: 0.92`

To disable the new features (single-query, no dedup):
- `multi_query: 0`, `dedup_threshold: 0`

## Logging

Set `verbose: true` in the config for verbose output.

## Dependencies

See [docs/dependencies.md](./dependencies.md) for a complete list of dependencies.

## License

See [LICENSE](../LICENSE).
