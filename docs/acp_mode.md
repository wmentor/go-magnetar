# ACP Server Mode

go-magnetar can be launched in ACP (Agent Client Protocol) server mode, which lets ACP-compatible editors and clients (e.g. Zed) drive the chat agent as an external agent process. The mode mirrors the existing [MCP server mode](./mcp_mode.md) and is implemented in `internal/cmd/acp.go` (`acpFlow`), on top of the [ACP protocol core](./acp.md) and the [ACP session manager](./acp_session.md).

## Launching go-magnetar in ACP Mode

Use the `--acp` flag:

```bash
./bin/go-magnetar --acp
```

All sessions use the agent selected with `-a/--agent` (the default agent when the flag is omitted):

```bash
./bin/go-magnetar -a gocoder --acp
```

In ACP mode the default printer is silenced (`internal/cmd/cmd.go`), so **stdout carries only JSON-RPC protocol messages**; diagnostics go to stderr or are discarded.

## Transports

ACP mode supports two transports, selected by `acp.mode`:

- **stdio** (default) — newline-delimited JSON-RPC 2.0 on stdin/stdout, suitable for clients that spawn go-magnetar as a subprocess.
- **http** — newline-delimited JSON-RPC (`application/x-ndjson`) over HTTP POST requests, suitable for remote clients.

An invalid `acp.mode` value prints `invalid value of acp.mode` to stderr and exits with code 1.

## Configuration

ACP settings live in the `acp` section, created on first run in `<config-dir>/plugins/acp.yml` (template: `internal/template/templates/plugins/acp.yml`):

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

### HTTP session caveat (important)

The session manager (`session.Manager`) is shared across HTTP requests, but `acp.Serve` keeps its per-session state (session guard map for `fs/*` and `session/prompt` validation) **per `Serve` instance**, i.e. per POST request. As a result, a `session/prompt` or `fs/*` request sent in a **different** POST than the `session/new` that created the session is rejected with `ErrUnknownSession`.

**Each POST body must therefore be self-contained**: include `initialize`, `session/new` and the subsequent `session/prompt`/`fs/*` messages in the same request body. Stdio mode has no such limitation — the whole connection is one `Serve` instance.

## Daemon Mode

`-d/--daemon` is allowed with `--acp` when `acp.mode: http` is configured:

```bash
./bin/go-magnetar --daemon --acp
```

Otherwise the CLI rejects daemon mode with: `Daemon mode is only available for MCP or ACP servers running over HTTP/HTTPS.`

## Shutdown

`acpFlow` derives its context from `signal.NotifyContext` (`SIGINT`, `SIGTERM`). In HTTP mode the server shuts down gracefully with a 5-second timeout. In stdio mode, a signal cancels the context and the process exits with code 1, reporting `ACP stdio server failed: context canceled` on stderr (clean exit 0 happens on stdin EOF).

## Security Notes

- The HTTP endpoint is **unauthenticated**. The code default for `acp.server.host` is empty (all interfaces); the generated config template sets `localhost`. Bind to `localhost` or enable TLS when exposing the endpoint beyond the local machine.
- Filesystem access via `fs/read_text_file` / `fs/write_text_file` is sandboxed per session to the `cwd` passed in `session/new` (deny-by-default `FileGuard`); see [acp.md](./acp.md#filesystem-sandbox).
- `session/request_permission` is **auto-approved** by the protocol core (first `allow*` option); see [acp.md](./acp.md#supported-acp-methods).

## Related Documentation

- [ACP protocol core](./acp.md) — JSON-RPC methods, streaming updates, sandbox
- [ACP session manager](./acp_session.md) — agent sessions, cancellation, stop reasons
- [MCP server mode](./mcp_mode.md) — the analogous MCP transport mode
- [CLI reference](./cli_reference.md) — all CLI flags
- [Configuration reference](./configuration.md) — full configuration options
