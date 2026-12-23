# ACP Session Manager (`internal/acp/session`)

The `internal/acp/session` package bridges the existing chat agent (`internal/agent`) to the plain-typed `SessionBackend` interface defined by the [ACP protocol core](./acp.md). It manages multiple concurrent ACP sessions, each owning one chat agent instance, streams agent output to a notify callback and supports cancellation.

The package imports `internal/acp` only for the plain-typed `NotifyEvent`/`NotifyFunc` streaming contract (no dependency on the protocol server itself). The protocol core defines the backend interface; `*session.Manager` satisfies it method-for-method (verified by a compile-time assertion in `manager_test.go`).

> **Status:** The session manager is implemented, unit-tested and wired into the CLI: `acpFlow` (`internal/cmd/acp.go`) constructs it via `session.NewManager(state, agentName)` and passes it to `acp.Serve` when launched with `--acp`. See [ACP server mode](./acp_mode.md).

## Package layout

| File | Responsibility |
|---|---|
| `internal/acp/session/manager.go` | `Manager`, session lifecycle, prompt execution, cancellation, stop-reason constants |
| `internal/acp/session/notify.go` | `notifyHandler` — adapts `stream.Handler` + `stream.ToolLifecycleHandler` events to structured `acp.NotifyEvent` callbacks; notify-kind constants, tool-kind mapping, location/output extraction |
| `internal/acp/session/errors.go` | `Err`-prefixed sentinel errors and package doc comment |
| `internal/acp/session/manager_test.go` | Lifecycle, cancellation, refusal, history-persistence tests with fake HTTP infrastructure (no real LLM) |
| `internal/acp/session/notify_test.go` | Table-driven tests of the stream-event → notify-kind mapping |

## Public API

```go
package session

// NewManager creates a session manager that spawns agents named agentName
// using the shared plugin state.
func NewManager(state *plugin.State, agentName string) *Manager

// NewSession creates a new agent session and returns its unique session ID.
func (m *Manager) NewSession(ctx context.Context, cwd string) (string, error)

// Prompt runs a user prompt in the given session, streaming agent output to
// notify, and returns the stop reason.
func (m *Manager) Prompt(ctx context.Context, sessionID, text string, notify acp.NotifyFunc) (string, error)

// Cancel cancels the in-flight prompt of the given session, if any.
func (m *Manager) Cancel(sessionID string)
```

These signatures match `acp.SessionBackend` exactly (see [acp.md](./acp.md#public-api)).

### Sentinel errors (`errors.go`)

| Error | When returned |
|---|---|
| `ErrUnknownSession` | `Prompt` references a session ID not created via `NewSession` |
| `ErrNilState` | `NewSession` called on a `Manager` constructed with a nil `*plugin.State` |

Agent construction failures are wrapped with `%w` (e.g. `plugin.ErrAgentNotFound` propagates through `NewSession`).

### Stop reasons (`Prompt` return value)

Exported constants in `manager.go`:

| Constant | Value | Meaning | Returned error |
|---|---|---|---|
| `StopEndTurn` | `"end_turn"` | Agent finished its turn successfully | `nil` |
| `StopCancelled` | `"cancelled"` | Prompt context cancelled (deadline or `Cancel` called) | `nil` |
| `StopRefusal` | `"refusal"` | Agent failed with an error | wrapped error (so the caller can log it) |

Cancellation is detected via `errors.Is(err, context.Canceled)` / `errors.Is(err, context.DeadlineExceeded)` — `AskLoop` wraps context errors with `%w`, so the check works through the error chain. An unknown session ID returns `("", error wrapping ErrUnknownSession)` — no stop reason.

## Session lifecycle

- **`NewSession`** shallow-copies the shared plugin state (`state.Clone()`), creates a per-session `security.FileGuard` rooted at `cwd` (deny-by-default: `cwd` is the only `"rw"` rule, see `guardconfig.go`), binds it to the cloned state for read-only enforcement, and creates a chat agent via `agent.New(agentName, clonedState, nil)` (default options, not flow-derived). The agent is registered under a fresh `uuid.NewString()` ID. Project context (`AGENTS.md` / `CLAUDE.md`) is therefore loaded from the session `cwd`, and the shared startup state is never mutated.
- **`cwd` sandboxes agent file tools.** `Prompt` installs the session guard into the prompt context via `plugin.WithFileGuard`. Filesystem-aware tools (`file_read`, `file_write`, `edit`, `file_list`, `exec`, `system_grep`, `local_changes`, `smtp` attachments) resolve the effective sandbox via `state.RootFor(ctx)`, which prefers the context override over `state.Root`. Relative paths resolve against the session `cwd`; paths outside it are denied. This complements the protocol-level `fs/*` guards in the ACP core (see [acp.md](./acp.md#filesystem-sandbox)).
- **`Prompt`** looks up the session, serializes prompts within it, applies text preprocessors via `agent.ProcessInput` (same as the interactive REPL), then runs `agent.AskLoop` with a streaming handler. Conversation history persists in the agent instance across prompts within a session.
- **`Cancel`** cancels the context of the in-flight prompt. It is a no-op for idle or unknown sessions, safe to call repeatedly, and the session remains usable afterwards.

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

`*session.Manager` is passed directly as the `backend` argument of `acp.Serve` by `acpFlow` (`internal/cmd/acp.go`); a compile-time assertion `var _ acp.SessionBackend = (*session.Manager)(nil)` in that file enforces the contract.

## Testing

Tests live in the same package and use fake infrastructure (`plugin.ClientFactory` with canned HTTP responses) — no real LLM is contacted:

- Session lifecycle: create, unique UUID IDs, unknown agent, nil state.
- Unknown-session prompt → `ErrUnknownSession`.
- `Cancel` on idle/unknown sessions is an idempotent no-op; the session stays usable.
- In-flight `Cancel` → `"cancelled"` with nil error; session reusable afterwards.
- Agent error → `"refusal"` with wrapped error.
- Conversation history persists across prompts within a session.
- Table-driven mapping tests for every `notifyHandler` event (including per-tool lifecycle attribution, skipped calls, execution errors, defensive flush), tool-kind mapping, location extraction, output extraction/truncation, and nil callback.
- Compile-time assertion that `*Manager` satisfies the backend contract.

Run with `make test`.

## Known limitations

- **No session eviction:** sessions are never removed from the map, so it grows unboundedly over the process lifetime. A close/eviction mechanism is planned at the wiring/protocol level.
- **`cwd` ignored:** per-session working directories are not applied; agent file tools remain confined to the startup workdir guard (see above).
- **Cancel startup window:** a `Cancel` arriving between the `Prompt` session lookup and the cancel-handle store is a silent no-op (benign — the prompt has not started agent work yet).
- **Tool output only:** tool results are forwarded as text content blocks; diff-style content (`type: "diff"`) for edit tools is not yet emitted.
