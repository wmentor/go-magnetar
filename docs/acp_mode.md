# ACP Server Mode

go-magnetar can be launched in ACP (Agent Client Protocol) server mode, which lets ACP-compatible editors and clients (e.g. Zed) drive the chat agent as an external agent process. The mode mirrors the existing [MCP server mode](./mcp_mode.md) and is implemented in `internal/cmd/acp.go` (`acpFlow`), on top of the [ACP protocol core](./acp.md) and the [ACP session manager](./acp_session.md).

## Launching go-magnetar in ACP Mode

Use the `--acp` flag:

```bash
./bin/go-magnetar --acp
```

All sessions use the agent selected with `-a/--agent` (default: `generic`):

```bash
# Explicit agent selection
./bin/go-magnetar --acp -a gocoder

# Combine with a configuration profile
./bin/go-magnetar --acp -p production -a generic
```

The configuration directory is selected with `--config-dir <path>` or the `MAGNETAR_CONFIG_DIR` environment variable (default: `~/.go-magnetar`), exactly as in normal chat mode.

In ACP mode the default printer is silenced (`internal/cmd/cmd.go`), so **stdout carries only JSON-RPC protocol messages**; diagnostics go to stderr or are discarded.

## Transports

ACP mode supports two transports, selected by `acp.mode`:

- **stdio** (default) — newline-delimited JSON-RPC 2.0 on stdin/stdout, suitable for clients that spawn go-magnetar as a subprocess.
- **http** — newline-delimited JSON-RPC (`application/x-ndjson`) over HTTP POST requests, suitable for remote clients.

An invalid `acp.mode` value prints `invalid value of acp.mode` to stderr and exits with code 1.

## Configuration

ACP settings live in the `acp` section, created on first run in `<config-dir>/plugins/acp.yml` (template: `internal/template/templates/plugins/acp.yml`). A ready-to-use example is also available in the repository at `configs/plugins/acp.yml`:

```yaml
acp:
  mode: stdio  # acp mode: stdio | http (default: stdio)
  server:
    host: localhost  # host for HTTP server
    port: 12124  # port for HTTP server (default: 12124)
    cert: ""  # path to TLS certificate (empty for HTTP, required for HTTPS)
    key: ""  # path to TLS private key (empty for HTTP, required for HTTPS)
    tls: false  # enable TLS encryption (default: false)
    endpoint: "/acp"  # HTTP endpoint path (default: /acp)
```

| Key | Type | Code default | Description |
|---|---|---|---|
| `acp.mode` | string | `stdio` | Transport mode: `stdio` or `http` |
| `acp.server.host` | string | `""` (all interfaces) | Listen host for HTTP mode. The generated template sets `localhost`; set it explicitly for local-only access. |
| `acp.server.port` | integer | `12124` | Listen port for HTTP mode |
| `acp.server.cert` | string | `""` | Path to TLS certificate (required when `tls: true`) |
| `acp.server.key` | string | `""` | Path to TLS private key (required when `tls: true`) |
| `acp.server.tls` | boolean | `false` | Enable TLS (`ListenAndServeTLS` instead of `ListenAndServe`) |
| `acp.server.endpoint` | string | `/acp` | HTTP endpoint path |

Defaults are defined in `internal/config/config.go`. Environment variables follow the standard `MAGNETAR_{SECTION}_{PARAM}` mapping (e.g. `MAGNETAR_ACP_MODE` → `acp.mode`, `MAGNETAR_ACP_SERVER_PORT` → `acp.server.port`).

### Stdio Mode (Default)

```yaml
acp:
  mode: stdio
```

`acp.Serve` reads JSON-RPC requests from stdin and writes responses and `session/update` notifications to stdout. The server exits cleanly on EOF (client closes stdin).

### HTTP Mode

```yaml
acp:
  mode: http
  server:
    host: localhost
    port: 12124
    endpoint: "/acp"
```

Each **POST** request to the endpoint carries a stream of newline-delimited JSON-RPC messages in the body; the response is a flushed `application/x-ndjson` stream of responses and notifications. Non-POST methods receive `405 Method Not Allowed`. WebSocket upgrades are **not** supported — HTTP mode is request/response ndjson only.

For HTTPS, set `tls: true` and provide `cert`/`key` paths, exactly as in [MCP mode](./mcp_mode.md#http-mode).

Example:

```bash
curl -N -X POST http://localhost:12124/acp \
  -H 'Content-Type: application/x-ndjson' \
  --data-binary @- <<'EOF'
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}
{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp/project","mcpServers":[]}}
EOF
```

### HTTP sessions across POSTs

Both the session manager (`session.Manager`) and the protocol-layer session registry (`acp.SessionRegistry`) are shared across HTTP requests: `acpFlow` creates one registry and passes it to `acp.ServeWithRegistry` for every POST. A session created via `session/new` in one POST stays valid in later POSTs — `session/prompt`, `session/cancel` and `fs/read_text_file` / `fs/write_text_file` resolve the session's cwd guard from the shared registry, and `fs/*` sandbox enforcement (deny-by-default, cwd-only) applies exactly as in stdio mode.

Example — create a session in POST #1, prompt it in POST #2:

```bash
# POST #1: create the session
curl -N -X POST http://localhost:12124/acp \
  -H 'Content-Type: application/x-ndjson' \
  --data-binary @- <<'EOF'
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}
{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp/project","mcpServers":[]}}
EOF

# POST #2: prompt the session returned above (replace <sessionId>)
curl -N -X POST http://localhost:12124/acp \
  -H 'Content-Type: application/x-ndjson' \
  --data-binary @- <<'EOF'
{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"<sessionId>","prompt":[{"type":"text","text":"hello"}]}}
EOF
```

Notes:

- **Guard lifecycle**: session guards are owned by the shared registry and closed exactly once on server shutdown — never at the end of an individual POST. Unknown session IDs are still rejected with `ErrUnknownSession`.
- **Concurrency**: the registry is mutex-protected; concurrent POSTs prompting different sessions are race-free.
- **Permissions remain per-POST**: the outgoing `session/request_permission` request and the client's response must travel within the **same** POST stream (see limitations below). Use stdio mode for full permission support.
- Stdio mode is unchanged: one `Serve` call per connection with a private per-connection registry; guards are closed when the connection ends.

## Daemon Mode

`-d/--daemon` is allowed with `--acp` when `acp.mode: http` is configured:

```bash
./bin/go-magnetar --daemon --acp
```

Otherwise the CLI rejects daemon mode with: `Daemon mode is only available for MCP or ACP servers running over HTTP/HTTPS.`

## Shutdown

`acpFlow` derives its context from `signal.NotifyContext` (`SIGINT`, `SIGTERM`). In HTTP mode the server shuts down gracefully with a 5-second timeout; the shared session registry is then closed (`registry.CloseAll()`), closing every session guard exactly once. In stdio mode, a signal cancels the context and the process exits with code 1, reporting `ACP stdio server failed: context canceled` on stderr (clean exit 0 happens on stdin EOF).

## Security Notes

- The HTTP endpoint is **unauthenticated**. The code default for `acp.server.host` is empty (all interfaces); the generated config template sets `localhost`. Bind to `localhost` or enable TLS when exposing the endpoint beyond the local machine.
- Filesystem access via `fs/read_text_file` / `fs/write_text_file` is sandboxed per session to the `cwd` passed in `session/new` (deny-by-default `FileGuard`); see [acp.md](./acp.md#filesystem-sandbox).
- **Agent file tools are also cwd-sandboxed per session**: each session gets its own `FileGuard` rooted at the session `cwd`, installed into the prompt context via `plugin.WithFileGuard`. Tools (`file_read`, `file_write`, `edit`, `file_list`, `exec`, `system_grep`, `local_changes`) resolve paths against the session `cwd`, and project context (`AGENTS.md` / `CLAUDE.md`) is loaded from it. See [acp_session.md](./acp_session.md#session-lifecycle).
- **Command approval is delegated to the client**: commands that the security `ExecGuard` flags as `ask` (or that match no rule) trigger an outgoing `session/request_permission` request; the human user decides in the IDE. Rejection, cancellation, protocol errors and stream shutdown all deny the command (fail-closed). See [acp.md](./acp.md#supported-acp-methods).

## Protocol Capabilities and Limitations

The `initialize` response advertises the following capabilities:

- `protocolVersion: 1` — only ACP protocol version 1 is supported (the server responds with its own version if the client requests another one).
- `promptCapabilities.embeddedContext: true` — embedded text resources in prompts are supported.
- `promptCapabilities.image: false`, `promptCapabilities.audio: false` — **image and audio prompt content are not supported**.
- `loadSession: true` — the `session/load` RPC method is implemented in the protocol core and advertised because `*session.Manager` implements the optional `acp.SessionLoader` interface (see [acp.md](./acp.md#history-replay-sessionload)). **However, resuming sessions does not work end-to-end in `--acp` mode yet**: the CLI still constructs the manager via `session.NewManager` (persistence disabled), so every `session/load` fails with an internal error wrapping `session.ErrNoStore`. Opt-in auto-save to `<config_dir>/acp-sessions/` plus `Manager.LoadSession` exist in the session manager (see [acp_session.md](./acp_session.md#session-persistence)); the CLI switch to `NewManagerWithStore` is a separate wiring change.
- `authenticate` is a no-op that always succeeds (no authentication required).

Supported incoming methods: `initialize`, `authenticate`, `session/new`, `session/load`, `session/prompt`, `session/cancel` (notification), `fs/read_text_file`, `fs/write_text_file`. `session/load` validates the session ID as a canonical UUID, canonicalizes `cwd` like `session/new`, rejects already-loaded sessions, and replays the stored history as `session/update` notifications before its response (all within the same connection/POST stream); `mcpServers` is accepted but ignored. The server also issues the outgoing agent-to-client request `session/request_permission` and correlates the client's response by JSON-RPC id. During a prompt the server streams `session/update` notifications (`agent_message_chunk`, `agent_thought_chunk`, `tool_call`, `tool_call_update`); the prompt result carries `stopReason: end_turn | cancelled | refusal`.

Further limitations:

- **Permission requests in HTTP mode are per-POST**: the outgoing `session/request_permission` request and the client's response must travel within the same POST stream; a response arriving on a different POST is not correlated and the command is denied when the stream ends. Use stdio mode for full permission support.
- **Filesystem access is cwd-restricted**: both `fs/read_text_file` / `fs/write_text_file` and the agent's own file tools only work inside the `cwd` passed to `session/new` (deny-by-default guard).
- **HTTP transport is ndjson request/response, not WebSocket**: each POST body is a stream of JSON-RPC messages; session IDs persist across POSTs via the shared registry, but permission request/response pairs do not (see [HTTP sessions across POSTs](#http-sessions-across-posts)).
- `mcpServers` passed to `session/new` and `session/load` is accepted but ignored.

See [acp.md](./acp.md) for the complete method table, streaming update shapes and known protocol limitations.

## Connecting IDEs and ACP Clients

Any ACP-compatible client works over stdio: it spawns go-magnetar as a subprocess and speaks newline-delimited JSON-RPC 2.0 on its stdin/stdout. The generic command line is:

```
go-magnetar --acp
```

(Use the absolute path to the binary if it is not on the client's `PATH`; add `-p <profile>` / `-a <agent>` / `--config-dir <path>` as needed.)

### Zed

Zed supports external ACP agents via the `agent_servers` setting. Add to your Zed `settings.json`:

```json
{
  "agent_servers": {
    "go-magnetar": {
      "command": "go-magnetar",
      "args": ["--acp"]
    }
  }
}
```

The agent then appears in Zed's agent panel. Replace `"go-magnetar"` with the absolute binary path if needed. Verify the exact settings shape against the current [Zed external agents documentation](https://zed.dev/docs/ai/external-agents), as it may evolve.

### Neovim

Use any Neovim plugin that acts as an ACP client (for example, ACP support in CodeCompanion.nvim or similar assistant plugins — check the plugin's current documentation for ACP availability and configuration syntax). The essential configuration is the stdio command:

- **command**: `go-magnetar`
- **args**: `["--acp"]`
- **transport**: stdio (the plugin spawns the process and communicates over stdin/stdout)

Example (illustrative — verify against your plugin's docs):

```lua
-- Example for an ACP-capable Neovim assistant plugin
require("your-acp-plugin").setup({
  agents = {
    ["go-magnetar"] = {
      command = "go-magnetar",
      args = { "--acp" },
    },
  },
})
```

### JetBrains IDEs

Connect via an ACP-compatible plugin from the JetBrains AI/assistant ecosystem or a generic ACP client plugin (availability and configuration differ per plugin — verify against the plugin's current documentation). Configure it to launch an external agent over stdio with:

- **command**: `go-magnetar` (absolute path recommended)
- **arguments**: `--acp`

No HTTP configuration is needed for IDE integrations: stdio is the default transport and the recommended one for editor subprocess agents.

### Manual Smoke Test

You can verify the server without any IDE by piping an `initialize` request into it:

```bash
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}' \
  | ./bin/go-magnetar --acp
```

Expected response (one JSON object per line; `version` reflects the build):

```json
{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true,"promptCapabilities":{"image":false,"audio":false,"embeddedContext":true}},"authMethods":[],"agentInfo":{"name":"go-magnetar","version":"<version>"}}}
```

The process exits cleanly when stdin reaches EOF. Stdout contains only protocol messages — any diagnostics go to stderr.

## Related Documentation

- [ACP protocol core](./acp.md) — JSON-RPC methods, streaming updates, sandbox
- [ACP session manager](./acp_session.md) — agent sessions, cancellation, stop reasons
- [MCP server mode](./mcp_mode.md) — the analogous MCP transport mode
- [CLI reference](./cli_reference.md) — all CLI flags
- [Configuration reference](./configuration.md) — full configuration options
