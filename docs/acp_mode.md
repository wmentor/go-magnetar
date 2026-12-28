# ACP Server Mode

go-magnetar can be launched in ACP (Agent Client Protocol) server mode, which lets ACP-compatible editors and clients (e.g. Zed) drive the chat agent as an external agent process. The mode is implemented in `internal/cmd/acp.go` (`acpFlow`), on top of the [ACP protocol core](./acp.md) and the [ACP session manager](./acp_session.md).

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

## Transport

ACP mode supports a single transport: **stdio** — newline-delimited JSON-RPC 2.0 on stdin/stdout, suitable for clients that spawn go-magnetar as a subprocess. `acp.Serve` reads JSON-RPC requests from stdin and writes responses and `session/update` notifications to stdout. The server exits cleanly on EOF (client closes stdin).

HTTP transport was removed: there is no finalized ACP-over-HTTP standard yet, so go-magnetar always speaks stdio when `--acp` is given.

## Configuration

The only ACP setting is the session retention limit, configured in the `acp` section of `<config-dir>/config.yml`:

```yaml
acp:
  session:
    max_sessions: 30  # keep the 30 most recently active sessions in memory and on disk (default: 30; 0 disables retention)
```

| Key | Type | Code default | Description |
|---|---|---|---|
| `acp.session.max_sessions` | integer | `30` | Unified session retention limit. The most recently active sessions stay registered in memory (older idle sessions are evicted on new registrations) and the most recently updated history files stay on disk (older files are deleted after every save). Busy sessions are always exempt. Evicted-but-kept sessions can be restored via `session/load`; pruned histories are gone. `0` or a negative value disables both. |

The default is defined in `internal/config/config.go`. Environment variables follow the standard `MAGNETAR_{SECTION}_{PARAM}` mapping (e.g. `MAGNETAR_ACP_SESSION_MAX_SESSIONS` → `acp.session.max_sessions`). No plugin config file is generated for ACP.

## Daemon Mode

`-d/--daemon` is **not** available with `--acp`: daemon mode requires an HTTP server, and ACP is stdio-only. Daemon mode remains available for MCP servers running over HTTP/HTTPS (`--daemon --mcp` with `mcp.mode: http`).

## Shutdown

`acpFlow` derives its context from `signal.NotifyContext` (`SIGINT`, `SIGTERM`). On shutdown `defer backend.CloseAll()` cancels every in-flight prompt, waits for the prompts to unwind and closes every backend session guard exactly once (persisted history files are kept). A signal cancels the context and the process exits with code 1, reporting `ACP stdio server failed: context canceled` on stderr (clean exit 0 happens on stdin EOF).

### Session retention

The manager keeps the `acp.session.max_sessions` (default `30`) most recently active sessions, both in memory and on disk:

- **In memory**: when a new session is created or loaded beyond the limit, the least recently active idle sessions are evicted (agent released, agent-side `FileGuard` closed). Eviction does **not** delete their history files — an evicted session can be restored via `session/load` with the same session ID and cwd.
- **On disk**: after every successful auto-save the store is pruned to the most recently updated history files; older files are **deleted**. Files belonging to live sessions are exempt. A session appears on disk only after its first completed (or cancelled) prompt.
- **Busy sessions** (a prompt in flight or queued) are never evicted or pruned.

Set `max_sessions: 0` to disable both. Clients can delete a session explicitly via `session/delete` (removes the history file from disk and closes a live session; busy sessions are refused — cancel first). Embedders can also close sessions without deleting history via `Manager.CloseSession` (refuses busy sessions with `ErrSessionBusy`; unknown IDs are an idempotent no-op). Note: the protocol-layer registry entry for an evicted ID stays until the connection ends; a prompt on it fails with `ErrUnknownSession` until the session is loaded again (`session/delete` drops the entry immediately).

## Security Notes

- Filesystem access via `fs/read_text_file` / `fs/write_text_file` is sandboxed per session to the `cwd` passed in `session/new` (deny-by-default `FileGuard`); see [acp.md](./acp.md#filesystem-sandbox).
- **Agent file tools are also cwd-sandboxed per session**: each session gets its own `FileGuard` rooted at the session `cwd`, installed into the prompt context via `plugin.WithFileGuard`. Tools (`file_read`, `file_write`, `edit`, `file_list`, `exec`, `system_grep`, `local_changes`) resolve paths against the session `cwd`, and project context (`AGENTS.md` / `CLAUDE.md` / `GEMINI.md`) is loaded from it. See [acp_session.md](./acp_session.md#session-lifecycle).
- **Command approval is delegated to the client**: commands that the security `ExecGuard` flags as `ask` (or that match no rule) trigger an outgoing `session/request_permission` request; the human user decides in the IDE. Rejection, cancellation, protocol errors and stream shutdown all deny the command (fail-closed). See [acp.md](./acp.md#supported-acp-methods).
- **Flow `human_check` approvals are also delegated to the client**: `acpFlow` installs the ACP `AskService` into the flow store (`Store.SetAskService`), so `human_check: true` transitions in flows executed via `flow_*` tools request approval via `session/request_permission` instead of reading the terminal (stdin carries the JSON-RPC stream). The decision is boolean: `reject_state` works, but rejection carries no free-text feedback (no `approval_rejected` context entry). See [flow.md](./flow.md#implementation-details).

## Protocol Capabilities and Limitations

The `initialize` response advertises the following capabilities:

- `protocolVersion: 1` — only ACP protocol version 1 is supported (the server responds with its own version if the client requests another one).
- `promptCapabilities.embeddedContext: true` — embedded text resources in prompts are supported.
- `promptCapabilities.image: false`, `promptCapabilities.audio: false` — **image and audio prompt content are not supported**.
- `loadSession: true` — the `session/load` RPC method is implemented in the protocol core and advertised because `*session.Manager` implements the optional `acp.SessionLoader` interface (see [acp.md](./acp.md#history-replay-sessionload)). Resuming works end-to-end in `--acp` mode: `acpFlow` constructs the manager via `session.NewManagerWithStore`, histories are auto-saved to `<config_dir>/acp-sessions/<sessionID>.json` after every `end_turn`/`cancelled` prompt, and `session/load` restores them with full history replay (see [acp_session.md](./acp_session.md#session-persistence)). Token counters and summarizer state are not restored — only the message history.
- `sessionCapabilities.list: {}` — the standard ACP `session/list` method is advertised because `*session.Manager` implements the optional `acp.SessionLister` interface. It returns live and persisted sessions in the spec's SessionInfo shape (`{sessions: [{sessionId, cwd, updatedAt, _meta: {live, busy, persisted}}], nextCursor}`), most recently updated first, with an optional canonical-`cwd` filter and opaque-cursor pagination (internal page size 50) — so clients can discover sessions to resume via `session/load`, including ones evicted by the retention limit or left from a previous process.
- `sessionCapabilities.delete: {}` — the standard ACP `session/delete` method is advertised because `*session.Manager` implements the optional `acp.SessionDeleter` interface. Deleting removes the history file **from disk** and closes a live session; unknown/already-deleted IDs succeed silently; busy sessions are refused (cancel first).
- `sessionCapabilities.title: {}` — the standard ACP `session/set_title` method is advertised because `*session.Manager` implements the optional `acp.SessionTitler` interface. Session titles are auto-generated from the first user message (whitespace-collapsed, truncated to 80 runes, no LLM) and announced via `session_info_update` after the first prompt; `session/set_title` sets a manual override (empty title clears it). Titles appear in `session/list` results and survive restarts.
- **Terminal authentication** ([ACP registry requirement](https://github.com/agentclientprotocol/registry/blob/main/AUTHENTICATION.md)): when the client declares `clientCapabilities.auth.terminal: true` in `initialize`, the response advertises a terminal auth method in `authMethods`:

  ```json
  {
    "id": "terminal-setup",
    "name": "Run setup in terminal",
    "description": "Interactive terminal setup wizard (go-magnetar --setup)",
    "type": "terminal",
    "args": ["--setup"]
  }
  ```

  While the active profile has no usable LLM API key (`llm.api_key` empty or the `YOUR_API_KEY` placeholder; `$env:`/`$file:` references are resolved first), `session/new` and `session/load` fail with the ACP `AUTH_REQUIRED` error (code `-32000`) whose `data.authMethods` carries the descriptor above. The client then launches the same agent command with `--setup` appended (e.g. `go-magnetar --acp --setup`) in an interactive terminal: the existing configuration wizard runs, configures and **verifies** the LLM connection, saves the config and exits — status 0 on a verified setup, non-zero when the API test never succeeded (`ErrSetupNotVerified`). After a successful exit the client reconnects and re-initializes; the fresh process reads the updated config and session creation succeeds. Clients without the terminal capability see `authMethods: []` (the `AUTH_REQUIRED` gate still applies). `authenticate` with any `methodId` is rejected with `-32602` (`ErrInvalidAuthMethod`): terminal auth is out-of-band, conforming clients never pass a terminal method to `authenticate`. See [acp.md](./acp.md#authentication-authgo).

Supported incoming methods: `initialize`, `authenticate`, `session/new`, `session/load`, `session/list`, `session/delete`, `session/set_title`, `session/prompt`, `session/cancel` (notification), `fs/read_text_file`, `fs/write_text_file`. `session/load` validates the session ID as a canonical UUID, canonicalizes `cwd` like `session/new`, and replays the stored history as `session/update` notifications before its response. Loading an already-loaded **idle** session is idempotent: the history is re-replayed without recreating the session (clients such as Zed re-load live sessions to re-render history); loading a session with an in-flight prompt is rejected as busy. `mcpServers` is accepted but ignored. The server also issues the outgoing agent-to-client request `session/request_permission` and correlates the client's response by JSON-RPC id. During a prompt the server streams `session/update` notifications (`agent_message_chunk`, `agent_thought_chunk`, `tool_call`, `tool_call_update`); the prompt result carries `stopReason: end_turn | cancelled | refusal`.

Further limitations:

- **Filesystem access is cwd-restricted**: both `fs/read_text_file` / `fs/write_text_file` and the agent's own file tools only work inside the `cwd` passed to `session/new` (deny-by-default guard).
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
- [MCP server mode](./mcp_mode.md) — the analogous MCP transport mode (stdio and HTTP)
- [CLI reference](./cli_reference.md) — all CLI flags
- [Configuration reference](./configuration.md) — full configuration options