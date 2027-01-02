# CLI Reference

go-magnetar provides a unified CLI interface with the following flags:

## Flags

| Flag | Description |
|---|---|
| `-p, --profile <name>` | Use a specific configuration profile. Overrides the profile specified in the config file. Exits with an error if the config has no profile with that name. |
| `--skill <name>` | Apply a skill at startup. Loads and activates the specified skill before processing input. |
| `-f, --file <path>` | Non-interactive mode: read input from file (or stdin if `-`), send to agent, print answer, and exit. Chat commands are not available in this mode. |
| `-a, --agent <agent>` | Start chat with a selected agent. |
| `--session <path>` | Load a previously saved conversation session from a JSON file. |
| `--read-only` | Run in read-only mode. Disables file write operations and shell modifications. |
| `--audit-log` | Enable audit logging to file. Creates a timestamped log file in `<config-dir>/logs/` with all agent output. |
| `--config-dir <path>` | Set the configuration directory. Default: `~/.go-magnetar`. Can also be set via `MAGNETAR_CONFIG_DIR` environment variable. |
| `--setup` | Launch interactive configuration wizard. Guides through setting up LLM API key, base URL, and model with API connectivity testing. See [Configuration Wizard](#configuration-wizard). |
| `--backup [file]` | Save the configuration directory to a ZIP archive and exit. Without a file name, creates a timestamped archive in the current directory. See [Backup and Restore](#backup-and-restore). |
| `--restore <file>` | Restore the configuration directory from a ZIP archive and exit. See [Backup and Restore](#backup-and-restore). |
| `<prompt>` | Direct prompt argument(s). When provided, runs in non-interactive mode and executes the prompt(s) as input. Multiple arguments are joined with newlines. |
| `-d, --daemon` | Run as a background daemon. Requires `--mcp` with `mcp.mode: http` configuration. Starts go-magnetar in detached mode, suitable for long-running server processes. Not available with `--acp` (stdio-only transport). |
| `--mcp` | Launch in MCP (Model Context Protocol) server mode. For detailed configuration options (stdio/HTTP modes) and usage examples, see [docs/mcp_mode.md](./mcp_mode.md). |
| `--acp` | Launch in ACP (Agent Client Protocol) server mode. Sessions use the agent selected with `-a/--agent`. Stdio transport only. For configuration and IDE connection examples, see [docs/acp_mode.md](./acp_mode.md). |
| `--no-stream` | Disable streaming in TUI. By default, the TUI streams responses in real-time. When this flag is set, responses are displayed only after completion. |
| `-h, --help` | Show help and exit. |
| `-v, --version` | Show version information and exit. |

## Usage Examples

```bash
# Interactive REPL
go-magnetar

# Use a specific configuration profile
go-magnetar -p production

# Apply a skill at startup
go-magnetar --skill dev-docs

# Non-interactive mode (scripting / batch)
go-magnetar -f questions.txt

# Apply skill and process file
go-magnetar --skill dev-docs -f questions.txt

# Read from stdin
echo "What is go-magnetar?" | go-magnetar -f -
cat questions.txt | go-magnetar -f -

# Load a saved session
go-magnetar --session session.json

# Run in read-only mode
go-magnetar --read-only

# Enable audit logging
go-magnetar --audit-log

# Combine audit logging with other flags
go-magnetar -p production --audit-log

# Launch interactive configuration wizard
go-magnetar --setup

# Launch in MCP server mode
go-magnetar --mcp

# Run as a background daemon (requires mcp.mode: http in config)
go-magnetar --daemon --mcp

# Direct prompt in daemon mode (requires mcp.mode: http in config)
go-magnetar --daemon --mcp "What is go-magnetar?"

# Launch in ACP server mode (stdio)
go-magnetar --acp

# ACP mode with a specific agent
go-magnetar -a gocoder --acp

# Combined flags
go-magnetar -p production --read-only

# Disable streaming in TUI
go-magnetar --no-stream

# Use custom config directory
go-magnetar --config-dir /custom/path

# Set config directory via environment variable
export MAGNETAR_CONFIG_DIR=/custom/path
go-magnetar

# Back up the config directory
go-magnetar --backup config-backup.zip

# Restore the config directory from a backup
go-magnetar --restore config-backup.zip

# Direct prompt arguments
go-magnetar "What is go-magnetar?"

# Multiple prompt arguments
go-magnetar "Explain the following concept:" "How does RAG work?"

# Combine with other flags
go-magnetar -p production "What is the default model?"

# Start chat with a selected agent
go-magnetar -a gocoder

# Start chat with a selected agent and apply a skill
go-magnetar -a gocoder --skill dev-docs

# Start chat with a selected agent and use a specific profile
go-magnetar -a review -p production
```

## Direct Prompt Arguments

You can pass prompts directly as command-line arguments without using files or stdin. This is useful for quick one-liners or scripting:

```bash
# Single prompt
go-magnetar "What is go-magnetar?"

# Multiple prompts (joined with newlines)
go-magnetar "Explain the following concept:" "How does RAG work?"

# Combine with flags
go-magnetar -p production "What is the default model?"
```

Multiple arguments are joined with newlines and processed as a single input. This mode is non-interactive and behaves similarly to `-f` mode.

## Non-Interactive Mode

When using `-f` or `--file`, the program reads the input file (or stdin if `-`), sends it to the agent, prints the answer, and exits. Text preprocessor placeholders like `{{date}}`, `{{uuid}}`, `{{file:path}}` are expanded, but chat commands (e.g., `/index`, `/fetch`) are not available.

## Reading from stdin

Pipe commands to go-magnetar for processing:

```bash
echo "What is go-magnetar?" | go-magnetar
cat questions.txt | go-magnetar

# Combine stdin with a prompt (stdin comes before prompt)
ls -la | go-magnetar "Analyze this directory listing:"
```

**Note:** When using pipe mode, the content from stdin is combined with any direct prompt arguments. The stdin content appears first, followed by the prompt(s).

## Configuration Profiles

Profiles allow you to maintain multiple configurations (e.g., `default`, `production`, `development`) in a single config file. Use `-p` to select a profile:

```yaml
profiles:
  default:
    llm:
      model: gpt-4o
  production:
    llm:
      model: gpt-4o-2024-08-06
```

```bash
go-magnetar -p production
```

## Configuration Directory

The configuration directory is where go-magnetar stores its configuration files, skills, and agents. By default, it uses `~/.go-magnetar`, but you can customize it with the `--config-dir` flag or the `MAGNETAR_CONFIG_DIR` environment variable.

```bash
# Use custom config directory
go-magnetar --config-dir /custom/path

# Set via environment variable
export MAGNETAR_CONFIG_DIR=/custom/path
go-magnetar
```

All paths for config files, skills, and agents are relative to the configured directory.

## Backup and Restore

`--backup` saves the configuration directory to a ZIP archive, and `--restore` extracts such an archive into it. Both exit without starting the agent and respect `--config-dir` and `MAGNETAR_CONFIG_DIR`. Archive paths can be absolute or relative to the current directory.

```bash
# Create go-magnetar-backup-<timestamp>.zip in the current directory
go-magnetar --backup

# Choose the archive name
go-magnetar --backup config-backup.zip

# Restore from an archive
go-magnetar --restore config-backup.zip

# Use a custom config directory
go-magnetar --config-dir /custom/path --backup custom-backup.zip
go-magnetar --config-dir /custom/path --restore custom-backup.zip
```

Backup:

- The archive contains everything in the directory, which can include API keys, so it is created with mode `0600`.
- An existing file is never overwritten.
- The directory must contain `config.yml`.
- Linked files are saved as regular files. Links to directories, broken links and special files are skipped with a warning.
- The vector store is included only if it is inside the directory. `rag.chromem.data_dir` defaults to `~/.go-magnetar/store`, regardless of `--config-dir`.

Restore:

- The whole archive is checked first: it must be a valid ZIP with `config.yml` at the top level, and without links or paths outside the directory. If a check fails, nothing is changed.
- Files that will be overwritten are listed in a warning on stderr. There is no confirmation prompt.
- Files that aren't in the archive are kept.

## Sessions

Save conversations to JSON files and restore them later:

```bash
# In REPL
> /session.save /tmp/my-session.json

# Restore later
go-magnetar --session /tmp/my-session.json
```

## Read-Only Mode

When the system is in read-only mode, **NO modification operations are allowed** — all such commands and tool calls are automatically rejected.

## Audit Logging

The `--audit-log` flag enables comprehensive audit logging of all agent output to a timestamped file. This is useful for compliance, debugging, and maintaining a record of agent interactions.

### How It Works

When audit logging is enabled:

1. A `logs/` directory is created under the configuration directory (if it doesn't exist)
2. All agent output is written to a log file with a timestamp in the filename
3. Output is duplicated to both the terminal/TUI and the log file using a multi-printer
4. Works in both interactive and non-interactive modes

### Log File Location

Log files are stored at:

```
<config-dir>/logs/log-YYYY-MM-DD-HH-MM.log
```

For example:
- Default config: `~/.go-magnetar/logs/log-2025-07-15-14-30.log`
- Custom config: `/custom/path/logs/log-2025-07-15-14-30.log`

### Usage Examples

```bash
# Enable audit logging in interactive mode
go-magnetar --audit-log

# Enable audit logging in non-interactive mode
go-magnetar --audit-log -f input.txt

# Combine with profile selection
go-magnetar -p production --audit-log

# Use with custom config directory
go-magnetar --config-dir /custom/path --audit-log
```

### What Gets Logged

The audit log captures all agent output, including:
- User prompts and queries
- Agent responses and explanations
- Tool calls and their results
- Error messages and warnings
- System messages and status updates

This provides a complete record of the agent's activity for review and analysis.

## Skills

Skills allow you to customize the agent's behavior by applying specialized instructions at startup. Skills are loaded from these directories:
- **User skills**: `~/.claude/skills/`, `~/.agents/skills/` and `<config-dir>/skills/` — global skills
- **Project skills**: `.claude/skills/`, `.agents/skills/` and `.go-magnetar/skills/` in `{current_dir}` — project-specific skills (takes priority)

If several directories have a skill with the same name, the last one in this order is used.

### Apply Skill at Startup

Use the `--skill` flag to apply a skill immediately when starting the agent:

```bash
# Apply skill in interactive mode
go-magnetar --skill dev-docs

# Apply skill in non-interactive mode
go-magnetar --skill dev-docs -f input.txt

# Combine with profile selection
go-magnetar -p production --skill dev-docs -f input.txt

# Combine with custom config directory
go-magnetar --config-dir /custom/path --skill dev-docs
```

## Configuration Wizard

The `--setup` flag launches an interactive wizard that guides you through setting up your LLM configuration:

```bash
go-magnetar --setup
```

### What the Wizard Does

1. **Loads existing configuration** from `<config-dir>/config.yml` (creates defaults if the file doesn't exist)
2. **Prompts for LLM settings** interactively:
   - **API key** — current value is masked (e.g., `****abcd`); press Enter to keep the existing value
   - **Base URL** — defaults to `https://api.openai.com/v1`; press Enter to keep the current value
   - **Model** — defaults to `gpt-4o`; press Enter to keep the current value
3. **Tests API connectivity** by making a minimal chat completion request to verify your credentials work
4. **Offers to set up the GitHub and GitLab plugins** when `GITHUB_TOKEN` or `GITLAB_TOKEN` is set. `y` writes an enabled `plugins/github.yml` or `plugins/gitlab.yml` that refers to the variable, not the token itself. For GitLab, the wizard also asks for the base URL; an empty one changes nothing
5. **Saves the updated configuration** back to `config.yml`

### Behavior

- **Fresh installs**: If no config file exists, the wizard creates one with sensible defaults
- **Existing configs**: Current values are shown in brackets; pressing Enter preserves them
- **Preserves other settings**: All other configuration sections (RAG, SSH, GitLab, GitHub, IMAP, MCP, ACP, guard, etc.) are preserved unchanged during the load/modify/save cycle, unless you answer `y` in step 4. Other profiles and your comments stay as well
- **Active profile**: The wizard sets `profile` to `default`, so go-magnetar uses the settings you have just tested
- **API test failure**: If the connectivity test fails, you're warned and can choose to save anyway or retry
- **Exit status**: The wizard exits with status 0 only when the API connectivity test succeeded; if the configuration was saved but never verified, it exits non-zero (`ErrSetupNotVerified`). ACP terminal-auth clients rely on this: exit status zero signals a successful setup (see [ACP server mode](./acp_mode.md#protocol-capabilities-and-limitations))
- **File permissions**: Config file is saved with `0600` permissions for security
- **Cross-platform**: Uses `filepath.Join` for path construction, works on all supported platforms
- **ACP terminal auth**: In ACP mode the wizard doubles as the terminal authentication flow — clients launch `go-magnetar --acp --setup` when the agent reports `AUTH_REQUIRED` (no LLM API key configured)

### Example Session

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

### Combining with Other Flags

```bash
# Configure a specific profile's config directory
go-magnetar --setup --config-dir /custom/path
```

> **Note:** The wizard configures the `default` profile in `config.yml`. To configure additional profiles, edit the config file manually. See [docs/configuration.md](./docs/configuration.md) for the full configuration reference.

## MCP Server Mode

When launching with the `--mcp` flag, go-magnetar starts a Model Context Protocol (MCP) server. For detailed information about MCP modes (stdio/HTTP), configuration, and client integration, see [docs/mcp_mode.md](./mcp_mode.md).

## ACP Server Mode

When launching with the `--acp` flag, go-magnetar starts an Agent Client Protocol (ACP) server for ACP-compatible editors and clients. Stdout carries only JSON-RPC protocol messages. The only transport is stdio (newline-delimited JSON-RPC 2.0 on stdin/stdout). The server supports ACP terminal authentication: while no LLM API key is configured, session creation returns `AUTH_REQUIRED` and capable clients run the `--setup` wizard in a terminal. For configuration (`acp.session.max_sessions`), authentication and IDE connection examples, see [docs/acp_mode.md](./acp_mode.md).
