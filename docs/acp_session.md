# ACP Session Manager (`internal/acp/session`)

The `internal/acp/session` package bridges the existing chat agent (`internal/agent`) to the plain-typed `SessionBackend` interface defined by the [ACP protocol core](./acp.md). It manages multiple concurrent ACP sessions, each owning one chat agent instance, streams agent output to a notify callback and supports cancellation.

The package imports `internal/acp` only for the plain-typed `NotifyEvent`/`NotifyFunc` streaming contract (no dependency on the protocol server itself). The protocol core defines the backend interface; `*session.Manager` satisfies it method-for-method (verified by a compile-time assertion in `manager_test.go`).

> **Status:** The session manager is implemented, unit-tested and wired into the CLI: `acpFlow` (`internal/cmd/acp.go`) constructs it via `session.NewManager(state, agentName)` and passes it to the ACP protocol server (`acp.ServeWithBinder` / `acp.ServeWithRegistry`) when launched with `--acp`. See [ACP server mode](./acp_mode.md).

## Package layout

| File | Responsibility |
|---|---|
| `internal/acp/session/manager.go` | `Manager`, session lifecycle, prompt execution, cancellation, stop-reason constants, best-effort auto-save |
| `internal/acp/session/store.go` | `store` — atomic on-disk persistence of session histories under `<config_dir>/acp-sessions/`, envelope/legacy payload parsing |
| `internal/acp/session/load.go` | `Manager.LoadSession` — restores a persisted session under a client-requested UUID with strict ID/cwd validation; `mapLoadError` annotates lookup failures with the protocol-core sentinels (`acp.ErrUnknownSession`, `acp.ErrSessionBusy`) via multi-`%w` wrapping |
| `internal/acp/session/replay.go` | `Manager.SessionMessages` — `acp.SessionLoader` adapter converting `agent.Messages()` to plain `acp.ReplayMessage` values for `session/load` history replay; `ErrLoadNotSupported` |
| `internal/acp/session/notify.go` | `notifyHandler` — adapts `stream.Handler` + `stream.ToolLifecycleHandler` events to structured `acp.NotifyEvent` callbacks; notify-kind constants, tool-kind mapping, location/output extraction |
| `internal/acp/session/errors.go` | `Err`-prefixed sentinel errors and package doc comment |
| `internal/acp/session/manager_test.go` | Lifecycle, cancellation, refusal, history-persistence tests with fake HTTP infrastructure (no real LLM) |
| `internal/acp/session/store_test.go` | Auto-save, atomic write, permissions, envelope/legacy parsing tests |
| `internal/acp/session/load_test.go` | `LoadSession` validation, restore, cwd security, guard-leak and concurrency tests |
| `internal/acp/session/replay_test.go` | `SessionMessages` adapter tests: role/tool-call conversion, multi-part content flattening, unknown session, store-less manager |
| `internal/acp/session/notify_test.go` | Table-driven tests of the stream-event → notify-kind mapping |

## Public API

```go
package session

// NewManager creates a session manager that spawns agents named agentName
// using the shared plugin state. Persistence is disabled.
func NewManager(state *plugin.State, agentName string) *Manager

// NewManagerWithStore creates a session manager with disk persistence
// enabled under <dir>/acp-sessions/. An empty dir disables persistence.
func NewManagerWithStore(state *plugin.State, agentName, dir string) *Manager

// NewSession creates a new agent session and returns its unique session ID.
func (m *Manager) NewSession(ctx context.Context, cwd string) (string, error)

// LoadSession restores a persisted session under the client-requested
// sessionID (canonical UUID), rooted at cwd.
func (m *Manager) LoadSession(ctx context.Context, sessionID, cwd string) error

// SessionMessages returns the stored conversation of a registered session
// as plain acp.ReplayMessage values for the ACP session/load history replay.
func (m *Manager) SessionMessages(sessionID string) ([]acp.ReplayMessage, error)

// Prompt runs a user prompt in the given session, streaming agent output to
// notify, and returns the stop reason.
func (m *Manager) Prompt(ctx context.Context, sessionID, text string, notify acp.NotifyFunc) (string, error)

// Cancel cancels the in-flight prompt of the given session, if any.
func (m *Manager) Cancel(sessionID string)
```

`NewSession`/`Prompt`/`Cancel` match `acp.SessionBackend` exactly (see [acp.md](./acp.md#public-api)). `LoadSession` + `SessionMessages` together satisfy the optional `acp.SessionLoader` extension (compile-time assertion `var _ acp.SessionLoader = (*Manager)(nil)` in `replay.go`), detected by the protocol layer via an interface assertion — this enables the `session/load` RPC method and the `loadSession: true` capability (see [acp.md](./acp.md#history-replay-sessionload)).

### Sentinel errors (`errors.go`)

| Error | When returned |
|---|---|
| `ErrUnknownSession` | `Prompt` references a session ID not registered in the manager |
| `ErrNilState` | `NewSession`/`LoadSession` called on a `Manager` constructed with a nil `*plugin.State` |
| `ErrInvalidSessionID` | `LoadSession` receives an ID that is not a canonical UUID (also blocks path traversal) |
| `ErrSessionExists` | `LoadSession` ID collides with a registered session (checked atomically at registration) |
| `ErrSessionNotFound` | No persisted file exists for the requested ID |
| `ErrSessionCwdMismatch` | Requested cwd does not match the cwd stored in the session envelope |
| `ErrNoStore` | `LoadSession` called on a `Manager` without a persistence store |
| `ErrUnsupportedVersion` | Persisted envelope has a format version this build cannot read |
| `ErrInvalidSessionData` | Persisted payload is structurally invalid (e.g. envelope without messages) |
| `ErrLoadNotSupported` | `SessionMessages` called on a `Manager` without a persistence store (`replay.go`) |

Agent construction failures are wrapped with `%w` (e.g. `plugin.ErrAgentNotFound` propagates through `NewSession` and `LoadSession`).

### Stop reasons (`Prompt` return value)

Exported constants in `manager.go`:

| Constant | Value | Meaning | Returned error |
|---|---|---|---|
| `StopEndTurn` | `"end_turn"` | Agent finished its turn successfully | `nil` |
| `StopCancelled` | `"cancelled"` | Prompt context cancelled (deadline or `Cancel` called) | `nil` |
| `StopRefusal` | `"refusal"` | Agent failed with an error | wrapped error (so the caller can log it) |

Cancellation is detected via `errors.Is(err, context.Canceled)` / `errors.Is(err, context.DeadlineExceeded)` — `AskLoop` wraps context errors with `%w`, so the check works through the error chain. An unknown session ID returns `("", error wrapping ErrUnknownSession)` — no stop reason.

## Session lifecycle

- **`NewSession`** canonicalizes `cwd` (`filepath.Abs` + `filepath.EvalSymlinks`, idempotent — the ACP protocol layer canonicalizes before calling, doing it here keeps direct callers consistent), shallow-copies the shared plugin state (`state.Clone()`), creates a per-session `security.FileGuard` rooted at the canonical `cwd` (deny-by-default: `cwd` is the only `"rw"` rule, see `guardconfig.go` — an intentional mirror of the protocol-layer `acp/guardconfig.go`; the types cannot be shared because this package imports `acp`), binds it to the cloned state for read-only enforcement, and creates a chat agent via `agent.New(agentName, clonedState, nil)` (default options, not flow-derived). The agent is registered under a fresh `uuid.NewString()` ID. Project context (`AGENTS.md` / `CLAUDE.md`) is therefore loaded from the session `cwd`, and the shared startup state is never mutated.
- **`cwd` sandboxes agent file tools.** `Prompt` installs the session guard into the prompt context via `plugin.WithFileGuard`. Filesystem-aware tools (`file_read`, `file_write`, `edit`, `file_list`, `exec`, `system_grep`, `local_changes`, `smtp` attachments) resolve the effective sandbox via `state.RootFor(ctx)`, which prefers the context override over `state.Root`. Relative paths resolve against the session `cwd`; paths outside it are denied. This complements the protocol-level `fs/*` guards in the ACP core (see [acp.md](./acp.md#filesystem-sandbox)).
- **`Prompt`** looks up the session, serializes prompts within it, applies text preprocessors via `agent.ProcessInput` (same as the interactive REPL), then runs `agent.AskLoop` with a streaming handler. Conversation history persists in the agent instance across prompts within a session.
- **`Cancel`** cancels the context of the in-flight prompt. It is a no-op for idle or unknown sessions, safe to call repeatedly, and the session remains usable afterwards.
- **`LoadSession`** restores a persisted session under a client-requested ID. The ID must be a canonical UUID (`uuid.Parse` plus round-trip check — urn/braced/uppercase forms and path separators are rejected). The persisted file is read from `<config_dir>/acp-sessions/<sessionID>.json`. When the envelope stores a cwd, the requested cwd (canonicalized via `filepath.Abs` + `filepath.EvalSymlinks`, mirroring `handleSessionNew`) must match it; legacy bare-array files bind to the requested cwd. The session is built exactly like a fresh one (state clone, per-session `FileGuard`, chat agent), history is restored via `agent.SetMessages` **before** registration, and check-and-register is atomic under `Manager.mu` — concurrent loads of the same ID yield exactly one success, losers get `ErrSessionExists` and their freshly built guard is closed. On any failure after guard creation the guard is closed to avoid leaks. Persistence lookup failures are annotated by `mapLoadError` with the protocol-core sentinels using multi-`%w` wrapping: a missing persisted file additionally wraps `acp.ErrUnknownSession`, a live-session collision additionally wraps `acp.ErrSessionBusy` — the package-local sentinels stay in the chain, and the ACP protocol layer maps both to invalid-params (`-32602`) errors without importing this package.
- **`SessionMessages`** (`replay.go`) is the `acp.SessionLoader` adapter over `LoadSession`: the protocol layer calls it only after a successful `LoadSession` to obtain the history for `session/load` replay. It converts `agent.Messages()` (go-openai `ChatCompletionMessage`) to plain `acp.ReplayMessage`/`acp.ReplayToolCall` values — multi-part content is flattened to its text parts (joined with newlines, non-text parts skipped); reasoning content is not replayed. The history is read under the per-session prompt lock so it never races an in-flight prompt mutating the agent messages. Managers without a persistence store return `ErrLoadNotSupported`; unknown sessions return `ErrUnknownSession`.

## Session persistence

Persistence is opt-in via `NewManagerWithStore(state, agentName, configDir)`; `NewManager` keeps it disabled and `internal/cmd/acp.go` is unchanged.

- **Auto-save:** after every prompt ending with `StopEndTurn` or `StopCancelled` (partial progress), `agent.Messages()` is persisted while the session prompt lock is held. `StopRefusal` never saves. Save failures are logged via `Printer.Warn` and never fail the prompt.
- **Atomic writes:** the payload is written to a temp file in the same directory, `Sync`ed, then `os.Rename`d over the target; the temp file is always cleaned up, so a failed save never corrupts or partially overwrites an existing file. Files are `0o600`, the directory `0o700` (created lazily). The directory lives under the config dir, outside any session cwd sandbox.
- **On-disk format:** a versioned envelope `{"version":1,"cwd":"<canonical cwd>","messages":[...]}`. For backward compatibility with the `/session.save` chat command, bare `[]openai.ChatCompletionMessage` arrays are also accepted on load. Envelope files are validated strictly: unknown versions → `ErrUnsupportedVersion`, missing/null `messages` → `ErrInvalidSessionData`.
- **Security note:** loading a legacy bare-array file (no stored cwd) with an empty requested cwd yields an unsandboxed session, exactly like `NewSession("")`. Callers that require sandboxing must pass a non-empty cwd.

## Streaming notifications

`newNotifyHandler(notify)` (in `notify.go`) adapts the agent's `stream.Handler` events **and** the optional `stream.ToolLifecycleHandler` per-tool events to structured `acp.NotifyEvent` callbacks. Exported kind constants:

| Handler event | Notify kind (constant) | Payload |
|---|---|---|
| `OnContent` | `KindMessageChunk` = `"agent_message_chunk"` | `Text`: incremental LLM text delta |
| `OnReasoning` | `KindThoughtChunk` = `"agent_thought_chunk"` | `Text`: incremental reasoning delta |
| `OnToolCall` | `KindToolCall` = `"tool_call"` | `ToolCallID` (LLM tool call id), `Title` (tool name), `ToolKind`, `Status: "pending"`, `RawInput` (raw JSON arguments), `Locations` (file paths) |
| `OnToolStart` (lifecycle) | `KindToolCallUpdate` = `"tool_call_update"` | `Status: "in_progress"` when the call executes; `Status: "failed"` with a skip reason when it was filtered (unknown tool / duplicate / rate limit) |
| `OnToolFinish` (lifecycle) | `KindToolCallUpdate` | `Status: "completed"` / `"failed"`, `Content`: tool output text (extracted from the JSON tool response, truncated at 64 KiB) |
| `OnComplete` | `KindToolCallUpdate` | defensive flush: `"completed"` for calls that never received a finish event (normally a no-op) |
| `OnError` | *(none)* | no-op; failures are reported via the `Prompt` return value (`"refusal"` + error) |

Tool attribution is **per LLM tool call ID**: the handler keeps a `map[toolCallID]` of announced calls awaiting finish, so interleaved updates for parallel tool calls are attributed correctly. Calls without an LLM-provided id get a synthesized `call-N` id.

The tool kind mapping (`toolKind`) classifies tools for the IDE UI: `file_read` → `read`; `file_write`/`edit` → `edit`; `exec` → `execute`; grep/gopls/search tools → `search`; fetch-style tools (`web_fetch`, `github_*`, `gitlab_*`, `jira_*`, `confluence_*`, `cve`) → `fetch`; sub-agents and flows → `think`; everything else → `other`. File locations are extracted from the `path`/`filename`/`file`/`archive_path` argument fields.

Notes:

- Lifecycle callbacks may run **concurrently** from parallel tool execution goroutines; the handler's mutex guards the pending map and serializes notify invocations. The protocol layer additionally serializes writes to the client stream.
- A **nil notify callback** is tolerated: events are tracked but not sent.

## Concurrency model

- `Manager.mu` guards only the session map — lookups are short and never held during agent work.
- Each session's `mu` serializes prompts **within** that session; different sessions run in parallel.
- Each session's `cancelMu` guards the stored `context.CancelFunc` independently of the prompt lock, so `Cancel` never blocks behind a running prompt.
- `Manager` is safe for concurrent use and never prints to stdout — stdio is reserved for the protocol channel.

## Example

```go
package main

import (
    "context"
    "fmt"

    "github.com/wmentor/go-magnetar/internal/acp"
    "github.com/wmentor/go-magnetar/internal/acp/session"
    "github.com/wmentor/go-magnetar/internal/plugin"
)

func run(state *plugin.State) error {
    m := session.NewManager(state, "default")

    id, err := m.NewSession(context.Background(), "/tmp/project")
    if err != nil {
        return fmt.Errorf("create session: %w", err)
    }

    reason, err := m.Prompt(context.Background(), id, "What is go-magnetar?",
        func(ev acp.NotifyEvent) {
            fmt.Printf("[%s] %s %s\n", ev.Kind, ev.ToolCallID, ev.Text) // protocol layer emits session/update
        })
    if err != nil {
        return fmt.Errorf("prompt (%s): %w", reason, err)
    }

    fmt.Println("stop reason:", reason) // "end_turn"
    return nil
}
```

`*session.Manager` is passed directly as the `backend` argument by `acpFlow` (`internal/cmd/acp.go`) — to `acp.ServeWithBinder` in stdio mode and to `acp.ServeWithRegistry` (with a process-scoped `acp.SessionRegistry` shared across POSTs) in HTTP mode; a compile-time assertion `var _ acp.SessionBackend = (*session.Manager)(nil)` in that file enforces the contract.

## Testing

Tests live in the same package and use fake infrastructure (`plugin.ClientFactory` with canned HTTP responses) — no real LLM is contacted:

- Session lifecycle: create, unique UUID IDs, unknown agent, nil state.
- Unknown-session prompt → `ErrUnknownSession`.
- `Cancel` on idle/unknown sessions is an idempotent no-op; the session stays usable.
- In-flight `Cancel` → `"cancelled"` with nil error; session reusable afterwards.
- Agent error → `"refusal"` with wrapped error.
- Conversation history persists across prompts within a session.
- Persistence: envelope round-trip, `0o600`/`0o700` permissions, atomic-save failure leaves no partial/temp files, auto-save on `end_turn`/`cancelled` only, save failure does not fail the prompt, no persistence without a store.
- `LoadSession`: strict canonical-UUID validation (traversal/urn/braced forms), live-ID collision, missing/corrupt file, unsupported version, null messages, cwd mismatch and symlink canonicalization, legacy bare-array restore, history visible to subsequent prompts, guard closed on failed load/collision, concurrent same-ID loads yield exactly one success, concurrent load + prompt on different sessions.
- Table-driven mapping tests for every `notifyHandler` event (including per-tool lifecycle attribution, skipped calls, execution errors, defensive flush), tool-kind mapping, location extraction, output extraction/truncation, and nil callback.
- `SessionMessages`: role/content/tool-call conversion to plain replay types, multi-part content flattening, unknown session → `ErrUnknownSession`, store-less manager → `ErrLoadNotSupported`.
- Compile-time assertions that `*Manager` satisfies the backend contract and the optional `acp.SessionLoader` extension.

Run with `make test`.

## Known limitations

- **No session eviction:** sessions are never removed from the map, so it grows unboundedly over the process lifetime. A close/eviction mechanism is planned at the wiring/protocol level.
- **CLI persistence wiring pending:** the `session/load` RPC method is implemented in the protocol core and `*Manager` satisfies `acp.SessionLoader`, so `loadSession: true` is advertised. But `acpFlow` still constructs the manager via `session.NewManager` (no store), so in `--acp` mode every load fails with `ErrNoStore` until the CLI switches to `NewManagerWithStore`.
- **Stranded backend session on history-read failure:** if `SessionMessages` fails after a successful `LoadSession`, the backend session stays registered while the protocol layer returns an error; a retry with the same ID hits `ErrSessionExists` (mapped to busy). There is no unregister API yet.
- **Cancel startup window:** a `Cancel` arriving between the `Prompt` session lookup and the cancel-handle store is a silent no-op (benign — the prompt has not started agent work yet).
- **Tool output only:** tool results are forwarded as text content blocks; diff-style content (`type: "diff"`) for edit tools is not yet emitted.
