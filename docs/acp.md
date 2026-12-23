# ACP Protocol Core (`internal/acp`)

The `internal/acp` package implements a transport-agnostic [ACP (Agent Client Protocol)](https://agentclientprotocol.com) server speaking JSON-RPC 2.0 over newline-delimited JSON on an `io.Reader`/`io.Writer` pair (stdio-ready). All agent work is delegated to a `SessionBackend` interface implemented elsewhere; the package itself has no dependency on the agent or CLI code. Filesystem access is delegated to the project's `plugin.FileGuard` interface, implemented by `internal/security.FileGuard`.

> **Status:** The protocol core, the concrete backend ([ACP session manager](./acp_session.md), `internal/acp/session`) and the CLI wiring are implemented. Launch with `go-magnetar --acp` (stdio or ndjson HTTP transport); see [ACP server mode](./acp_mode.md).

## Package layout

| File | Responsibility |
|---|---|
| `internal/acp/acp.go` | `SessionBackend` interface, `Serve` entry point, request dispatch and method handlers |
| `internal/acp/event.go` | `NotifyEvent` / `NotifyFunc` — structured streaming update contract shared with backends |
| `internal/acp/types.go` | JSON-RPC 2.0 and ACP request/response structs (unexported) |
| `internal/acp/errors.go` | `Err`-prefixed sentinel errors |
| `internal/acp/guardconfig.go` | Minimal `plugin.Config` used to construct per-session file guards |
| `internal/acp/acp_test.go` | End-to-end tests over `io.Pipe`/`bytes.Buffer` with a fake backend |

## Public API

```go
package acp

// SessionBackend abstracts agent sessions. Implemented by *session.Manager
// (internal/acp/session); uses only plain types.
type SessionBackend interface {
    // NewSession creates a new agent session rooted at cwd and returns its sessionID.
    NewSession(ctx context.Context, cwd string) (string, error)
    // Prompt runs a user prompt and returns the stop reason:
    // "end_turn", "cancelled" or "refusal".
    Prompt(ctx context.Context, sessionID, text string, notify NotifyFunc) (string, error)
    // Cancel cancels the in-flight prompt of the given session, if any.
    Cancel(sessionID string)
}

// NotifyFunc receives structured streaming updates during a prompt.
// It may be invoked concurrently from parallel tool execution goroutines.
type NotifyFunc func(ev NotifyEvent)

// NotifyEvent is a single streaming update. Kind is one of
// "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update".
// Chunk kinds use Text; tool kinds use ToolCallID (the LLM tool call id),
// Title (tool name), ToolKind (ACP kind: read/edit/execute/...), Status
// (pending/in_progress/completed/failed), RawInput (raw JSON arguments),
// Locations (file paths) and Content (tool output text on completion).
type NotifyEvent struct {
    Kind       string
    Text       string
    ToolCallID string
    Title      string
    ToolKind   string
    Status     string
    RawInput   json.RawMessage
    Locations  []string
    Content    string
}

// Serve reads newline-delimited JSON-RPC 2.0 requests from in and writes
// responses and notifications to out. version is reported in the initialize
// response. Blocks until ctx is cancelled or in reaches EOF.
func Serve(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend, version string) error
```

### Sentinel errors (`errors.go`)

| Error | When returned |
|---|---|
| `ErrNilBackend` | `Serve` called with a nil backend |
| `ErrNilStream` | `Serve` called with a nil input or output stream |
| `ErrInvalidParams` | Request parameters missing or malformed (JSON-RPC `-32602`) |
| `ErrUnknownSession` | Request references a session not created via `session/new` |
| `ErrPathOutsideCwd` | Filesystem request targets a path outside the session cwd |

### Termination semantics

- **EOF on `in`** → clean return `nil` (after awaiting in-flight handlers).
- **Context cancellation** → returns `ctx.Err()`. Latency depends on the backend honoring `ctx` in `Prompt`: a backend that ignores `ctx` keeps `Serve` blocked until `Prompt` returns.
- **Non-EOF read errors** and **output write errors** (e.g. broken pipe) are returned wrapped with `%w`; a broken output stream terminates `Serve` instead of running forever. Late write failures from prompt goroutines are re-checked after in-flight handlers finish.
- Empty lines are skipped; large messages are supported (`bufio.Reader.ReadBytes('\n')`, no scanner buffer limit).

## Supported ACP methods

| Method | Kind | Behavior |
|---|---|---|
| `initialize` | request | Returns `protocolVersion: 1`, `agentCapabilities: {loadSession: false, promptCapabilities: {image: false, audio: false, embeddedContext: true}}`, `authMethods: []`, and `agentInfo: {name: "go-magnetar", version: <version>}`. If the client requests a different protocol version, the server responds with its own version `1` (ACP version negotiation). |
| `authenticate` | request | Returns success `{}` — no authentication required. |
| `session/new` | request | Params `{cwd, mcpServers}`. Canonicalizes `cwd` (`filepath.Abs` + `EvalSymlinks`), creates a `security.FileGuard` bound to it with the cwd registered as the only `rw` directory rule (see [Filesystem sandbox](#filesystem-sandbox)), calls `backend.NewSession(ctx, cwd)`, returns `{sessionId}`. `mcpServers` is accepted but ignored. |
| `session/prompt` | request | Params `{sessionId, prompt: [...]}`. Concatenates `text` blocks and embedded `resource` text (joined with newlines), calls `backend.Prompt` with a notify closure bound to the session, returns `{stopReason}`. Runs in its own goroutine. |
| `session/cancel` | notification | Calls `backend.Cancel(sessionId)`. No response is written. The backend performs the cancellation; the prompt result then carries `stopReason: "cancelled"`. |
| `fs/read_text_file` | request | Reads a text file restricted to the session cwd via the session's `plugin.FileGuard`. Returns `{content}`. |
| `fs/write_text_file` | request | Writes a text file (mode `0600`) restricted to the session cwd via the session's `plugin.FileGuard`. Returns `{}`. |
| `session/request_permission` | **outgoing** request (agent → client) | Sent when a tool needs human approval (commands the `ExecGuard` flags as `ask` or that match no rule). Params `{sessionId, toolCall: {toolCallId, title, kind: "execute", status: "pending"}, options: [allow_once, reject_once]}`. The server waits for the client's response (correlated by JSON-RPC id); only a `selected` outcome with an `allow*` option approves. Rejection, `cancelled`, errors, context cancellation and stream shutdown all deny (fail-closed). An **incoming** `session/request_permission` request is rejected with `-32601`. |

Unknown methods return JSON-RPC error `-32601`; malformed JSON returns `-32700`; invalid params return `-32602`; backend failures return `-32603`. Errors never crash `Serve`.

## Streaming updates (`session/update`)

Every backend `notify(NotifyEvent)` callback is forwarded as a JSON-RPC **notification** with method `session/update` and params `{sessionId, update}`:

| Notify kind | Payload fields | `update` shape |
|---|---|---|
| `agent_message_chunk` | `Text` (answer delta) | `{"sessionUpdate": kind, "content": {"type": "text", "text": ...}}` |
| `agent_thought_chunk` | `Text` (reasoning delta) | same chunk shape |
| `tool_call` | `ToolCallID`, `Title`, `ToolKind`, `RawInput`, `Locations` | `{"sessionUpdate": "tool_call", "toolCallId": <id>, "title": <name>, "kind": <kind>, "status": "pending", "rawInput": {...}, "locations": [{"path": ...}]}` |
| `tool_call_update` | `ToolCallID`, `Status`, `Content` | `{"sessionUpdate": "tool_call_update", "toolCallId": <id>, "title": ..., "status": <status>, "content": [{"type": "content", "content": {"type": "text", "text": <output>}}]}` |
| other kinds | `Text` | forwarded as a text chunk (forward-compatible) |

Tool calls are tracked **per `ToolCallID`** (`map[sessionID]map[toolCallID]`), so interleaved updates for multiple concurrent tool calls within one session are attributed to the correct call. The `toolCallId` is the backend-provided LLM tool call id; events without an id get a synthesized `tool-N` id (monotonic counter) so the notification never carries an empty `toolCallId`. Updates reuse the `title` of the originating `tool_call` event. Tool call statuses follow the ACP lifecycle: `pending` → `in_progress` → `completed` / `failed`. The rich fields (`kind`, `rawInput`, `content`, `locations`) let IDE clients (e.g. Zed) render tool arguments, output and touched files.

## Concurrency model

- A reader goroutine decouples blocking reads from context cancellation.
- `session/prompt` requests run in their own goroutines, so multiple sessions can be prompted in parallel and client messages arriving mid-prompt (`session/cancel`, `fs/*`, permission responses) are handled without blocking.
- All other methods are handled sequentially in dispatch order, guaranteeing `session/new` completes before a subsequent `session/prompt` on the same stream.
- All writes to `out` are serialized by a mutex — concurrent prompts never interleave output. The stream on `out` contains **only** JSON-RPC messages; `Serve` never logs anywhere (no global printer usage).
- Filesystem requests are handled as **incoming** client requests. Permission requests (`session/request_permission`) are **outgoing** agent-to-client requests: a pending-request map correlates client responses (messages without a `method` field) by JSON-RPC id. On stream shutdown or context cancellation all pending waiters are released with a deny (fail-closed).
- The permission channel is bound via the `PermissionBinder` interface (`BindPermissions`): `ServeWithBinder` accepts an explicit binder (the `acp.AskService` stored in `plugin.State`); plain `Serve` falls back to the backend if it implements the interface. The session manager injects the ACP session ID into the prompt context (`acp.WithSessionID`) so tools bind permission requests to the correct session.

## Filesystem sandbox

Each session's filesystem access goes through the project's `plugin.FileGuard` interface, implemented by `internal/security.FileGuard`. At `session/new` time a guard is created bound to the canonicalized cwd with the cwd registered as the **only directory rule** (`{".": "rw"}` via `sessionGuardConfig`, resolved to the cwd by `NewFileGuard`):

- `fs/read_text_file` / `fs/write_text_file` first perform a lexical containment pre-check (`filepath.Rel`) in the ACP layer, then call `guard.ReadFile` / `guard.WriteFile`.
- The guard enforces its directory rules with a **deny-by-default** policy: any path outside the cwd matches no rule and is rejected with `security.ErrForbidden` **before** any file is read, created or truncated. `..` traversal and absolute paths outside the cwd are denied.
- Escape rejections (`security.ErrForbidden`) are mapped to JSON-RPC `-32602` with `ErrPathOutsideCwd`; other filesystem failures are internal errors (`-32603`).
- **Symlink limitation:** the guard's rules are lexical (`filepath.Clean` based). Symlinks inside the cwd that point outside it are followed by the OS and are not resolved by the guard. This matches the project-wide FileGuard security model (cooperative agent/IDE threat model); see [file-guard.md](./security/file-guard.md).
- Guards are closed when `Serve` returns, when `backend.NewSession` fails, and defensively if a backend reuses a session id (`Close` is a no-op for `security.FileGuard`, kept for interface compatibility).

See [security.md](./security.md) for the project-wide security model and the `FileGuard` access-control rules.

## Example

Minimal embedding of the protocol core over stdio:

```go
package main

import (
    "context"
    "os"

    "github.com/wmentor/go-magnetar/internal/acp"
)

type backend struct{}

func (b *backend) NewSession(ctx context.Context, cwd string) (string, error) {
    return "session-1", nil
}

func (b *backend) Prompt(ctx context.Context, sessionID, text string, notify acp.NotifyFunc) (string, error) {
    notify(acp.NotifyEvent{Kind: "agent_message_chunk", Text: "echo: " + text})
    return "end_turn", nil
}

func (b *backend) Cancel(sessionID string) {}

func main() {
    _ = acp.Serve(context.Background(), os.Stdin, os.Stdout, &backend{}, "0.1.0")
}
```

Example wire exchange (one JSON object per line):

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}
{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false,"promptCapabilities":{"image":false,"audio":false,"embeddedContext":true}},"authMethods":[],"agentInfo":{"name":"go-magnetar","version":"0.1.0"}}}
{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp/project","mcpServers":[]}}
{"jsonrpc":"2.0","id":2,"result":{"sessionId":"session-1"}}
{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"session-1","prompt":[{"type":"text","text":"hello"}]}}
{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"session-1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"echo: hello"}}}}
{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}
```

## Known limitations

- The `jsonrpc: "2.0"` field of incoming messages is not validated.
- A message with `id: null` is treated as a request (JSON-RPC notifications must omit `id` entirely).
- After context cancellation, the reader goroutine may linger on a blocked `Read` until the next read completes or the stream owner closes it.
- `backend.Cancel` runs on the dispatch loop; a slow `Cancel` implementation delays subsequent messages.
- Only protocol version 1 is supported; `loadSession`, image and audio prompt content are not supported. The session-manager persistence backend (`Manager.LoadSession`, opt-in auto-save) exists but is not wired to a `session/load` RPC method yet — see [acp_session.md](./acp_session.md#session-persistence).
- Session state (guard map used by `session/prompt` and `fs/*` validation) is kept **per `Serve` instance**, not in the backend. Over the HTTP transport each POST runs its own `Serve`, so requests referencing a session created in a previous POST are rejected with `ErrUnknownSession` — each POST body must be self-contained. See [ACP server mode](./acp_mode.md#http-session-caveat-important).
- Filesystem containment is lexical (directory rules): symlinks inside the session cwd pointing outside it are followed by the OS, consistent with the project-wide FileGuard security model.
