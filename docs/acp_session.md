# ACP Session Manager (`internal/acp/session`)

The `internal/acp/session` package bridges the existing chat agent (`internal/agent`) to the plain-typed `SessionBackend` interface defined by the [ACP protocol core](./acp.md). It manages multiple concurrent ACP sessions, each owning one chat agent instance, streams agent output to a notify callback and supports cancellation.

The package imports `internal/acp` only for the plain-typed `NotifyEvent`/`NotifyFunc` streaming contract (no dependency on the protocol server itself). The protocol core defines the backend interface; `*session.Manager` satisfies it method-for-method (verified by a compile-time assertion in `manager_test.go`).

> **Status:** The session manager is implemented, unit-tested and wired into the CLI: `acpFlow` (`internal/cmd/acp.go`) constructs it via `session.NewManagerWithStore(state, agentName, configDir)` (persistence enabled), sets the unified retention limit (`acp.session.max_sessions`, default 30 — most recently active sessions kept in memory and on disk), passes it to the ACP protocol server (`acp.ServeWithBinder` over stdio) when launched with `--acp`, and closes all sessions on shutdown via `defer backend.CloseAll()`. See [ACP server mode](./acp_mode.md).

## Package layout

| File | Responsibility |
|---|---|
| `internal/acp/session/manager.go` | `Manager`, session lifecycle, prompt execution, cancellation, stop-reason constants, best-effort auto-save |
| `internal/acp/session/lifecycle.go` | `Manager.CloseSession` / `Manager.CloseAll`, retention eviction (`evictExcess` — least recently active idle sessions beyond the limit), per-session activity tracking |
| `internal/acp/session/store.go` | `store` — atomic on-disk persistence of session histories under `<config_dir>/acp-sessions/` (envelope with `updatedAt`), envelope/legacy payload parsing, `remove` (idempotent file delete), `prune` (retention) |
| `internal/acp/session/load.go` | `Manager.LoadSession` — restores a persisted session under a client-requested UUID with strict ID/cwd validation; `mapLoadError` annotates lookup failures with the protocol-core sentinels (`acp.ErrUnknownSession`, `acp.ErrSessionBusy`) via multi-`%w` wrapping |
| `internal/acp/session/list.go` | `Manager.ListSessions` — `acp.SessionLister` adapter returning live and persisted sessions as plain `acp.SessionInfo` values; `Manager.DeleteSession` — `acp.SessionDeleter` adapter (closes a live session, deletes the history file); `store.list` enumerates history files (canonical-UUID names only, corrupt payloads skipped); `DefaultMaxSessions` |
| `internal/acp/session/title.go` | `Manager.SetTitle` — `acp.SessionTitler` adapter (manual title override, immediate re-save); `deriveTitle` — auto title from the first user message (whitespace collapse, 80-rune word-boundary truncation, no LLM) |
| `internal/acp/session/replay.go` | `Manager.SessionMessages` — `acp.SessionLoader` adapter converting `agent.Messages()` to plain `acp.ReplayMessage` values for `session/load` history replay; `ErrLoadNotSupported` |
| `internal/acp/session/auth.go` | `Manager.AuthMethods` / `AuthRequired` / `Authenticate` — `acp.AuthProvider` adapter: terminal auth descriptor (`--setup` wizard), API-key presence check (`llm.api_key`, `$env:`/`$file:` resolved), out-of-band `authenticate` rejection |
| `internal/acp/session/auth_test.go` | `AuthRequired` table tests (missing/placeholder/configured/env-resolved keys, nil state), `AuthMethods` descriptor shape, `Authenticate` rejection tests |
| `internal/acp/session/notify.go` | `notifyHandler` — adapts `stream.Handler` + `stream.ToolLifecycleHandler` events to structured `acp.NotifyEvent` callbacks; notify-kind constants, tool-kind mapping, location/output extraction |
| `internal/acp/session/errors.go` | `Err`-prefixed sentinel errors and package doc comment |
| `internal/acp/session/manager_test.go` | Lifecycle, cancellation, refusal, history-persistence tests with fake HTTP infrastructure (no real LLM) |
| `internal/acp/session/lifecycle_test.go` | Close/eviction tests: idle/unknown/busy/double close, CloseAll with in-flight prompt, deterministic `evictExcess` (busy exempt, limit ≤ 0 disabled), eviction on registration, concurrent close+prompt |
| `internal/acp/session/store_test.go` | Auto-save, atomic write, permissions, envelope/legacy parsing tests |
| `internal/acp/session/load_test.go` | `LoadSession` validation, restore, cwd security, guard-leak and concurrency tests |
| `internal/acp/session/list_test.go` | `ListSessions` tests: empty/live/persisted/busy entries, close/eviction visibility, invalid-file skipping, legacy bare arrays, store-less managers, concurrent listing during prompts |
| `internal/acp/session/delete_test.go` | `DeleteSession` tests: live/persisted/unknown/busy/invalid-ID, file removal, idempotency; `store.prune` tests: most-recent retention, live exemption, disabled limits; save-triggers-prune integration |
| `internal/acp/session/title_test.go` | `deriveTitle`/`truncateTitle` table tests (whitespace, commands, multi-part, unicode), first-save auto title + `session_info_update` announcement, immutability, `SetTitle` override/clear/persistence, title survives load, legacy files derive on first save |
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

// CloseSession removes an idle session and closes its FileGuard exactly
// once. Unknown IDs are an idempotent no-op (nil); a session with an
// in-flight prompt is refused with ErrSessionBusy. The persisted history
// file is kept for LoadSession.
func (m *Manager) CloseSession(sessionID string) error

// CloseAll cancels in-flight prompts, waits for them to unwind, then closes
// all session guards exactly once and empties the session map. Persisted
// files are kept. Idempotent.
func (m *Manager) CloseAll()

// SetMaxSessions sets the unified retention limit: the max most recently
// active sessions stay in memory (older idle ones evicted on registration)
// and the max most recently updated history files stay on disk (older ones
// pruned after every save). Busy sessions are exempt. Zero/negative
// disables both. DefaultMaxSessions = 30. Call before sharing the manager.
func (m *Manager) SetMaxSessions(max int)

// ListSessions returns live and persisted sessions as plain acp.SessionInfo
// values (SessionLister extension). Live entries carry cwd/updatedAt/busy;
// persisted-only entries carry the stored cwd and updatedAt (file mtime
// fallback). Corrupt history files are skipped.
func (m *Manager) ListSessions() ([]acp.SessionInfo, error)

// DeleteSession removes the session from history: deletes the persisted
// file from disk and closes a live session (SessionDeleter extension).
// Unknown/already-deleted IDs are an idempotent no-op; busy sessions are
// refused with ErrSessionBusy; non-canonical-UUID IDs are rejected.
func (m *Manager) DeleteSession(sessionID string) error

// SetTitle sets a manual session title overriding the auto-generated one
// (SessionTitler extension). Whitespace-collapsed, truncated to 80 runes.
// An empty title clears the override. Persisted immediately when a history
// file exists. Unknown sessions → ErrUnknownSession; invalid IDs →
// ErrInvalidSessionID (both wrap the protocol-core sentinels).
func (m *Manager) SetTitle(sessionID, title string) error
```

`NewSession`/`Prompt`/`Cancel` match `acp.SessionBackend` exactly (see [acp.md](./acp.md#public-api)). `LoadSession` + `SessionMessages` together satisfy the optional `acp.SessionLoader` extension (compile-time assertion `var _ acp.SessionLoader = (*Manager)(nil)` in `replay.go`), detected by the protocol layer via an interface assertion — this enables the `session/load` RPC method and the `loadSession: true` capability (see [acp.md](./acp.md#history-replay-sessionload)). `ListSessions` satisfies `acp.SessionLister` and `DeleteSession` satisfies `acp.SessionDeleter` (compile-time assertions in `list.go`), enabling the standard ACP `session/list` / `session/delete` RPC methods and the `sessionCapabilities.list` / `sessionCapabilities.delete` capabilities. `SetTitle` satisfies `acp.SessionTitler` (compile-time assertion in `title.go`), enabling `session/set_title` and `sessionCapabilities.title`. `AuthMethods`/`AuthRequired`/`Authenticate` satisfy `acp.AuthProvider` (compile-time assertion in `auth.go`), enabling terminal authentication: the `terminal-setup` auth method (args `["--setup"]`) is advertised to clients with `clientCapabilities.auth.terminal`, and `session/new`/`session/load` return `AUTH_REQUIRED` (-32000) while the active profile has no usable `llm.api_key` (see [acp.md](./acp.md#authentication-authgo) and [acp_mode.md](./acp_mode.md#protocol-capabilities-and-limitations)).

### Sentinel errors (`errors.go`)

| Error | When returned |
|---|---|
| `ErrUnknownSession` | `Prompt`/`SetTitle` references a session ID not registered in the manager |
| `ErrNilState` | `NewSession`/`LoadSession` called on a `Manager` constructed with a nil `*plugin.State` |
| `ErrInvalidSessionID` | `LoadSession`/`DeleteSession`/`SetTitle` receives an ID that is not a canonical UUID (also blocks path traversal) |
| `ErrSessionExists` | `LoadSession` ID collides with a registered session (checked atomically at registration) |
| `ErrSessionNotFound` | No persisted file exists for the requested ID |
| `ErrSessionCwdMismatch` | Requested cwd does not match the cwd stored in the session envelope |
| `ErrNoStore` | `LoadSession` called on a `Manager` without a persistence store |
| `ErrUnsupportedVersion` | Persisted envelope has a format version this build cannot read |
| `ErrInvalidSessionData` | Persisted payload is structurally invalid (e.g. envelope without messages) |
| `ErrLoadNotSupported` | `SessionMessages` called on a `Manager` without a persistence store (`replay.go`) |
| `ErrSessionBusy` | `CloseSession`/`DeleteSession` targets a session with an in-flight or queued prompt (cancel it first or wait for the prompt to finish) |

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

- **`NewSession`** canonicalizes `cwd` (`filepath.Abs` + `filepath.EvalSymlinks`, idempotent — the ACP protocol layer canonicalizes before calling, doing it here keeps direct callers consistent), shallow-copies the shared plugin state (`state.Clone()`), creates a per-session `security.FileGuard` rooted at the canonical `cwd` (deny-by-default: `cwd` is the only `"rw"` rule, see `guardconfig.go` — an intentional mirror of the protocol-layer `acp/guardconfig.go`; the types cannot be shared because this package imports `acp`), binds it to the cloned state for read-only enforcement, and creates a chat agent via `agent.New(agentName, clonedState, nil)` (default options, not flow-derived). The agent is registered under a fresh `uuid.NewString()` ID. Project context (`AGENTS.md` / `CLAUDE.md` / `GEMINI.md`) is therefore loaded from the session `cwd`, and the shared startup state is never mutated.
- **`cwd` sandboxes agent file tools.** `Prompt` installs the session guard into the prompt context via `plugin.WithFileGuard`. Filesystem-aware tools (`file_read`, `file_write`, `edit`, `file_list`, `exec`, `system_grep`, `local_changes`, `smtp` attachments) resolve the effective sandbox via `state.RootFor(ctx)`, which prefers the context override over `state.Root`. Relative paths resolve against the session `cwd`; paths outside it are denied. This complements the protocol-level `fs/*` guards in the ACP core (see [acp.md](./acp.md#filesystem-sandbox)).
- **`Prompt`** looks up the session, serializes prompts within it, applies text preprocessors via `agent.ProcessInput` (same as the interactive REPL), then runs `agent.AskLoop` with a streaming handler. Conversation history persists in the agent instance across prompts within a session.
- **`Cancel`** cancels the context of the in-flight prompt. It is a no-op for idle or unknown sessions, safe to call repeatedly, and the session remains usable afterwards.
- **`LoadSession`** restores a persisted session under a client-requested ID. The ID must be a canonical UUID (`uuid.Parse` plus round-trip check — urn/braced/uppercase forms and path separators are rejected). The persisted file is read from `<config_dir>/acp-sessions/<sessionID>.json`. When the envelope stores a cwd, the requested cwd (canonicalized via `filepath.Abs` + `filepath.EvalSymlinks`, mirroring `handleSessionNew`) must match it; legacy bare-array files bind to the requested cwd. The session is built exactly like a fresh one (state clone, per-session `FileGuard`, chat agent), history is restored via `agent.SetMessages` **before** registration, and check-and-register is atomic under `Manager.mu` — concurrent loads of the same ID yield exactly one success, losers get `ErrSessionExists` and their freshly built guard is closed. On any failure after guard creation the guard is closed to avoid leaks. Persistence lookup failures are annotated by `mapLoadError` with the protocol-core sentinels using multi-`%w` wrapping: a missing persisted file additionally wraps `acp.ErrUnknownSession`, a live-session collision additionally wraps `acp.ErrSessionBusy` — the package-local sentinels stay in the chain, and the ACP protocol layer maps both to invalid-params (`-32602`) errors without importing this package.
- **`CloseSession`** removes an idle session from the map and closes its `FileGuard` exactly once (removal and close are atomic under `Manager.mu`). Unknown IDs are an **idempotent no-op** returning `nil`, so double `CloseSession` calls are safe. A session with an in-flight prompt is refused with `ErrSessionBusy` — the manager never blocks waiting for the prompt lock while holding the map lock; cancel the prompt first or retry after it finishes. The persisted history file is **not** deleted: persistence exists for restart/load, so a closed session can be restored via `LoadSession`.
- **`CloseAll`** is the shutdown path: it cancels every in-flight prompt (`Cancel` semantics), waits for the prompts to release their per-session locks (without holding `Manager.mu`), then closes all guards exactly once and empties the map. Persisted files are kept. It is idempotent and wired into `acpFlow` via `defer backend.CloseAll()`.
- **`DeleteSession`** (`list.go`) is the `acp.SessionDeleter` adapter powering the standard ACP `session/delete` method. It validates the ID as a canonical UUID (anti path-traversal — the ID becomes a filename), closes the live session via `CloseSession` (busy → `ErrSessionBusy` additionally wrapping `acp.ErrSessionBusy`, so the protocol layer maps it to `-32602` without importing this package), then deletes the persisted history file via `store.remove` (missing file → silent no-op). Unknown or already-deleted IDs succeed silently, per the spec. Unlike `CloseSession`, the history file is **deleted from disk** — the session disappears from `session/list` and cannot be loaded again.
- **Retention** (`lifecycle.go` + `store.prune`): each session tracks `lastActivity` (updated on creation, registration — which covers `LoadSession` — and prompt start/end). `SetMaxSessions(max)` sets a unified limit (default `DefaultMaxSessions = 30`, wired by `acpFlow` from `acp.session.max_sessions`; `0`/negative disables). **In memory**: after every `NewSession`/`LoadSession` registration, `evictExcess(max)` removes the least recently active idle sessions beyond the limit (busy sessions are exempt and do not count against it); eviction never deletes history files, so evicted sessions remain loadable. **On disk**: after every successful auto-save, `store.prune(max, keep)` deletes the oldest history files beyond the limit by stored `updatedAt` (file mtime fallback), exempting all live sessions. Both are best-effort: prune failures are logged via `Printer.Warn`, never propagated. There is no background goroutine — retention runs synchronously on registration and save.
- **`SessionMessages`** (`replay.go`) is the `acp.SessionLoader` adapter over `LoadSession`: the protocol layer calls it only after a successful `LoadSession` to obtain the history for `session/load` replay. It converts `agent.FullMessages()` (the archival full log — go-openai `ChatCompletionMessage`) to plain `acp.ReplayMessage`/`acp.ReplayToolCall` values — multi-part content is flattened to its text parts (joined with newlines, non-text parts skipped); reasoning content is not replayed. The history is read under the per-session prompt lock so it never races an in-flight prompt mutating the agent messages. Managers without a persistence store return `ErrLoadNotSupported`; unknown sessions return `ErrUnknownSession`.
- **Session titles** (`title.go`): the auto title is derived from the **first user message** in the history on the first save — whitespace collapsed, truncated to 80 runes at a word boundary with an ellipsis, command-like inputs (`/...`) and empty texts skipped, multi-part content flattened to its text parts. **No LLM is called.** The auto title is immutable after the first assignment (never re-derived on later saves). `SetTitle` sets a manual override (same normalization; an empty title clears it, falling back to the auto title) and re-saves the history file immediately when one exists, so the manual title survives eviction/restart before the next prompt. The effective title (manual > auto) is stored in the envelope's `title` field, restored by `LoadSession` (legacy files without a title derive one on their first save) and reported by `ListSessions`. When the auto title is first generated, a `session_info_update` notify event announces it to the client; `session/set_title` announces manual changes the same way. Title fields are guarded by a dedicated `titleMu` so listings and `SetTitle` never block behind an in-flight prompt (the re-save takes the prompt lock only for the `Messages()` snapshot).
- **`ListSessions`** (`list.go`) is the `acp.SessionLister` adapter powering the standard ACP `session/list` method. It returns live and persisted sessions as plain `acp.SessionInfo` values (the protocol layer orders them by `updatedAt`, most recent first): live entries carry the canonical cwd, last activity (RFC3339 `UpdatedAt`) and busy flag (read through the per-session locks, never under `Manager.mu`); persisted-only entries (history files without a live session — evicted or left from a previous process) carry the stored cwd and the stored `updatedAt` timestamp (file modification time as a fallback for legacy files), and are never busy. `Persisted` marks entries restorable via `LoadSession`. The store listing considers only `<canonical UUID>.json` files; temp files, non-UUID names, directories and corrupt payloads are skipped so one bad file never breaks the listing. Legacy bare-array files have no stored cwd (empty `Cwd` — the protocol layer skips them: the ACP SessionInfo shape requires a cwd). Managers without a store list only live sessions; a missing sessions directory yields an empty persisted list.

## Session persistence

Persistence is opt-in via `NewManagerWithStore(state, agentName, configDir)`; `NewManager` keeps it disabled. `acpFlow` (`internal/cmd/acp.go`) constructs the manager via `NewManagerWithStore(state, agentName, configDir)`, so in `--acp` mode histories are auto-saved under `<config_dir>/acp-sessions/` and `session/load` works end-to-end.

Only the conversation history is persisted. Token counters and summarizer/compaction state are **not** restored after `LoadSession` — the loaded agent starts with fresh counters and rebuilds its system prompt.

**Compaction and the full log:** the agent keeps two histories — the *working context* (`agent.Messages()`, the LLM message list that automatic compaction may summarize) and an append-only *archival full log* (`agent.FullMessages()`) that is never compacted or trimmed. Persistence always saves the **full log**, so compaction never destroys the stored conversation; `session/load` replay also reads the full log, guaranteeing that every replayed `tool_call_update` has its originating `tool_call` announcement. After `LoadSession` both histories start from the persisted full log; the first prompt may compact the working context again based on the estimate fallback (token counters are not restored).

- **Auto-save:** after every prompt ending with `StopEndTurn` or `StopCancelled` (partial progress), `agent.FullMessages()` is persisted while the session prompt lock is held. `StopRefusal` never saves. Save failures are logged via `Printer.Warn` and never fail the prompt. A session appears on disk only after its first saved prompt — `NewSession` alone writes nothing. After a successful save the store is pruned to the retention limit (see **Retention** above).
- **Atomic writes:** the payload is written to a temp file in the same directory, `Sync`ed, then `os.Rename`d over the target; the temp file is always cleaned up, so a failed save never corrupts or partially overwrites an existing file. Files are `0o600`, the directory `0o700` (created lazily). The directory lives under the config dir, outside any session cwd sandbox.
- **On-disk format:** a versioned envelope `{"version":1,"cwd":"<canonical cwd>","updatedAt":"<RFC3339>","title":"<session title>","messages":[...]}`. `updatedAt` records the last persisted activity and drives both `session/list` ordering and disk retention; files written before the field existed fall back to the file modification time. `title` stores the effective session title (manual override or auto-generated); files without it derive a title on their first save after load. For backward compatibility with the `/session.save` chat command, bare `[]openai.ChatCompletionMessage` arrays are also accepted on load. Envelope files are validated strictly: unknown versions → `ErrUnsupportedVersion`, missing/null `messages` → `ErrInvalidSessionData`.
- **Deletion:** `DeleteSession` removes the history file (`store.remove`, idempotent for missing files); retention pruning deletes the oldest files beyond `max_sessions`. `CloseSession`/eviction/`CloseAll` never delete files.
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
| compaction callback (`Agent.SetOnCompaction`) | `acp.KindCompaction` = `"compaction"` | `Text`: human-readable notice (`[context compacted: N → M messages]`); `Meta`: `{"compaction":{"before":N,"after":M}}`. Delivered by the protocol layer as an `agent_message_chunk` with a `_meta` extension, so standard clients render the notice while aware clients can react to the structured details. The persisted full history is **not** affected by compaction. |

Tool attribution is **per LLM tool call ID**: the handler keeps a `map[toolCallID]` of announced calls awaiting finish, so interleaved updates for parallel tool calls are attributed correctly. Calls without an LLM-provided id get a synthesized `call-N` id.

The tool kind mapping (`toolKind`) classifies tools for the IDE UI: `file_read` → `read`; `file_write`/`edit` → `edit`; `exec` → `execute`; grep/gopls/search tools → `search`; fetch-style tools (`web_fetch`, `github_*`, `gitlab_*`, `jira_*`, `confluence_*`, `cve`) → `fetch`; sub-agents and flows → `think`; everything else → `other`. File locations are extracted from the `path`/`filename`/`file`/`archive_path` argument fields.

Notes:

- Lifecycle callbacks may run **concurrently** from parallel tool execution goroutines; the handler's mutex guards the pending map and serializes notify invocations. The protocol layer additionally serializes writes to the client stream.
- A **nil notify callback** is tolerated: events are tracked but not sent.

### Nested agent streaming (sub-agents and flows)

`Manager.Prompt` installs a **demoted handler** into the prompt context via `stream.WithHandler` (`internal/stream/context.go`). `Agent.Ask` resolves the stream handler from the context first (falling back to the global `state.StreamHandler` used by the TUI), so nested agents spawned by `agent_*` tools and flow steps stream into the **same ACP session** as the top-level prompt:

- **Tool events are forwarded unchanged**: every nested tool call keeps its own LLM `ToolCallID`, so the client sees the sub-agent's `tool_call` / `tool_call_update` cards with correct attribution (the wrapper `subagentHandler` shares the parent handler's pending map and mutex). ACP v1 has no parent-child tool nesting — nested calls appear in the flat session stream between the parent `agent_*` call's `in_progress` and `completed` updates.
- **Text and reasoning deltas are demoted to `agent_thought_chunk`**: the sub-agent's answer must not mix into the main agent's reply (`agent_message_chunk`). Clients render thought chunks as collapsed/secondary content. The sub-agent's final answer additionally arrives as the `Content` of the parent `agent_*` tool's `tool_call_update`.
- Sub-agents run **sequentially** within one ask loop (`WaitCanRun`), so their thought chunks never interleave with each other. Different ACP sessions may prompt in parallel; each prompt installs its own context handler, so events never leak across sessions.
- The TUI is unaffected: it keeps using the global `state.StreamHandler`, and no context handler is installed outside ACP prompts.

## Concurrency model

- `Manager.mu` guards the session map — lookups are short and never held during agent work. **Lock order: `s.mu` is never acquired while holding `m.mu`.** `CloseSession`/`evictExcess` detect busy sessions via `cancelMu` (the cancel handle is stored right after the prompt acquires `s.mu` and cleared before it is released, so a non-nil handle implies the prompt lock is held) and refuse/skip instead of blocking. `CloseAll` waits for prompt locks only after releasing `m.mu`.
- Each session's `mu` serializes prompts **within** that session; different sessions run in parallel.
- Each session's `cancelMu` guards the stored `context.CancelFunc` independently of the prompt lock, so `Cancel` never blocks behind a running prompt.
- Each session's `activityMu` guards the `lastActivity` timestamp independently of the prompt lock, so retention eviction never blocks behind a running prompt.
- Each session's `titleMu` guards the auto/manual title fields independently of the prompt lock, so `ListSessions` and `SetTitle` never block behind a running prompt (`SetTitle`'s re-save takes the prompt lock only for the history snapshot).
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

`*session.Manager` is passed directly as the `backend` argument by `acpFlow` (`internal/cmd/acp.go`) to `acp.ServeWithBinder` (stdio transport); a compile-time assertion `var _ acp.SessionBackend = (*session.Manager)(nil)` in that file enforces the contract.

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
- Lifecycle: `CloseSession` on idle/unknown/busy sessions, double close idempotency, guard close-exactly-once (tracking guard wrapper), `Prompt` after close → `ErrUnknownSession`, persisted file kept and reloadable after close/eviction, deterministic `evictExcess` (oldest idle evicted, busy exempt, limit ≤ 0 disabled), eviction on registration, loaded sessions evictable, `CloseAll` cancels in-flight prompts and closes all guards, concurrent `Prompt`/`CloseSession`/`Cancel`/eviction race-free (`go test -race`).
- Listing: empty manager (with/without store), live+persisted union with RFC3339 `UpdatedAt` timestamps, busy flag during an in-flight prompt, persisted-only visibility after `CloseSession`/eviction, corrupt/non-UUID/temp files and directories skipped, legacy bare-array cwd, store-less live-only listing, concurrent `ListSessions` during prompts (`go test -race`).
- Deletion and retention: `DeleteSession` on live/persisted/unknown/busy/invalid-ID sessions (file removed, idempotent double delete, busy keeps the file, sentinel wrapping for the protocol layer), store-less delete, `store.prune` keeps the most recent files by `updatedAt` (live exempt, limit ≤ 0 disabled), auto-save triggers pruning.
- Titles: `deriveTitle`/`truncateTitle` table tests (whitespace collapse, command skipping, multi-part flattening, word-boundary and unicode truncation), auto title on first save with a single `session_info_update` announcement, immutability across saves, `SetTitle` override/clear/normalization/immediate persistence, title survives close+load, legacy files derive on first save.
- Compile-time assertions that `*Manager` satisfies the backend contract and the optional `acp.SessionLoader`/`acp.SessionLister`/`acp.SessionDeleter` extensions.

Run with `make test`.

## Known limitations

- **No `session/close` / `session/resume` RPC yet:** `CloseSession`/`CloseAll` are manager APIs (used by `acpFlow` shutdown and available to embedders). Clients can delete sessions via the standard `session/delete` (hard delete — the history file is removed); excess idle sessions are reclaimed by the retention limit.
- **Titles are heuristic, not semantic:** the auto title is the first user message truncated to 80 runes (no LLM summarization); `session_info_update` carries only `title`, not `updatedAt`.
- **Protocol-layer registry entries are not evicted:** retention eviction removes backend sessions (agent + agent-side guard). The protocol-layer session registry entry (cwd + `fs/*` guard) for an evicted ID stays until the connection ends; a subsequent prompt on that ID fails with `ErrUnknownSession` from the backend, and the session can be restored via `session/load`. `session/delete` drops the registry entry immediately.
- **Stranded backend session on history-read failure:** if `SessionMessages` fails after a successful `LoadSession`, the backend session stays registered while the protocol layer returns an error. A retry re-reads the history (idle live sessions are re-replayed); `session/delete` removes a permanently stranded session.
- **Token counters not restored:** persisted files contain only the message history; token counters and summarizer/compaction state are rebuilt from scratch after `LoadSession`. The first prompt after a load may immediately compact the working context (estimate-based fallback), announced via a `compaction` notify event; the persisted full history stays intact.
- **Cancel startup window:** a `Cancel` arriving between the `Prompt` session lookup and the cancel-handle store is a silent no-op (benign — the prompt has not started agent work yet).
- **Tool output only:** tool results are forwarded as text content blocks; diff-style content (`type: "diff"`) for edit tools is not yet emitted.
