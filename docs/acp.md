# ACP Protocol Core (`internal/acp`)

The `internal/acp` package implements a transport-agnostic [ACP (Agent Client Protocol)](https://agentclientprotocol.com) server speaking JSON-RPC 2.0 over newline-delimited JSON on an `io.Reader`/`io.Writer` pair (stdio-ready). All agent work is delegated to a `SessionBackend` interface implemented elsewhere; the package itself has no dependency on the agent or CLI code. Filesystem access is delegated to the project's `plugin.FileGuard` interface, implemented by `internal/security.FileGuard`.

> **Status:** The protocol core, the concrete backend ([ACP session manager](./acp_session.md), `internal/acp/session`) and the CLI wiring are implemented. Launch with `go-magnetar --acp` (stdio or ndjson HTTP transport); see [ACP server mode](./acp_mode.md).

## Package layout

| File | Responsibility |
|---|---|
| `internal/acp/acp.go` | `SessionBackend` interface, `Serve` entry point, request dispatch and method handlers |
| `internal/acp/registry.go` | `SessionRegistry` — process-scoped session/guard registry shared across `Serve` calls, `ServeWithRegistry` entry point |
| `internal/acp/load.go` | Optional `SessionLoader` interface, plain `ReplayMessage`/`ReplayToolCall` types, `session/load` handler and history replay |
| `internal/acp/list.go` | Optional `SessionLister`/`SessionDeleter`/`SessionTitler` interfaces, plain `SessionInfo` type, `session/list` handler (cwd filter, opaque-cursor pagination, updatedAt ordering), `session/delete` and `session/set_title` handlers |
| `internal/acp/title_test.go` | `session/set_title` success/error/notification tests and `session_info_update` forwarding tests |
| `internal/acp/auth.go` | Optional `AuthProvider` interface, `TerminalAuthDescriptor` type, terminal auth advertising (client capability gated), `AUTH_REQUIRED` (-32000) session gating and the `authenticate` handler |
| `internal/acp/auth_test.go` | Auth method advertising, client-capability gating, `AUTH_REQUIRED` error shape and `authenticate` delegation tests |
| `internal/acp/event.go` | `NotifyEvent` / `NotifyFunc` — structured streaming update contract shared with backends |
| `internal/acp/types.go` | JSON-RPC 2.0 and ACP request/response structs (unexported) |
| `internal/acp/errors.go` | `Err`-prefixed sentinel errors |
| `internal/acp/guardconfig.go` | Minimal `plugin.Config` used to construct per-session file guards |
| `internal/acp/acp_test.go` | End-to-end tests over `io.Pipe`/`bytes.Buffer` with a fake backend |
| `internal/acp/registry_test.go` | Shared-registry tests: cross-connection prompt/fs/cancel, concurrent connections, guard close-exactly-once, private-registry isolation |
| `internal/acp/load_test.go` | `session/load` capability, validation, replay-ordering, idle re-load re-replay, in-flight-prompt rejection and guard-leak tests with fake loader backends |
| `internal/acp/list_test.go` | `session/list` capability shape, filtering, opaque-cursor pagination, updatedAt ordering, field and error-mapping tests; `session/delete` success/idempotency/busy/guard-drop tests with fake lister/deleter backends |
| `internal/acp/testdata/SessionLoader.go` | mockery-generated mock of the optional `SessionLoader` interface |
| `internal/acp/testdata/SessionLister.go` | mockery-generated mock of the optional `SessionLister` interface |
| `internal/acp/testdata/SessionDeleter.go` | mockery-generated mock of the optional `SessionDeleter` interface |
| `internal/acp/testdata/SessionTitler.go` | mockery-generated mock of the optional `SessionTitler` interface |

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
// "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update",
// "session_info_update", "compaction".
// Chunk kinds use Text; tool kinds use ToolCallID (the LLM tool call id),
// Title (tool name), ToolKind (ACP kind: read/edit/execute/...), Status
// (pending/in_progress/completed/failed), RawInput (raw JSON arguments),
// Locations (file paths) and Content (tool output text on completion).
// Meta carries optional structured details (e.g. compaction message counts),
// forwarded as the ACP _meta extension field.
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
    Meta       map[string]any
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

// SessionLister is an OPTIONAL SessionBackend extension (list.go), following
// the same pattern. When the backend implements it, the server advertises
// agentCapabilities.sessionCapabilities.list={} and accepts session/list
// requests, per the ACP v1 session listing method.
type SessionLister interface {
    // ListSessions returns the sessions the agent knows about (live and
    // persisted) in a stable order. Must be safe concurrently with
    // prompts, loads and closes.
    ListSessions() ([]SessionInfo, error)
}

// SessionDeleter is an OPTIONAL SessionBackend extension (list.go). When
// the backend implements it, the server advertises
// agentCapabilities.sessionCapabilities.delete={} and accepts
// session/delete requests, per the ACP v1 session deletion method.
type SessionDeleter interface {
    // DeleteSession removes the session from history and persisted state.
    // Unknown or already-deleted IDs must succeed silently (idempotent).
    // A busy session may be refused with an error wrapping ErrSessionBusy.
    DeleteSession(sessionID string) error
}

// SessionTitler is an OPTIONAL SessionBackend extension (list.go). When the
// backend implements it, the server advertises
// agentCapabilities.sessionCapabilities.title={} and accepts
// session/set_title requests, per the ACP v1 session titles method.
type SessionTitler interface {
    // SetTitle sets a manual title overriding the auto-generated one; an
    // empty title clears the override. Unknown sessions wrap
    // ErrUnknownSession; invalid IDs wrap ErrInvalidSessionID.
    SetTitle(sessionID, title string) error
}

// SessionInfo describes one session in a session/list response. Plain types
// only. UpdatedAt is RFC3339: last prompt/creation activity for live
// sessions, the stored updatedAt (file mtime fallback) for persisted-only
// ones. Persisted means a history file exists (restorable via session/load).
// The wire shape follows the ACP SessionInfo: sessionId, cwd, title,
// updatedAt; Live/Busy/Persisted travel in _meta.
type SessionInfo struct {
    SessionID string
    Cwd       string
    Title     string
    UpdatedAt string
    Live      bool
    Busy      bool
    Persisted bool
}
```

`*session.Manager` satisfies `SessionLoader` via `LoadSession` (`internal/acp/session/load.go`) and the `SessionMessages` adapter (`internal/acp/session/replay.go`), `SessionLister` via `ListSessions` and `SessionDeleter` via `DeleteSession` (`internal/acp/session/list.go`), `SessionTitler` via `SetTitle` (`internal/acp/session/title.go`), and `AuthProvider` via `AuthMethods`/`AuthRequired`/`Authenticate` (`internal/acp/session/auth.go`); see [acp_session.md](./acp_session.md).

### Authentication (`auth.go`)

Terminal authentication per the [ACP auth RFD](https://agentclientprotocol.com/rfds/auth-methods) and the [ACP registry authentication requirements](https://github.com/agentclientprotocol/registry/blob/main/AUTHENTICATION.md):

```go
// AuthProvider is an OPTIONAL SessionBackend extension (auth.go), following
// the SessionLoader/SessionLister pattern. When the backend implements it:
//   - initialize advertises the backend's terminal auth methods in
//     authMethods — but ONLY when the client declared
//     clientCapabilities.auth.terminal: true (top level of
//     clientCapabilities, NOT inside fs).
//   - session/new and session/load fail with the ACP AUTH_REQUIRED error
//     (-32000) while AuthRequired() reports true; the error data carries
//     {authMethods: [...]} so the client can start the auth flow.
//   - authenticate delegates to Authenticate(ctx, methodId).
type AuthProvider interface {
    AuthMethods() []TerminalAuthDescriptor
    AuthRequired() bool
    Authenticate(ctx context.Context, methodID string) error
}

// TerminalAuthDescriptor is the wire shape of a terminal auth method. The
// client launches the SAME configured agent program with Args appended and
// Env applied on top of the base launch environment; the descriptor never
// carries a command.
type TerminalAuthDescriptor struct {
    ID          string            `json:"id"`
    Name        string            `json:"name"`
    Description string            `json:"description,omitempty"`
    Type        string            `json:"type"` // always "terminal"
    Args        []string          `json:"args,omitempty"`
    Env         map[string]string `json:"env,omitempty"`
}
```

`NewTerminalSetupDescriptor()` builds the standard descriptor: `{id: "terminal-setup", type: "terminal", args: ["--setup"]}` — pointing at the agent's interactive configuration wizard. Terminal auth is **out-of-band**: the client runs `go-magnetar --acp --setup` (base args + descriptor args) in an interactive terminal, the wizard configures the LLM API key and exits (status 0 = success), then the client reconnects and re-initializes. Conforming clients never pass a terminal method to `authenticate`; `*session.Manager` rejects any `methodId` with `ErrInvalidAuthMethod` (`-32602`).

`*session.Manager.AuthRequired()` reports true while the active profile has no usable `llm.api_key` (empty or the `YOUR_API_KEY` placeholder; `$env:`/`$file:` references are resolved first). Backends without `AuthProvider` keep the historical behavior: `authMethods: []` and `authenticate` is a no-op success.

### Sentinel errors (`errors.go`)

| Error | When returned |
|---|---|
| `ErrNilBackend` | `Serve` called with a nil backend |
| `ErrNilStream` | `Serve` called with a nil input or output stream |
| `ErrInvalidParams` | Request parameters missing or malformed (JSON-RPC `-32602`) |
| `ErrUnknownSession` | Request references a session not created via `session/new` (or not restored via `session/load`) |
| `ErrInvalidSessionID` | `session/load` receives a session ID that is not a canonical UUID (also blocks path traversal) |
| `ErrSessionBusy` | `session/load` targets a registered session with an in-flight `session/prompt` on this connection (replaying a mutating history would race the live stream); an **idle** live session is re-replayed instead of rejected. Also returned by `session/delete` on a busy session and by backend load collisions (`ErrSessionExists` → `ErrSessionBusy`) |
| `ErrPathOutsideCwd` | Filesystem request targets a path outside the session cwd |
| `ErrAuthRequired` | `session/new` / `session/load` attempted while the backend requires authentication (ACP `AUTH_REQUIRED`, code `-32000`; error data carries the available auth methods) |
| `ErrInvalidAuthMethod` | `authenticate` receives an unknown methodId or a terminal method (terminal auth is out-of-band; maps to `-32602`) |

### Termination semantics

- **EOF on `in`** → clean return `nil` (after awaiting in-flight handlers).
- **Context cancellation** → returns `ctx.Err()`. Latency depends on the backend honoring `ctx` in `Prompt`: a backend that ignores `ctx` keeps `Serve` blocked until `Prompt` returns.
- **Non-EOF read errors** and **output write errors** (e.g. broken pipe) are returned wrapped with `%w`; a broken output stream terminates `Serve` instead of running forever. Late write failures from prompt goroutines are re-checked after in-flight handlers finish.
- Empty lines are skipped; large messages are supported (`bufio.Reader.ReadBytes('\n')`, no scanner buffer limit).

## Supported ACP methods

| Method | Kind | Behavior |
|---|---|---|
| `initialize` | request | Returns `protocolVersion: 1`, `agentCapabilities: {loadSession: <bool>, sessionCapabilities: {list?: {}, delete?: {}, title?: {}}, promptCapabilities: {image: false, audio: false, embeddedContext: true}}`, `authMethods: [...]`, and `agentInfo: {name: "go-magnetar", version: <version>}`. `loadSession` is `true` only when the backend implements the optional `SessionLoader` interface; `sessionCapabilities.list` / `delete` / `title` are advertised (as empty objects, per the ACP v1 shape) only when the backend implements `SessionLister` / `SessionDeleter` / `SessionTitler` (plain backends keep all capabilities off). `authMethods` carries the backend's terminal auth descriptors (see [Authentication](#authentication-authgo)) only when the backend implements `AuthProvider` **and** the client declared `clientCapabilities.auth.terminal: true`; otherwise it is `[]`. If the client requests a different protocol version, the server responds with its own version `1` (ACP version negotiation). |
| `authenticate` | request | Params `{methodId}`. Without an `AuthProvider` backend: no-op success `{}`. With `AuthProvider`: delegates to `backend.Authenticate`; `*session.Manager` rejects every methodId with `-32602` wrapping `ErrInvalidAuthMethod` — terminal auth is out-of-band (the client must launch the `--setup` wizard instead). |
| `session/new` | request | Params `{cwd, mcpServers}`. While the backend requires authentication (`AuthProvider.AuthRequired()`), fails with `-32000` (`AUTH_REQUIRED`) whose `data.authMethods` lists the available auth methods. Otherwise canonicalizes `cwd` (`filepath.Abs` + `EvalSymlinks`), creates a `security.FileGuard` bound to it with the cwd registered as the only `rw` directory rule (see [Filesystem sandbox](#filesystem-sandbox)), calls `backend.NewSession(ctx, cwd)`, returns `{sessionId}`. `mcpServers` is accepted but ignored. |
| `session/load` | request | Params `{sessionId, cwd, mcpServers}`. Requires the backend to implement `SessionLoader` (otherwise `-32601`). While the backend requires authentication, fails with `-32000` (`AUTH_REQUIRED`) like `session/new`. Validates `sessionId` as a **canonical UUID** (`uuid.Parse` plus round-trip check — urn/braced/uppercase forms, path separators and empty IDs are rejected with `-32602` wrapping `ErrInvalidSessionID`; anti path-traversal, the backend uses it as a filename). For an already-registered session the method is **idempotent**: an idle live session is re-replayed via `SessionMessages` without calling `backend.LoadSession` and without replacing its guard (clients such as Zed re-load live sessions to re-render history); a session with an in-flight `session/prompt` on this connection is rejected with `-32602` wrapping `ErrSessionBusy` (replaying a mutating history would race the live stream; in shared-registry HTTP mode prompts on other connections are covered by the backend's own busy check). For a new session it canonicalizes `cwd` exactly like `session/new` (`filepath.Abs` + `EvalSymlinks`; empty/non-resolvable cwd → `-32602`), calls `backend.LoadSession`, then `SessionMessages`, registers the session guard (same `sessionState` as `session/new`, so subsequent `session/prompt` and `fs/*` work), **replays the full stored history as `session/update` notifications before writing the response**, and returns `{}`. On any failure the created guard is closed (no leak). Errors wrapping `ErrUnknownSession`/`ErrInvalidSessionID`/`ErrSessionBusy` map to `-32602`; other backend failures to `-32603`. `mcpServers` is accepted but ignored (go-magnetar manages its MCP connections itself). |
| `session/list` | request | Params `{cwd?, cursor?}` — all optional. Requires the backend to implement `SessionLister` (otherwise `-32601`). Returns `{sessions: [{sessionId, cwd, title?, updatedAt?, _meta?}], nextCursor?}` per the ACP v1 SessionInfo shape — live and persisted sessions ordered by `updatedAt`, most recent first (ties by session ID; entries without a timestamp sort last). `cwd` must be an absolute path and filters by canonical working directory (`filepath.Abs` + `EvalSymlinks`, like `session/new`; relative/non-resolvable cwd → `-32602`). Entries without a stored cwd (legacy bare-array files) are skipped: the spec requires `cwd` on every entry. `cursor` is an **opaque** base64 token from a previous `nextCursor` (invalid → `-32602`); the internal page size is 50. `_meta` carries the implementation-specific `live`, `busy` and `persisted` flags. Backend listing failures map to `-32603`. |
| `session/delete` | request | Params `{sessionId}`. Requires the backend to implement `SessionDeleter` (otherwise `-32601`). Removes the session from history: the backend deletes the persisted file from disk and closes a live session; the protocol layer drops its guard registration (subsequent `fs/*` and prompts fail as unknown). Deleting an unknown or already-deleted session **succeeds silently** (`{}`), per the spec. A busy session (in-flight/queued prompt) is refused with `-32602` wrapping `ErrSessionBusy` — cancel it first; a non-canonical-UUID ID is refused with `-32602` wrapping `ErrInvalidSessionID`. Other backend failures map to `-32603`. |
| `session/set_title` | request | Params `{sessionId, title}`. Requires the backend to implement `SessionTitler` (otherwise `-32601`). Sets a manual session title overriding the auto-generated one (whitespace-collapsed, truncated to 80 runes); an empty `title` clears the override. On success emits a `session_info_update` notification with the new title and returns `{}`. Unknown sessions / invalid IDs map to `-32602`; other backend failures to `-32603`. |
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
| `session_info_update` | `Title` (new session title) | `{"sessionUpdate": "session_info_update", "title": ...}` — emitted after the first prompt auto-generates the title and after `session/set_title` |
| `compaction` | `Text` (notice), `Meta` (`{"compaction":{"before":N,"after":M}}`) | `{"sessionUpdate": "agent_message_chunk", "content": {"type": "text", "text": ...}, "_meta": {...}}` — emitted when the agent compacts its working context; standard clients render the notice as text, aware clients react to `_meta`. The persisted full history is not affected |
| other kinds | `Text` | forwarded as a text chunk (forward-compatible) |

### History replay (`session/load`)

When `session/load` succeeds, the stored conversation is replayed as `session/update` notifications **before** the `session/load` response is written. Ordering is guaranteed because dispatch handles non-prompt methods sequentially and all writes go through the same mutex-serialized output path. In HTTP mode the replay fits within the same POST stream (`Serve` writes everything to the connection's output writer).

Replay rules per stored message (`replayHistory` in `load.go`):

| Stored role | Emitted updates |
|---|---|
| `user` | one `user_message_chunk` with the full content as a single chunk (empty content skipped) |
| `assistant` (text) | one `agent_message_chunk` with the full content |
| `assistant` (tool calls) | per call: `tool_call` with `status: "completed"` when a stored tool result exists, `"failed"` otherwise (cancelled turn — the update carries a cancellation notice), `title` = tool name, `kind` from the tool-kind mapping, `rawInput` = raw JSON arguments (omitted for empty/invalid JSON), `locations` extracted from `path`/`filename`/`file`/`archive_path` — followed by a `tool_call_update` with the same status |
| `tool` | `tool_call_update` with `status: "completed"` and the output text as content, correlated by `ToolCallID`. JSON tool responses (`{"status":...,"result":...}`) are unwrapped to the `result` text; plain strings are forwarded as-is. Unlike live streaming, replayed output is **not truncated** — the client sees the full stored history. |
| `system` | **skipped** — the system prompt is rebuilt by the agent |

The replayed history is the agent's **archival full log** (`FullMessages()`), never the compacted working context — so every replayed `tool_call_update` is guaranteed to have its originating `tool_call` announcement, even after automatic compaction. A cancelled turn may leave assistant `tool_calls` without stored results in the persisted log; such calls are replayed as `failed` with a cancellation notice (the ACP tool call status enum has no dedicated "cancelled" value), while answered calls replay as `completed`. The agent's context trimming drops dangling chains before the next LLM request.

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
{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false,"sessionCapabilities":{},"promptCapabilities":{"image":false,"audio":false,"embeddedContext":true}},"authMethods":[],"agentInfo":{"name":"go-magnetar","version":"0.1.0"}}}
```

(The example backend implements only `SessionBackend`, so `loadSession` is `false` and `sessionCapabilities` is empty; a backend implementing `SessionLoader`/`SessionLister`/`SessionDeleter`/`SessionTitler` — e.g. `*session.Manager` — gets `loadSession: true` and `sessionCapabilities: {list: {}, delete: {}, title: {}}`.)

```json
{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp/project","mcpServers":[]}}
{"jsonrpc":"2.0","id":2,"result":{"sessionId":"session-1"}}
{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"session-1","prompt":[{"type":"text","text":"hello"}]}}
{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"session-1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"echo: hello"}}}}
{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}
```

Session listing and deletion (require `SessionLister`/`SessionDeleter` backends such as `*session.Manager`):

```json
{"jsonrpc":"2.0","id":4,"method":"session/list","params":{"cwd":"/tmp/project"}}
{"jsonrpc":"2.0","id":4,"result":{"sessions":[{"sessionId":"3f2b...","cwd":"/tmp/project","updatedAt":"2026-01-01T12:00:00Z","_meta":{"live":true,"busy":false,"persisted":true}}]}}
{"jsonrpc":"2.0","id":5,"method":"session/delete","params":{"sessionId":"3f2b..."}}
{"jsonrpc":"2.0","id":5,"result":{}}
```

## Known limitations

- The `jsonrpc: "2.0"` field of incoming messages is not validated.
- A message with `id: null` is treated as a request (JSON-RPC notifications must omit `id` entirely).
- After context cancellation, the reader goroutine may linger on a blocked `Read` until the next read completes or the stream owner closes it.
- `backend.Cancel` runs on the dispatch loop; a slow `Cancel` implementation delays subsequent messages.
- Only protocol version 1 is supported; image and audio prompt content are not supported. `session/load` is implemented at the protocol layer and advertised when the backend implements `SessionLoader` (`*session.Manager` does). The CLI (`acpFlow`) constructs the manager via `session.NewManagerWithStore`, so resuming works end-to-end in `--acp` mode — see [acp_session.md](./acp_session.md#session-persistence).
- If `SessionMessages` fails after a successful backend `LoadSession`, the backend-side session stays registered while the protocol layer returns an error. A retry with the same ID re-reads the history (idle live sessions are re-replayed, not rejected); if the history read keeps failing, `session/delete` (or `Manager.CloseSession` for embedders) removes the stranded session. Excess idle sessions are reclaimed by the manager's retention limit (`acp.session.max_sessions`, default 30).
- The in-flight prompt check for `session/load` is per connection: in shared-registry (HTTP) mode a prompt running on another POST is not visible to the protocol layer; the backend's own busy validation (`session.Manager` rejects loads of live IDs) is the second line of defense there.
- Backend retention eviction does not prune the protocol-layer `SessionRegistry`: in HTTP mode an evicted session's registry entry (cwd + `fs/*` guard) stays until shutdown. A prompt on the evicted ID fails with `ErrUnknownSession` from the backend; `session/load` restores it (the protocol layer re-registers the guard). `session/delete` does drop the registry entry.
- The listing reflects backend state; protocol-registry-only entries (e.g. a guard registered by a failed load) are not listed. There is no `session/close` or `session/resume` RPC yet.
- Session titles are auto-generated from the first user message (no LLM): whitespace-collapsed, truncated to 80 runes at a word boundary, command-like inputs (`/...`) skipped. The auto title is immutable after the first assignment; `session/set_title` sets a manual override. `session_info_update` notifications carry only `title` (no `updatedAt` field yet).
- Replayed tool-call state in the per-session tool map is never pruned (matches the existing live-streaming behavior).
- Session state (guard registry used by `session/prompt` and `fs/*` validation) lives in the protocol layer, not in the backend. Plain `Serve`/`ServeWithBinder` keep it **per connection**; the CLI's HTTP mode passes a shared `SessionRegistry` via `ServeWithRegistry`, so session IDs work across POSTs (see [ACP server mode](./acp_mode.md#http-sessions-across-posts)). Embedders that call `Serve` per request without a shared registry still get per-connection isolation.
- Filesystem containment is lexical (directory rules): symlinks inside the session cwd pointing outside it are followed by the OS, consistent with the project-wide FileGuard security model.
