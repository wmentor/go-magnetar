# Configuration

go-magnetar uses YAML configuration files to control all aspects of the application, from LLM settings to plugin configurations.

## Configuration File Location

By default, go-magnetar looks for the configuration file at `~/.go-magnetar/config.yml`. You can specify a custom configuration directory using the `--config-dir` flag or the `MAGNETAR_CONFIG_DIR` environment variable.

### Interactive Configuration Wizard

The easiest way to configure go-magnetar is using the built-in configuration wizard:

```bash
go-magnetar --configure
```

The wizard guides you through setting up your LLM API key, base URL, and model. It tests the API connection before saving, so you'll know immediately if your credentials work. Current values are shown in brackets — press Enter to keep them unchanged. All other configuration sections (RAG, SSH, integrations, etc.) are preserved unchanged. See [CLI Reference](./cli_reference.md#configuration-wizard) for a detailed walkthrough.

### Using --config-dir flag

```
go-magnetar --config-dir <path>
```

Set the configuration directory where config files and user skills/agents are stored. Default is `~/.go-magnetar`.

### Using MAGNETAR_CONFIG_DIR environment variable

```
export MAGNETAR_CONFIG_DIR=<path>
go-magnetar
```

Environment variable takes precedence over the default directory.

Example:
```bash
# Set custom config directory
export MAGNETAR_CONFIG_DIR=~/.custom-config
go-magnetar
```

## Profile-based Configuration

Configuration supports multiple profiles, allowing you to switch between different setups (e.g., development, production) without modifying the main config:

```bash
go-magnetar -p production
```

## Configuration Structure

### Top-Level Keys

| Key | Type | Description |
|---|---|---|
| `version` | string | Configuration file format version |
| `language` | string | Language for agent responses (default: `english`) |
| `verbose` | boolean | Enable verbose tool call output (default: `true`) |
| `profile` | string | Default profile name to use |
| `profiles` | object | Profile definitions for multi-environment support |
| `mcp` | object | MCP server configuration (stdio or HTTP mode) |
| `acp` | object | ACP server configuration (stdio or ndjson HTTP mode) |
| `beep` | object | Interactive chat beep configuration (notification on long response times) |
| `exec` | object | Command execution settings for the `exec` tool |

### Exec Configuration

The `exec` block controls the timeout for shell command execution performed by the `exec` tool:

| Key | Type | Description |
|---|---|---|
| `exec.timeout` | string | Timeout for command execution (default: `15m`; e.g., `30s`, `1h30m`, `500ms`) |

**Duration format:**

The value is parsed as a Go `time.Duration` string — a possibly signed sequence of decimal numbers, each with an optional fraction and a unit suffix. Supported units: `ns` (nanoseconds), `us` or `µs` (microseconds), `ms` (milliseconds), `s` (seconds), `m` (minutes), `h` (hours). Units may be combined (e.g., `1m30s`).

**Examples:**
- `15m` — 15 minutes (default)
- `30s` — 30 seconds
- `1h30m` — 1 hour and 30 minutes
- `500ms` — 500 milliseconds

**Example:**
```yaml
exec:
  timeout: 15m  # kill commands running longer than 15 minutes
```

**Note:** Plugin configuration files are automatically loaded from `<config_dir>/plugins/*.yml`. The `include` directive is no longer supported.

### LLM Configuration

The `llm` block configures the primary language model for chat responses:

| Key | Type | Description |
|---|---|---|
| `base_url` | string | OpenAI-compatible endpoint URL (e.g., `https://api.openai.com/v1`) |
| `api_key` | string | API key for the LLM service |
| `model` | string | Model name (e.g., `gpt-4o`) |
| `context` | integer | Context window size in tokens (default: `128000`) |
| `temperature` | float | Temperature for response generation (default: `0.9`) |
| `top_p` | float | Top-p sampling value (default: `0.95`) |
| `reasoning_effort` | string | Reasoning effort level: `low`, `medium`, or `high` (default: `high`) |

### RAG Configuration

The `rag` block controls retrieval-augmented generation settings:

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable RAG functionality (default: `false`) |
| `store.type` | string | Vector store type: `qdrant` or `chromem` (default: `chromem`, built-in) |
| `llm` | object | Embedding model configuration (same structure as `llm` block) |
| `chunk` | object | Document chunking parameters |
| `search` | object | Search parameters |
| `qdrant` | object | Qdrant vector database connection |
| `chromem` | object | Chromem vector store settings (used when `store.type: chromem`) |

#### RAG Chunk Parameters

| Key | Type | Description |
|---|---|---|
| `size` | integer | Maximum chunk size in runes (default: `2048`) |
| `overlap` | integer | Overlapping runes between chunks (default: `256`) |

#### RAG Search Parameters

| Key | Type | Description |
|---|---|---|
| `limit` | integer | Maximum results per query (default: `10`) |
| `threshold` | float | Minimum cosine similarity score (default: `0.40`) |
| `multi_query` | integer | Number of additional query reformulations (default: `2`) |
| `dedup_threshold` | float | Near-duplicate suppression threshold (default: `0.95`) |

#### Qdrant Configuration

| Key | Type | Description |
|---|---|---|
| `connstr` | string | Qdrant connection string (REST port 6333; gRPC 6334 used automatically) |
| `collection` | string | Collection name (created automatically if missing) |

#### Chromem Configuration

The Chromem vector store is a built-in, dependency-free alternative to Qdrant. It stores vectors in a local directory and supports persistent storage.

| Key | Type | Description |
|---|---|---|
| `data_dir` | string | Persistent data directory (default: `~/.go-magnetar/store`) |
| `collection` | string | Collection name (default: `documents`) |

### Plugin Configuration

All plugins are disabled by default. Enable a plugin by setting `enable: true`:

#### Confluence (`confluence`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable Confluence fetching (default: `false`) |
| `readonly` | boolean | Read-only mode: disables page editing (default: `false`) |
| `base_url` | string | Confluence base URL (e.g., `https://your-domain.atlassian.net`) |
| `api_key` | string | Confluence API key |

#### JIRA (`jira`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable JIRA fetching (default: `false`) |
| `readonly` | boolean | Read-only mode: disables issue creation and other write operations (default: `false`) |
| `base_url` | string | JIRA base URL (e.g., `https://jira.example.com`) |
| `api_key` | string | JIRA API key for REST API v2 authentication |

#### GitLab (`gitlab`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable GitLab fetching (default: `false`) |
| `base_url` | string | GitLab base URL |
| `api_key` | string | GitLab API key |

#### GitHub (`github`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable GitHub fetching (default: `false`) |
| `base_url` | string | GitHub API base URL (default: `https://api.github.com`) |
| `access_key` | string | GitHub access token |

#### Mask (`mask`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable automatic sensitive data masking (default: `true`) |
| `skip.email` | boolean | Skip email address masking (default: `false`) |
| `skip.phone` | boolean | Skip phone number masking (default: `false`) |
| `skip.jwt` | boolean | Skip JWT token masking (default: `false`) |
| `skip.bearer` | boolean | Skip masking of `Bearer <token>` values (default: `false`) |
| `skip.credentials` | boolean | Skip masking of `user:password@` in `http://` and `https://` URLs (default: `false`) |
| `skip.ip` | boolean or array of strings | Skip IP address masking or specify IPs/CIDRs/wildcards to exclude (default: `false`) |

The mask plugin automatically redacts sensitive data (email addresses, phone numbers, IPv4 and IPv6 addresses, JWT tokens, `Bearer` tokens, credentials in `http(s)` URLs, GitHub tokens, GitLab tokens, Russian passports, Russian SNILS, US Social Security Numbers, credit card numbers) from all user inputs and tool responses to prevent accidental data leakage. Masking is applied to system prompts, user messages, and tool results.

These live in `plugins/mask.yml`. Add `plugins/mask.yml` to the `include` list of an existing `config.yml`; new configurations include it already.

See [Security > Sensitive Data Masking](./security.md#sensitive-data-masking) for more details about the masking mechanism.

#### Guard (`guard`)

| Key | Type | Description |
|---|---|---|
| `exec` | map | Pattern-based command security rules. Keys are command patterns (using `filepath.Match` with `*` wildcard), values are access modes: `rw` (always allowed), `ro` (read-only mode only), `ask` (requires user confirmation), or `deny` (always forbidden). When any rule is present, unmatched commands are forbidden (allowlist mode). Longer patterns take precedence; at same length, non-wildcard patterns win. See [ExecGuard Documentation](./security/exec-guard.md) for details. |
| `directories` | map | Directory-based access control rules. Keys are directory paths, values are access modes: `rw` (read/write), `ro` (read-only), or `deny` (no access). Longer paths take precedence. Default: deny all if no rule matches. |

**Directory Access Control:**

The `guard.directories` parameter provides fine-grained control over file system access. Each directory path is mapped to an access mode:

```yaml
guard:
  enable: true
  directories:
    /home/user/projects: rw    # Full read/write access
    /home/user/docs: ro        # Read-only access
    /etc: deny                 # Block access completely
    /tmp: rw                   # Allow temporary files
    /tmp/secret: deny          # Override: deny specific subdirectory
```

**Access Modes:**
- `rw` — Read and write access allowed
- `ro` — Read-only access (write operations blocked)
- `deny` — No access allowed

> **Validation:** Invalid access modes cause a startup error. Only `"rw"`, `"ro"`, and `"deny"` are accepted.

**Priority Rules:**
When multiple rules match a path, the longest (most specific) path wins:
- `/tmp/file.txt` matches `/tmp` → allowed
- `/tmp/secret/file.txt` matches both `/tmp` and `/tmp/secret` → denied (longer path wins)

**Default Behavior:**
If no rule matches a path, access is denied by default. This ensures a secure baseline where only explicitly allowed directories can be accessed.

**Home Directory Support:**
Directory paths support the `~` symbol to represent the user's home directory:

```yaml
guard:
  directories:
    "~": "rw"                    # Home directory with read/write access
    "~/documents": "ro"          # Documents folder with read-only access
    "~/projects": "rw"           # Projects folder with read/write access
    "/tmp": "rw"                 # System temp directory
```

The `~` symbol is expanded to the user's home directory at startup. Both `~` (exact match) and `~/path` (subdirectory) forms are supported.

See [FileGuard Documentation](./security/file-guard.md) for complete documentation on the directory-based access control system.

#### Web (`web`)

| Key | Type | Description |
|---|---|---|
| `disable.fetch` | boolean | Disable the `web_fetch` tool. The model is not offered it (default: `false`) |
| `disable.search` | boolean | Disable the `web_search` tool. The model is not offered it; `rag_search` is unaffected (default: `false`) |
| `proxy.http` | string | HTTP proxy URL (e.g., `http://proxy.example.com:8080`) |
| `proxy.https` | string | HTTPS proxy URL (e.g., `https://proxy.example.com:8080`) |
| `proxy.noproxy` | string | Comma-separated list of hosts that should bypass the proxy (e.g., `localhost,127.0.0.1,.internal.example.com`) |

The proxy settings apply to all HTTP clients created by go-magnetar, including LLM API calls, RAG embedding requests, and all web fetching operations (`web_fetch`, `web_search`, and tool-specific web calls for GitHub, GitLab, Confluence, and JIRA).

These live in `plugins/web.yml`. Add `plugins/web.yml` to the `include` list of an existing `config.yml`; new configurations include it already.

#### SSH (`ssh`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable SSH execution (default: `false`) |
| `user` | string | SSH username (optional, defaults to current user) |
| `key` | string | SSH private key path (default: `~/.ssh/id_rsa`) |
| `password` | string | SSH password (optional) |
| `use_ssh_agent` | boolean | Use ssh-agent for authentication (default: `false`) |
| `remote_dir` | string | Remote working directory (optional, default: `$HOME`) |
| `timeout` | integer | SSH command timeout in seconds (default: `120`) |

#### SMTP (`smtp`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable SMTP email sending (default: `false`) |
| `host` | string | SMTP server hostname (e.g., `smtp.gmail.com`) |
| `port` | integer | SMTP server port (25, 465, or 587) |
| `username` | string | SMTP authentication username |
| `password` | string | SMTP authentication password |
| `encryption` | string | Encryption mode: `tls` (port 465), `starttls` (port 587), or `none` (port 25) |
| `from_name` | string | Sender display name |
| `from_email` | string | Sender email address |

The SMTP plugin enables sending emails with Markdown content (automatically converted to HTML) and file attachments. When multiple recipients are specified, the first goes to the "To" field, while remaining recipients and the sender are added to the "Cc" field.

See [plugin_smtp.md](./plugin_smtp.md) for detailed information about SMTP configuration and usage examples.

#### IMAP (`imap`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable IMAP reading (default: `false`) |
| `host` | string | IMAP server hostname |
| `port` | integer | IMAP server port (default: `993`) |
| `username` | string | IMAP authentication username |
| `password` | string | IMAP authentication password; supports `$env:` substitution |
| `encryption` | string | `tls` (default), `starttls`, or `none` |
| `folder` | string | Default mailbox (default: `INBOX`) |

See [plugin_imap.md](./plugin_imap.md) for tool usage.

#### Slack (`slack`)

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable Slack integration (default: `false`) |
| `token` | string | Slack bot token with `chat:write` scope |
| `default_channel_id` | string | Default channel ID or name to use when no channel is specified |
| `allowed_channel_ids` | array of strings | List of allowed channel IDs/names; if set, only these channels can receive messages |

The Slack plugin enables sending messages to Slack channels using the `slack` tool. Messages support Slack's own markdown formatting (`*bold*`, `_italic_`, `` `code` ``, `<https://example.com|link>`).

See [plugin_slack.md](./plugin_slack.md) for detailed information about Slack configuration and usage examples.

#### MCP (`mcp`)

The MCP plugin configures the Model Context Protocol server. It supports two transport modes: `stdio` (default) and `http`.

| Key | Type | Description |
|---|---|---|
| `mode` | string | Transport mode: `stdio` (default) or `http` |
| `server.host` | string | Host for HTTP server (default: `localhost`) |
| `server.port` | integer | Port for HTTP server (default: `8080`) |
| `server.cert` | string | Path to TLS certificate file (empty for HTTP, required for HTTPS) |
| `server.key` | string | Path to TLS private key file (empty for HTTP, required for HTTPS) |
| `server.tls` | boolean | Enable TLS encryption for HTTP (default: `false`) |
| `server.endpoint` | string | HTTP endpoint path (default: `/mcp`) |
| `path.allowed` | array of strings | Allowed paths for file access in MCP mode (default: `[$env:HOME]`). Required for `file_read` tool to work in MCP mode. |

**Stdio Mode** (default, no additional configuration required):

**Stdio Mode** (default, no additional configuration required):
```yaml
mcp:
  mode: stdio
```

**HTTP Mode**:
```yaml
mcp:
  mode: http
  server:
    host: localhost
    port: 8080
    endpoint: "/mcp"
  path:
    allowed: [$env:HOME]  # allowed paths for file access
```

**HTTPS Mode** (requires TLS certificate and key):
```yaml
mcp:
  mode: http
  server:
    host: localhost
    port: 8080
    cert: "/path/to/certificate.pem"
    key: "/path/to/private.key"
    tls: true
    endpoint: "/mcp"
  path:
    allowed: [$env:HOME]  # allowed paths for file access
```

See [mcp_mode.md](./mcp_mode.md) for detailed information about MCP mode and client connection examples.

#### ACP (`acp`)

The `acp` block configures the Agent Client Protocol server launched with `--acp`. It supports two transport modes: `stdio` (default) and `http` (newline-delimited JSON-RPC over POST).

| Key | Type | Description |
|---|---|---|
| `mode` | string | Transport mode: `stdio` (default) or `http`. Invalid values cause an error exit. |
| `server.host` | string | Listen host for HTTP mode. Code default: `""` (all interfaces); the generated template sets `localhost`. |
| `server.port` | integer | Listen port for HTTP mode (default: `12124`) |
| `server.cert` | string | Path to TLS certificate file (empty for HTTP, required for HTTPS) |
| `server.key` | string | Path to TLS private key file (empty for HTTP, required for HTTPS) |
| `server.tls` | boolean | Enable TLS encryption for HTTP (default: `false`) |
| `server.endpoint` | string | HTTP endpoint path (default: `/acp`) |

**Stdio Mode** (default, no additional configuration required):
```yaml
acp:
  mode: stdio
```

**HTTP Mode**:
```yaml
acp:
  mode: http
  server:
    host: localhost
    port: 12124
    endpoint: "/acp"
```

**HTTPS Mode** (requires TLS certificate and key):
```yaml
acp:
  mode: http
  server:
    host: localhost
    port: 12124
    cert: "/path/to/certificate.pem"
    key: "/path/to/private.key"
    tls: true
    endpoint: "/acp"
```

See [acp_mode.md](./acp_mode.md) for detailed information about ACP mode, including the HTTP per-request session caveat and daemon usage.

### Beep Configuration

The `beep` block enables an audio notification when interactive chat message processing exceeds a specified timeout. This is useful for receiving an audible alert when waiting for long-running responses in the interactive REPL.

| Key | Type | Description |
|---|---|---|
| `enable` | boolean | Enable/disable beep notification (default: `false`) |
| `timeout` | string | Duration threshold for beep trigger (default: `30s`). Format: duration string (e.g., `15s`, `1m`, `2m30s`). |

**How it works:**
- During interactive chat (`agent` command), the system monitors response time for each user message
- If processing time exceeds the configured `timeout`, a beep signal (`\a`) is played upon completion
- The beep is only triggered once per message processing cycle
- The feature requires `beep.enable: true` to be active

**Example:**
```yaml
beep:
  enable: true
  timeout: "30s"  # Play beep if response takes longer than 30 seconds
```

**Duration format examples:**
- `15s` — 15 seconds
- `1m` — 1 minute
- `2m30s` — 2 minutes and 30 seconds
- `500ms` — 500 milliseconds

**Note:** The beep is triggered after message processing completes, not during. It serves as a notification that a long-running response has finished.

### Compact Configuration

Controls conversation history compression:

| Key | Type | Description |
|---|---|---|
| `mode` | string | Compacting strategy: `soft` (preserve `save_tail` messages) or `compact` (summarize entire history into a single message; default: `soft`) |
| `threshold` | integer | Token threshold for compression; `0` = auto (80% of `llm.context`) |
| `save_tail` | integer | Number of trailing messages to preserve unchanged in `soft` mode (default: `6`). The boundary is aligned so an assistant `tool_calls` message is never separated from its `tool` response messages — the preserved tail may grow beyond `save_tail` to keep whole tool-call chains intact |

**Notes:**

- Compaction only affects the agent's *working context* (the LLM message list). In ACP mode the persisted session history and `session/load` replay always use the uncompacted full log, and the client is notified about compaction via a `compaction` session update (see [docs/acp_session.md](./acp_session.md)).
- The summarization transcript includes tool calls (name and arguments) and multi-part text content, so tool interactions are preserved in the summary.

## Environment Variables and Configuration

go-magnetar supports setting configuration parameters via environment variables. This provides a secure way to manage sensitive data like API keys and configuration values without hardcoding them in config files.

### Environment Variable Mapping

Environment variables follow the `MAGNETAR_*` prefix convention and are mapped to configuration parameters using the transformation:

```
MAGNETAR_{SECTION}_{PARAM} -> {section}.{param}
```

For example:
- `MAGNETAR_CONFLUENCE_READONLY` → `confluence.readonly`
- `MAGNETAR_SLACK_ENABLE` → `slack.enable`
- `MAGNETAR_SLACK_TOKEN` → `slack.token`
- `MAGNETAR_SLACK_DEFAULT_CHANNEL_ID` → `slack.default_channel_id`
- `MAGNETAR_SLACK_ALLOWED_CHANNEL_IDS` → `slack.allowed_channel_ids`
- `MAGNETAR_MCP_MODE` → `mcp.mode`
- `MAGNETAR_MCP_SERVER_PORT` → `mcp.server.port`

All environment variable names use uppercase with underscores separating hierarchical sections. The transformation converts underscores to dots and transforms the key to lowercase.

### Environment Variable Usage

Environment variables can be set directly or referenced in config files using `$env:VAR_NAME`:

```bash
export MAGNETAR_CONFLUENCE_READONLY=true
export MAGNETAR_SLACK_ENABLE=true
export MAGNETAR_SLACK_TOKEN="xoxb-..."
export MAGNETAR_SLACK_DEFAULT_CHANNEL_ID="C01234567"
export MAGNETAR_MCP_MODE="http"
export MAGNETAR_MCP_SERVER_PORT="9000"
```

```yaml
jira:
  enable: true
  base_url: $env:MAGNETAR_JIRA_BASE_URL
  api_key: $env:MAGNETAR_JIRA_API_KEY
  readonly: $env:MAGNETAR_JIRA_READONLY

slack:
  enable: $env:MAGNETAR_SLACK_ENABLE
  token: $env:MAGNETAR_SLACK_TOKEN
  default_channel_id: $env:MAGNETAR_SLACK_DEFAULT_CHANNEL_ID

mcp:
  mode: $env:MAGNETAR_MCP_MODE
  server:
    port: $env:MAGNETAR_MCP_SERVER_PORT
```

If an environment variable is not set, it will be replaced with an empty string.

Environment variables take precedence over values defined in configuration files, allowing easy overrides for different environments (development, production, etc.).

### Environment Variables and File Substitution

Environment variables also support file substitution syntax for dynamic file paths:

```yaml
llm:
  api_key: $file:$env:API_KEY_FILE
```

The environment variable is substituted first, then the file is read.

### File Content Substitution

Use `$file:filename` to substitute file contents:

```yaml
llm:
  api_key: $file:secrets/api_key.txt
```

File paths are resolved relative to the configuration file location. This allows organizing secrets in subdirectories relative to your config file.

Absolute paths and `~/` home directory shortcuts are also supported:

```yaml
llm:
  api_key: /absolute/path/to/api_key.txt
  secret: ~/.secrets/my-secret.txt
```

File contents are substituted at read time. If a file is not found, it will be replaced with an empty string.

Environment variables can be used in file paths to dynamically resolve filenames:

```yaml
llm:
  api_key: $file:$env:API_KEY_FILE
```

The environment variable is substituted first, then the file is read.

## Plugin Configuration Loading

Plugin configuration files are automatically loaded from `<config_dir>/plugins/*.yml`. No `include` directive is required.

### Automatic Plugin Loading

All YAML files matching the pattern `<config_dir>/plugins/*.yml` are automatically loaded and merged with the main configuration. This includes:

- `plugins/jira.yml` — JIRA integration
- `plugins/github.yml` — GitHub integration
- `plugins/confluence.yml` — Confluence integration
- `plugins/gitlab.yml` — GitLab integration
- `plugins/mask.yml` — Sensitive data masking
- `plugins/mcp.yml` — Model Context Protocol
- `plugins/acp.yml` — Agent Client Protocol server
- `plugins/rag.yml` — Retrieval-Augmented Generation
- `plugins/guard.yml` — Command guard
- `plugins/smtp.yml` — SMTP email sending
- `plugins/imap.yml` — IMAP email reading
- `plugins/ssh.yml` — SSH execution
- `plugins/web.yml` — Web proxy settings
- `plugins/slack.yml` — Slack integration

### Example Directory Structure

```
~/.go-magnetar/
├── config.yml          # Main configuration file
└── plugins/
    ├── jira.yml        # JIRA settings
    ├── github.yml      # GitHub settings
    ├── confluence.yml  # Confluence settings
    ├── gitlab.yml      # GitLab settings
    ├── mask.yml        # Masking settings
    ├── mcp.yml         # MCP settings
    ├── acp.yml         # ACP server settings
    ├── rag.yml         # RAG settings
    ├── guard.yml       # Guard settings
    ├── smtp.yml        # SMTP settings
    ├── imap.yml        # IMAP settings
    ├── ssh.yml         # SSH settings
    ├── web.yml         # Web proxy settings
    └── slack.yml       # Slack settings
```

### Config Loading Order

1. Default values
2. Main config file
3. Plugin configuration files (`<config_dir>/plugins/*.yml`)

Plugin configurations override values from the main config file, allowing you to customize each plugin independently.

### Migration from `include` Directive

Previously, plugin files were included using the `include` directive:

```yaml
# OLD (no longer supported)
version: "1.0"
profile: default
include:
  - plugins/jira.yml
  - plugins/github.yml
  - plugins/confluence.yml
  - plugins/gitlab.yml
  - plugins/mask.yml
  - plugins/mcp.yml
  - plugins/rag.yml
  - plugins/guard.yml
  - plugins/smtp.yml
  - plugins/imap.yml
  - plugins/ssh.yml
  - plugins/web.yml
```

**This `include` directive is no longer supported.** Plugin files are automatically discovered and loaded from the `plugins/` directory.

To migrate:

1. Create `~/.go-magnetar/plugins/` directory (or `<config_dir>/plugins/`)
2. Move your plugin YAML files to this directory
3. Remove the `include` block from your main `config.yml`

Example of updated config:

```yaml
version: "1.0"
profile: default

# No include directive needed - plugins are auto-loaded

llm:
  base_url: https://api.openai.com/v1
  api_key: $env:OPENAI_API_KEY
  model: gpt-4o

## Example Configuration

See [example-config.md](./example-config.md) for a complete example configuration file.

### MCP Configuration Example

```yaml
version: "1.0"
profile: default

# Plugin files are automatically loaded from <config_dir>/plugins/*.yml
# No 'include' directive is required

mcp:
  mode: http  # or stdio (default)
  server:
    host: localhost
    port: 8080
    endpoint: "/mcp"
  path:
    allowed: [$env:HOME]  # allowed paths for file access
```

For more information about MCP mode, available tools, and client connection examples, see [mcp_mode.md](./mcp_mode.md).

### JIRA Configuration Example

```yaml
version: "1.0"
profile: default

# Plugin files are automatically loaded from <config_dir>/plugins/*.yml
# No 'include' directive is required

jira:
  enable: true
  base_url: https://jira.example.com
  api_key: $env:JIRA_API_KEY
  readonly: false  # Set to true to disable issue creation
```

For more information about JIRA tools and available operations, see [tool_jira.md](./tool_jira.md).

### SMTP Configuration Example

```yaml
version: "1.0"
profile: default

# Plugin files are automatically loaded from <config_dir>/plugins/*.yml
# No 'include' directive is required

smtp:
  enable: true
  host: smtp.gmail.com
  port: 587
  username: $env:SMTP_USERNAME
  password: $env:SMTP_PASSWORD
  encryption: starttls
  from_name: "Your Name"
  from_email: your-email@gmail.com
```

For more information about SMTP tools and available operations, see [plugin_smtp.md](./plugin_smtp.md).
