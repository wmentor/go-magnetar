# MCP Client

go-magnetar can act not only as an MCP server (see [mcp_mode.md](./mcp_mode.md)) but also as an **MCP client**, connecting to external MCP servers and exposing their tools to the chat agent. This lets you extend go-magnetar with capabilities provided by third-party MCP servers — file-system sandboxes, database adapters, custom APIs — without writing a single line of Go code.

## Overview

The MCP client subsystem:

1. Scans `<config_dir>/mcp/*.yml` for server definitions (e.g. `~/.go-magnetar/mcp/`).
2. Connects to every enabled server on startup (stdio subprocess or HTTP endpoint).
3. Asks each server for the list of tools it exposes.
4. Re-registers every remote tool in the agent's `ToolStore` under a namespaced name `{mcpName}_{toolName}` so it is available to the LLM alongside built-in tools.
5. Tears the connections down cleanly on shutdown.

The implementation lives in three packages:

| Package | Responsibility |
|---|---|
| `internal/mcp/` | Types (`Config`, `RemoteTool`), `Client` (single connection), `Manager` (many connections) |
| `internal/mcp/storage/` | Loads and validates YAML configs from the `mcp/` directory |
| `internal/plugins/mcpclient/` | Plugin that connects to servers and registers tools via `ToolStore.RegisterWithSchema` |

**Storage initialization**: The MCP storage is created and loaded in `internal/cmd/cmd.go` before plugins are initialized, then passed to the plugin via `plugin.State.MCPStorage`. This separation allows the storage to be initialized once at startup and shared across the application.

**Plugin interfaces**: The `plugin` package defines two types to avoid circular dependencies:
- `plugin.MCP` — mirrors `mcp.Config` with fields: `Name`, `Enable`, `Type`, `URL`, `Command`, `Env`, `Debug`, `Token`
- `plugin.MCPStorage` — interface with `Load(mcpDir string) error` and `Enabled() []MCP` methods

The `internal/mcp/storage.Storage` type implements `plugin.MCPStorage`, converting internal `mcp.Config` to `plugin.MCP` when returning enabled configs.

## Configuration format

Each MCP server is described by a separate YAML file in `<config_dir>/mcp/`. Files must have the `.yml` extension. The top-level key is `mcp`; everything else is nested under it.

```yaml
mcp:
  name: myMCP          # unique identifier, used as the tool-name prefix
  enable: true         # set to false (or remove the file) to skip this server
  type: stdio          # "stdio" or "http"
  command: ["node", "server.js", "--port", "0"]   # required for stdio
  env:                 # optional env vars passed to the subprocess
    API_KEY: $env:MY_API_KEY
    NODE_ENV: production
  # url: http://localhost:8080/mcp   # required for http
  # token: your-bearer-token-here    # optional Bearer token for HTTP authentication
  # debug: false  # true = pass subprocess stderr to terminal, false = discard (default)
```

### Field reference

| Field | Type | Required | Description |
|---|---|---|---|
| `name` | string | yes | Unique server identifier. Used as the prefix for every tool exposed by this server (`{name}_{toolName}`). Must be non-empty and should contain only characters valid in an identifier (letters, digits, `_`). |
| `enable` | bool | no | When `false` (or absent), the server is ignored. Defaults to `false` in the shipped example template. |
| `type` | string | yes | Transport type. Must be exactly `stdio` or `http` (case-insensitive, trimmed). |
| `command` | `[]string` | for `stdio` | Executable and its arguments. The first element is the binary, the rest are args. The subprocess inherits the parent's environment plus `env`. |
| `url` | string | for `http` | MCP server endpoint, e.g. `http://localhost:8080/mcp`. Uses the Streamable HTTP transport. |
| `env` | `map[string]string` | no | Extra environment variables for the stdio subprocess. Values support the standard `$env:VAR` and `$file:path` substitutions (see [configuration.md](./configuration.md)). |
| `debug` | bool | no | When `true`, the stdio subprocess's stderr is passed through to the terminal (`os.Stderr`). When `false` or absent (default), stderr is discarded (`io.Discard`). Useful for debugging MCP servers that print diagnostics to stderr (e.g. `gopls mcp`). |
| `token` | string | no | Bearer token for HTTP authentication. When set, adds `Authorization: Bearer <token>` header to all HTTP requests. Only applicable for `type: http` connections. |

Validation rules (enforced by `internal/mcp/storage`):

- `name` must be non-empty → `ErrEmptyName`
- `type` must be `stdio` or `http` → `ErrInvalidType`
- `stdio` configs require a non-empty `command` → `ErrEmptyCommand`
- `http` configs require a non-empty `url` → `ErrEmptyURL`

Files that fail validation are logged and skipped; other files continue to load.

## Tool naming

Every tool discovered on a remote server is registered under the pattern:

```
{mcp.name}_{originalToolName}
```

For example, if a server named `fs` exposes a tool called `read_file`, the agent sees it as `fs_read_file`. This namespacing:

- Prevents collisions between tools with the same name on different servers.
- Prevents collisions with built-in go-magnetar tools.
- Makes it obvious in logs and tool listings which server owns a tool.

The original tool description and JSON schema (as reported by the MCP server via `tools/list`) are preserved verbatim, so the LLM sees the same parameter contract the remote server advertised.

## Examples

### Connecting to a stdio MCP server

The most common case — launch a local MCP server as a subprocess and talk to it over stdin/stdout.

`~/.go-magnetar/mcp/filesystem.yml`:

```yaml
mcp:
  name: fs
  enable: true
  type: stdio
  command: ["npx", "-y", "@modelcontextprotocol/server-filesystem", "/home/user/projects"]
```

`~/.go-magnetar/mcp/memory.yml`:

```yaml
mcp:
  name: memory
  enable: true
  type: stdio
  command: ["npx", "-y", "@modelcontextprotocol/server-memory"]
  env:
    MEMORY_FILE: /home/user/.magnetar/memory.json
```

### Connecting to an HTTP MCP server

For servers that are already running (e.g. a team-shared service, or a remote MCP gateway):

`~/.go-magnetar/mcp/remote-tools.yml`:

```yaml
mcp:
  name: team
  enable: true
  type: http
  url: http://tools.internal.example.com/mcp
```

HTTPS endpoints work the same way — just use `https://` in the URL.

### Connecting to an authenticated HTTP MCP server

For HTTP servers that require Bearer token authentication:

`~/.go-magnetar/mcp/authenticated-tools.yml`:

```yaml
mcp:
  name: secure
  enable: true
  type: http
  url: https://api.example.com/mcp
  token: your-bearer-token-here
```

The `token` field adds an `Authorization: Bearer <token>` header to all HTTP requests. The token value is used as-is from the YAML configuration — no `$env:` or `$file:` substitutions are applied to this field.

When no token is configured (empty or absent), no authentication header is sent (standard unauthenticated connection).

### Using remote tools in the agent

Once go-magnetar starts, every enabled server is connected and its tools are registered. From the agent's point of view they are indistinguishable from built-in tools:

```
$ ./bin/go-magnetar agent
> /help
...
> What files are in /home/user/projects?
# the LLM calls fs_list_directory automatically
> Remember that the deploy key is rotated every Friday
# the LLM calls memory_store
```

The startup log shows each registration:

```
mcp: connecting to server  name=fs type=stdio
mcp: connected successfully  name=fs
mcpclient: registered tool  name=fs_read_file
mcpclient: registered tool  name=fs_list_directory
mcpclient: registered tool  name=fs_write_file
```

### Disabling a server

Either set `enable: false` or remove/rename the file:

```yaml
mcp:
  name: fs
  enable: false
  type: stdio
  command: ["npx", "-y", "@modelcontextprotocol/server-filesystem", "/tmp"]
```

Disabled servers are silently skipped — no subprocess is spawned, no connection is attempted.

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `mcp config name cannot be empty` | `name:` is missing or blank | Add a non-empty `name` field |
| `mcp config type must be 'stdio' or 'http'` | `type:` is missing, misspelled, or has an unsupported value | Set `type: stdio` or `type: http` (case-insensitive) |
| `mcp stdio config command cannot be empty` | `type: stdio` but `command:` is missing or `[]` | Provide the executable and arguments in `command:` |
| `mcp http config url cannot be empty` | `type: http` but `url:` is missing | Provide the endpoint URL in `url:` |
| `mcp: failed to connect ... exit status 1` | The stdio subprocess failed to start or exited immediately | Run the `command` manually in a shell to see its stderr; check that the binary is on `PATH` |
| `mcp: failed to connect ... connection refused` | The HTTP endpoint is unreachable | Verify the URL, check that the server is running, and confirm no firewall is blocking the port |
| `mcp: failed to connect ... 401 Unauthorized` | HTTP server requires authentication but no token is configured | Add `token: <your-token>` to the config, or verify the token is correct |
| `mcp: failed to connect ... 403 Forbidden` | Token is invalid or lacks required permissions | Verify the token is correct and has access to the MCP server |
| Tool from a server is not visible | `enable` is `false`, or the file is not in `<config_dir>/mcp/` | Set `enable: true` and confirm the file has a `.yml` extension in the right directory |
| Tool name collision with a built-in tool | Remote tool happens to share a name | Rename the MCP server (`name:`) so the prefixed name no longer collides |
| `mcpclient: some connections failed` in the log | One or more servers failed to connect; others may still be up | Look for the per-server `mcp: failed to connect` lines above it to identify the culprit |
| MCP server prints messages to the terminal (e.g. `Listening for MCP messages on stdin...`) | The stdio subprocess writes to stderr, which is passed through when `debug: true` | Set `debug: false` (or remove the field) to suppress subprocess stderr output |
| MCP server fails silently, no error details visible | `debug` is `false` (default), so subprocess stderr is discarded | Set `debug: true` to see the subprocess's stderr output for debugging |

### Where configs are loaded from

The MCP config directory is `<config_dir>/mcp/`, where `<config_dir>` is the same directory that holds the main `config.yml` (typically `~/.go-magnetar/`). The directory is created automatically on first run; an example template `example.yml` (with `enable: false`) is placed there so you can copy and edit it.

If the directory does not exist, the MCP client is a no-op — no error, no tools registered.

### Lifecycle

1. **Storage loading** (in `internal/cmd/cmd.go`):
   - `mcpstorage.New(printer)` creates a new storage instance
   - `mcpStore.Load(mcpDir)` scans `<config_dir>/mcp/*.yml` and validates each file
   - `state.MCPStorage = mcpStore` passes the loaded storage to plugins
2. **Plugin initialization** (in `internal/plugins/mcpclient/plugin.go`):
   - Plugin retrieves enabled configs via `s.MCPStorage.Enabled()`
   - Converts `plugin.MCP` configs to `mcp.Config` for the manager
   - `Manager.ConnectAll()` creates a `Client` for each enabled config and connects
   - Connections are established once, before the agent starts accepting input
   - A failed connection for one server does **not** prevent other servers from connecting; the error is logged and the remaining servers continue
3. **Shutdown** (context cancellation):
   - `Manager.Close` terminates every subprocess and closes every session
   - Stdio subprocesses are killed with `SIGKILL` and reaped via `cmd.Wait`

## See also

- [mcp_mode.md](./mcp_mode.md) — running go-magnetar itself as an MCP **server**
- [agent_tools.md](./agent_tools.md) — full list of tools available to the agent (built-in + MCP)
- [configuration.md](./configuration.md) — general configuration, including `$env:` and `$file:` substitutions used in `env:` values
