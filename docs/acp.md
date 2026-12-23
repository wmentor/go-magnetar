# ACP Protocol Core (`internal/acp`)

The `internal/acp` package implements a transport-agnostic [ACP (Agent Client Protocol)](https://agentclientprotocol.com) server speaking JSON-RPC 2.0 over newline-delimited JSON on an `io.Reader`/`io.Writer` pair (stdio-ready). All agent work is delegated to a `SessionBackend` interface implemented elsewhere; the package itself has no dependency on the agent or CLI code. Filesystem access is delegated to the project's `plugin.FileGuard` interface, implemented by `internal/security.FileGuard`.

> **Status:** The protocol core, the concrete backend ([ACP session manager](./acp_session.md), `internal/acp/session`) and the CLI wiring are implemented. Launch with `go-magnetar --acp` (stdio or ndjson HTTP transport); see [ACP server mode](./acp_mode.md).

## Package layout

| File | Responsibility |
|---|---|
| `internal/acp/acp.go` | `SessionBackend` interface, `Serve` entry point, request dispatch and method handlers |
| `internal/acp/registry.go` | `SessionRegistry` — process-scoped session/guard registry shared across `Serve` calls, `ServeWithRegistry` entry point |
| `internal/acp/load.go` | Optional `SessionLoader` interface, plain `ReplayMessage`/`ReplayToolCall` types, `session/load` handler and history replay |
| `internal/acp/event.go` | `NotifyEvent` / `NotifyFunc` — structured streaming update contract shared with backends |
| `internal/acp/types.go` | JSON-RPC 2.0 and ACP request/response structs (unexported) |
| `internal/acp/errors.go` | `Err`-prefixed sentinel errors |
| `internal/acp/guardconfig.go` | Minimal `plugin.Config` used to construct per-session file guards |
| `internal/acp/acp_test.go` | End-to-end tests over `io.Pipe`/`bytes.Buffer` with a fake backend |
| `internal/acp/registry_test.go` | Shared-registry tests: cross-connection prompt/fs/cancel, concurrent connections, guard close-exactly-once, private-registry isolation |
| `internal/acp/load_test.go` | `session/load` capability, validation, replay-ordering, busy-session and guard-leak tests with fake loader backends |
| `internal/acp/testdata/SessionLoader.go` | mockery-generated mock of the optional `SessionLoader` interface |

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

// ServeWithBinder is Serve with an explicit permission binder. When binder
// is non-nil it is bound to this connection's outgoing permission channel
// for the duration of the call; otherwise the backend itself is used if it
// implements PermissionBinder.
func ServeWithBinder(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend, version string, binder PermissionBinder) error

// SessionRegistry (registry.go) is a process-scoped, mutex-protected registry
// of per-session filesystem state (canonical cwd + plugin.FileGuard), shared
// across multiple Serve calls. Created via NewSessionRegistry(); the owner
// closes all guards exactly once via CloseAll() on process shutdown, or
// removes a single session via Close(sessionID).
type SessionRegistry struct{ /* ... */ }

func NewSessionRegistry() *SessionRegistry
func (r *SessionRegistry) Close(sessionID string) // close one session's guard (no-op for unknown IDs)
func (r *SessionRegistry) CloseAll()              // close every guard exactly once, empty the registry

// ServeWithRegistry is ServeWithBinder with a shared session registry.
// Sessions created via session/new (or session/load) are registered in reg,
// so session IDs (and their cwd guards) remain valid across Serve calls —
// the requirement for HTTP mode, where every POST runs a fresh Serve.
// Guards are NOT closed when this call returns; the registry owner closes
// them via reg.CloseAll on shutdown. A nil reg falls back to the
// per-connection behavior of ServeWithBinder (stdio semantics).
func ServeWithRegistry(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend,
    version string, binder PermissionBinder, reg *SessionRegistry) error

// SessionLoader is an OPTIONAL SessionBackend extension (load.go), following
// the PermissionBinder pattern: SessionBackend itself is unchanged, so
// existing backends and mocks keep compiling. When the backend implements
// it, the server advertises agentCapabilities.loadSession=true and accepts
// session/load requests.
type SessionLoader interface {
    // LoadSession restores the persisted session under the given canonical
    // UUID sessionID rooted at the canonical cwd. Must fail for unknown
    // persisted sessions and must not replace a live session.
    LoadSession(ctx context.Context, sessionID, cwd string) error
    // SessionMessages returns the full stored history in conversation order.
    // Called only after a successful LoadSession.
    SessionMessages(sessionID string) ([]ReplayMessage, error)
}

// ReplayMessage is one stored conversation message replayed during
// session/load. Plain types only — the protocol core stays decoupled from
// agent internals (go-openai types are converted by the backend adapter).
// Role is "user", "assistant", "tool" or "system".
type ReplayMessage struct {
    Role       string
    Content    string
    ToolCallID string
    ToolCalls  []ReplayToolCall
}

// ReplayToolCall is one tool call requested by an assistant message.
type ReplayToolCall struct {
    ID        string // LLM tool call id
    Name      string // tool name
    Arguments string // raw JSON arguments string
}
```

`*session.Manager` satisfies `SessionLoader` via `LoadSession` (`internal/acp/session/load.go`) and the `SessionMessages` adapter (`internal/acp/session/replay.go`); see [acp_session.md](./acp_session.md).

### Sentinel errors (`errors.go`)

| Error | When returned |
|---|---|
| `ErrNilBackend` | `Serve` called with a nil backend |
| `ErrNilStream` | `Serve` called with a nil input or output stream |
| `ErrInvalidParams` | Request parameters missing or malformed (JSON-RPC `-32602`) |
| `ErrUnknownSession` | Request references a session not created via `session/new` (or not restored via `session/load`) |
| `ErrInvalidSessionID` | `session/load` receives a session ID that is not a canonical UUID (also blocks path traversal) |
| `ErrSessionBusy` | `session/load` targets a session that is already registered in the session registry (per-connection for `Serve`/`ServeWithBinder`, process-wide for `ServeWithRegistry`; may have an in-flight prompt) |
| `ErrPathOutsideCwd` | Filesystem request targets a path outside the session cwd |

### Termination semantics

- **EOF on `in`** → clean return `nil` (after awaiting in-flight handlers).
- **Context cancellation** → returns `ctx.Err()`. Latency depends on the backend honoring `ctx` in `Prompt`: a backend that ignores `ctx` keeps `Serve` blocked until `Prompt` returns.
- **Non-EOF read errors** and **output write errors** (e.g. broken pipe) are returned wrapped with `%w`; a broken output stream terminates `Serve` instead of running forever. Late write failures from prompt goroutines are re-checked after in-flight handlers finish.
- Empty lines are skipped; large messages are supported (`bufio.Reader.ReadBytes('\n')`, no scanner buffer limit).

## Supported ACP methods

| Method | Kind | Behavior |
|---|---|---|
| `initialize` | request | Returns `protocolVersion: 1`, `agentCapabilities: {loadSession: <bool>, promptCapabilities: {image: false, audio: false, embeddedContext: true}}`, `authMethods: []`, and `agentInfo: {name: "go-magnetar", version: <version>}`. `loadSession` is `true` only when the backend implements the optional `SessionLoader` interface, `false` otherwise (plain backends keep the capability off). If the client requests a different protocol version, the server responds with its own version `1` (ACP version negotiation). |
| `authenticate` | request | Returns success `{}` — no authentication required. |
| `session/new` | request | Params `{cwd, mcpServers}`. Canonicalizes `cwd` (`filepath.Abs` + `EvalSymlinks`), creates a `security.FileGuard` bound to it with the cwd registered as the only `rw` directory rule (see [Filesystem sandbox](#filesystem-sandbox)), calls `backend.NewSession(ctx, cwd)`, returns `{sessionId}`. `mcpServers` is accepted but ignored. |
| `session/load` | request | Params `{sessionId, cwd, mcpServers}`. Requires the backend to implement `SessionLoader` (otherwise `-32601`). Validates `sessionId` as a **canonical UUID** (`uuid.Parse` plus round-trip check — urn/braced/uppercase forms, path separators and empty IDs are rejected with `-32602` wrapping `ErrInvalidSessionID`; anti path-traversal, the backend uses it as a filename). Rejects already-registered sessions with `-32602` wrapping `ErrSessionBusy` (never silently replaces a live session that may have an in-flight prompt; with a shared registry the check spans all connections/POSTs). Canonicalizes `cwd` exactly like `session/new` (`filepath.Abs` + `EvalSymlinks`; empty/non-resolvable cwd → `-32602`). Calls `backend.LoadSession`, then `SessionMessages`, registers the session guard (same `sessionState` as `session/new`, so subsequent `session/prompt` and `fs/*` work), **replays the full stored history as `session/update` notifications before writing the response**, and returns `{}`. On any failure the created guard is closed (no leak). Errors wrapping `ErrUnknownSession`/`ErrInvalidSessionID`/`ErrSessionBusy` map to `-32602`; other backend failures to `-32603`. `mcpServers` is accepted but ignored (go-magnetar manages its MCP connections itself). |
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

### History replay (`session/load`)

When `session/load` succeeds, the stored conversation is replayed as `session/update` notifications **before** the `session/load` response is written. Ordering is guaranteed because dispatch handles non-prompt methods sequentially and all writes go through the same mutex-serialized output path. In HTTP mode the replay fits within the same POST stream (`Serve` writes everything to the connection's output writer).

Replay rules per stored message (`replayHistory` in `load.go`):

| Stored role | Emitted updates |
|---|---|
| `user` | one `user_message_chunk` with the full content as a single chunk (empty content skipped) |
| `assistant` (text) | one `agent_message_chunk` with the full content |
| `assistant` (tool calls) | per call: `tool_call` with `status: "completed"`, `title` = tool name, `kind` from the tool-kind mapping, `rawInput` = raw JSON arguments (omitted for empty/invalid JSON), `locations` extracted from `path`/`filename`/`file`/`archive_path` — followed by a `tool_call_update` with `status: "completed"` |
| `tool` | `tool_call_update` with `status: "completed"` and the output text as content, correlated by `ToolCallID`. JSON tool responses (`{"status":...,"result":...}`) are unwrapped to the `result` text; plain strings are forwarded as-is. Unlike live streaming, replayed output is **not truncated** — the client sees the full stored history. |
| `system` | **skipped** — the system prompt is rebuilt by the agent |

Reasoning/thought content is not persisted, so no `agent_thought_chunk` notifications are replayed. The tool-kind mapping mirrors the session manager's live-streaming handler (`internal/acp/session/notify.go`); the protocol core keeps its own copy to stay decoupled from the session package (which imports `acp`).

Tool calls are tracked **per `ToolCallID`** (`map[sessionID]map[toolCallID]`), so interleaved updates for multiple concurrent tool calls within one session are attributed to the correct call. The `toolCallId` is the backend-provided LLM tool call id; events without an id get a synthesized `tool-N` id (monotonic counter) so the notification never carries an empty `toolCallId`. Updates reuse the `title` of the originating `tool_call` event. Tool call statuses follow the ACP lifecycle: `pending` → `in_progress` → `completed` / `failed`. The rich fields (`kind`, `rawInput`, `content`, `locations`) let IDE clients (e.g. Zed) render tool arguments, output and touched files.

## Concurrency model

- A reader goroutine decouples blocking reads from context cancellation.
- `session/prompt` requests run in their own goroutines, so multiple sessions can be prompted in parallel and client messages arriving mid-prompt (`session/cancel`, `fs/*`, permission responses) are handled without blocking.
- All other methods are handled sequentially in dispatch order, guaranteeing `session/new` completes before a subsequent `session/prompt` on the same stream, and that all `session/load` replay notifications precede the `session/load` response.
- All writes to `out` are serialized by a mutex — concurrent prompts never interleave output. The stream on `out` contains **only** JSON-RPC messages; `Serve` never logs anywhere (no global printer usage).
- Filesystem requests are handled as **incoming** client requests. Permission requests (`session/request_permission`) are **outgoing** agent-to-client requests: a pending-request map correlates client responses (messages without a `method` field) by JSON-RPC id. On stream shutdown or context cancellation all pending waiters are released with a deny (fail-closed).
- The permission channel is bound via the `PermissionBinder` interface (`BindPermissions`): `ServeWithBinder` accepts an explicit binder (the `acp.AskService` stored in `plugin.State`); plain `Serve` falls back to the backend if it implements the interface. The session manager injects the ACP session ID into the prompt context (`acp.WithSessionID`) so tools bind permission requests to the correct session.
- Session state (canonical cwd + `FileGuard` per session ID) lives in a `SessionRegistry`. `Serve`/`ServeWithBinder` use a **private per-connection registry** whose guards are closed when the call returns (stdio semantics). `ServeWithRegistry` uses a **shared, mutex-protected registry** so concurrent `Serve` calls (e.g. parallel HTTP POSTs prompting different sessions) resolve session IDs race-free; the registry owner closes guards on process shutdown. Per-connection tool-call tracking is always released when the call returns, even with a shared registry.

## Filesystem sandbox

Each session's filesystem access goes through the project's `plugin.FileGuard` interface, implemented by `internal/security.FileGuard`. At `session/new` time a guard is created bound to the canonicalized cwd with the cwd registered as the **only directory rule** (`{".": "rw"}` via `sessionGuardConfig`, resolved to the cwd by `NewFileGuard`):

- `fs/read_text_file` / `fs/write_text_file` first perform a lexical containment pre-check (`filepath.Rel`) in the ACP layer, then call `guard.ReadFile` / `guard.WriteFile`.
- The guard enforces its directory rules with a **deny-by-default** policy: any path outside the cwd matches no rule and is rejected with `security.ErrForbidden` **before** any file is read, created or truncated. `..` traversal and absolute paths outside the cwd are denied.
- Escape rejections (`security.ErrForbidden`) are mapped to JSON-RPC `-32602` with `ErrPathOutsideCwd`; other filesystem failures are internal errors (`-32603`).
- **Symlink limitation:** the guard's rules are lexical (`filepath.Clean` based). Symlinks inside the cwd that point outside it are followed by the OS and are not resolved by the guard. This matches the project-wide FileGuard security model (cooperative agent/IDE threat model); see [file-guard.md](./security/file-guard.md).
- Guard lifecycle: with the default per-connection registry (`Serve`/`ServeWithBinder`), guards are closed when `Serve` returns. With a shared registry (`ServeWithRegistry`), guards are **not** closed at the end of an individual call — the registry owner closes them exactly once via `CloseAll` on process shutdown (or `Close(sessionID)` for explicit removal). Guards are also closed when `backend.NewSession` fails, when `session/load` fails at any stage (backend load error or history read error), and defensively if a session id is re-registered (`Close` is a no-op for `security.FileGuard`, kept for interface compatibility).
- The protocol-layer guard config (`internal/acp/guardconfig.go`) intentionally mirrors the agent-side guard config (`internal/acp/session/guardconfig.go`): both build a guard with the session cwd as the only `rw` rule. The types cannot be shared directly because the session package imports `acp`; the two definitions are kept in sync.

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
```

(The example backend implements only `SessionBackend`, so `loadSession` is `false`; a backend implementing `SessionLoader` — e.g. `*session.Manager` — gets `loadSession: true`.)

```json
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
- Only protocol version 1 is supported; image and audio prompt content are not supported. `session/load` is implemented at the protocol layer and advertised when the backend implements `SessionLoader` (`*session.Manager` does). However, the CLI (`acpFlow`) still constructs the manager via `session.NewManager` (persistence disabled), so in `--acp` mode `loadSession: true` is advertised but every load fails with an internal error wrapping `session.ErrNoStore` until the CLI wiring enables `NewManagerWithStore` — see [acp_session.md](./acp_session.md#session-persistence).
- If `SessionMessages` fails after a successful backend `LoadSession`, the backend-side session stays registered while the protocol layer returns an error; a retry with the same ID is then rejected as busy (`ErrSessionExists` → `ErrSessionBusy`). There is no unregister API yet.
- Replayed tool-call state in the per-session tool map is never pruned (matches the existing live-streaming behavior).
- Session state (guard registry used by `session/prompt` and `fs/*` validation) lives in the protocol layer, not in the backend. Plain `Serve`/`ServeWithBinder` keep it **per connection**; the CLI's HTTP mode passes a shared `SessionRegistry` via `ServeWithRegistry`, so session IDs work across POSTs (see [ACP server mode](./acp_mode.md#http-sessions-across-posts)). Embedders that call `Serve` per request without a shared registry still get per-connection isolation.
- Filesystem containment is lexical (directory rules): symlinks inside the session cwd pointing outside it are followed by the OS, consistent with the project-wide FileGuard security model.
