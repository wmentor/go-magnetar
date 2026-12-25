package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"github.com/wmentor/go-magnetar/internal/security"
)

// ReplayMessage is one stored conversation message replayed to the client
// during session/load. It uses only plain types so the protocol core stays
// decoupled from agent internals (go-openai types are converted by the
// backend adapter, e.g. session.Manager.SessionMessages).
//
// Role is "user", "assistant", "tool" or "system". Content carries the
// message text. For assistant messages, ToolCalls lists the tool calls the
// model requested. For tool messages, ToolCallID correlates the result with
// the originating assistant tool call. System messages are skipped during
// replay (the system prompt is rebuilt by the agent). Reasoning/thought
// content is not persisted, so no thought chunks are replayed.
type ReplayMessage struct {
	Role       string
	Content    string
	ToolCallID string
	ToolCalls  []ReplayToolCall
}

// ReplayToolCall is one tool call requested by an assistant message.
// ID is the LLM tool call id, Name the tool name and Arguments the raw JSON
// arguments string.
type ReplayToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// SessionLoader is an optional SessionBackend extension, following the
// PermissionBinder pattern. When the backend implements it, the server
// advertises agentCapabilities.loadSession=true and accepts "session/load"
// requests: LoadSession restores the persisted session under the given
// canonical UUID sessionID rooted at the canonical cwd, and SessionMessages
// returns the stored history for replay.
//
// Contract for implementers (e.g. session.Manager):
//   - sessionID is validated by the protocol layer as a canonical UUID
//     before LoadSession is called; cwd is canonicalized (filepath.Abs +
//     filepath.EvalSymlinks) exactly like session/new.
//   - LoadSession must fail for unknown persisted sessions and must not
//     replace a live session. Errors wrapping ErrUnknownSession are mapped
//     to invalid params; all other errors become internal errors.
//   - SessionMessages is called only after a successful LoadSession and
//     must return the full stored history in conversation order.
type SessionLoader interface {
	LoadSession(ctx context.Context, sessionID, cwd string) error
	SessionMessages(sessionID string) ([]ReplayMessage, error)
}

// handleSessionLoad implements the ACP session/load method: it restores a
// persisted session via the optional SessionLoader backend extension and
// replays the full stored conversation as session/update notifications
// BEFORE the session/load response is written. handle() processes non-prompt
// methods sequentially, so all replay notifications precede the response on
// the stream. In HTTP mode the replay fits within the same POST stream
// because Serve writes everything to the connection's out writer.
//
// The mcpServers parameter is accepted and ignored: go-magnetar manages its
// MCP connections itself.
func (s *server) handleSessionLoad(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	loader, ok := s.backend.(SessionLoader)
	if !ok {
		return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: session/load"}
	}

	// While the backend requires authentication, restoring a session fails
	// with AUTH_REQUIRED carrying the available auth methods, like session/new.
	if rerr := s.checkAuth(); rerr != nil {
		return nil, rerr
	}

	var params sessionLoadParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	// Strict ID validation: canonical UUID only. The backend uses the ID as
	// a filename, so anything else (path separators, "..", empty) must be
	// rejected (anti path-traversal).
	parsed, err := uuid.Parse(params.SessionID)
	if err != nil || parsed.String() != params.SessionID {
		return nil, invalidParams(fmt.Errorf("%w: %q", ErrInvalidSessionID, params.SessionID))
	}

	// Live sessions: session/load is idempotent for an already-loaded idle
	// session — the spec requires a full history replay before the response
	// and does not forbid reloading, while clients (e.g. Zed) legitimately
	// re-load a live session to re-render its history. Re-replay the stored
	// history without touching the backend session or its guard. A session
	// with an in-flight prompt is still rejected: replaying a mutating
	// history would race the live stream. With a shared registry (HTTP
	// mode) these checks span all connections.
	if _, live := s.sessions.get(params.SessionID); live {
		if s.promptInFlight(params.SessionID) {
			return nil, invalidParams(fmt.Errorf("%w: %q", ErrSessionBusy, params.SessionID))
		}

		msgs, err := loader.SessionMessages(params.SessionID)
		if err != nil {
			return nil, internalError(fmt.Errorf("read session history: %w", err))
		}

		s.replayHistory(params.SessionID, msgs)

		return struct{}{}, nil
	}

	if params.Cwd == "" {
		return nil, invalidParams(errors.New("cwd is required"))
	}

	cwd, err := filepath.Abs(params.Cwd)
	if err != nil {
		return nil, invalidParams(fmt.Errorf("resolve cwd: %w", err))
	}

	// Canonicalize the cwd so the sandbox references a symlink-free base
	// directory, exactly like session/new.
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, invalidParams(fmt.Errorf("resolve cwd symlinks: %w", err))
	}

	// Create the session file guard BEFORE loading so a failed load never
	// leaves a registered guard behind; on any failure it is closed.
	guard, err := security.NewFileGuard(cwd, sessionGuardConfig{})
	if err != nil {
		return nil, internalError(fmt.Errorf("create session file guard: %w", err))
	}

	if err := loader.LoadSession(ctx, params.SessionID, cwd); err != nil {
		_ = guard.Close()

		return nil, loadError(err)
	}

	msgs, err := loader.SessionMessages(params.SessionID)
	if err != nil {
		_ = guard.Close()

		return nil, internalError(fmt.Errorf("read session history: %w", err))
	}

	// Registering replaces (and closes) any previous guard under the same
	// ID, so a concurrent registration must not leak the old handle.
	s.sessions.set(params.SessionID, &sessionState{cwd: cwd, guard: guard})

	// Replay the stored history before handle() writes the response.
	s.replayHistory(params.SessionID, msgs)

	return struct{}{}, nil
}

// loadError maps a backend LoadSession error to a JSON-RPC error. Unknown
// sessions, invalid IDs and busy sessions are invalid params; everything
// else is an internal error.
func loadError(err error) *rpcError {
	if errors.Is(err, ErrUnknownSession) || errors.Is(err, ErrInvalidSessionID) || errors.Is(err, ErrSessionBusy) {
		return invalidParams(fmt.Errorf("load session failed: %w", err))
	}

	return internalError(fmt.Errorf("load session failed: %w", err))
}

// replayHistory emits the stored conversation as session/update
// notifications in order. System messages are skipped (the system prompt is
// rebuilt by the agent); reasoning content is not persisted, so no thought
// chunks are replayed. All writes go through the outMu-serialized
// writeMessage path.
func (s *server) replayHistory(sessionID string, msgs []ReplayMessage) {
	// Collect the tool call IDs that have a stored result. A cancelled turn
	// can leave assistant tool_calls without responses in the persisted
	// full log; such calls are replayed as failed ("cancelled") instead of
	// completed so the client does not show a phantom successful call.
	answered := make(map[string]bool)
	for _, msg := range msgs {
		if msg.Role == "tool" && msg.ToolCallID != "" {
			answered[msg.ToolCallID] = true
		}
	}

	for _, msg := range msgs {
		switch msg.Role {
		case "user":
			if msg.Content != "" {
				s.sendUpdate(sessionID, NotifyEvent{Kind: "user_message_chunk", Text: msg.Content})
			}
		case "assistant":
			s.replayAssistant(sessionID, msg, answered)
		case "tool":
			s.sendUpdate(sessionID, NotifyEvent{
				Kind:       "tool_call_update",
				ToolCallID: msg.ToolCallID,
				Status:     "completed",
				Content:    replayToolOutput(msg.Content),
			})
		default:
			// "system" and unknown roles are skipped.
		}
	}
}

// replayAssistant emits the assistant text chunk (if any) followed by a
// tool_call/tool_call_update pair for every stored tool call. Calls with a
// stored result replay as "completed"; calls without one (a cancelled turn)
// replay as "failed" with a cancellation notice — the ACP tool call status
// enum has no dedicated "cancelled" value.
func (s *server) replayAssistant(sessionID string, msg ReplayMessage, answered map[string]bool) {
	if msg.Content != "" {
		s.sendUpdate(sessionID, NotifyEvent{Kind: "agent_message_chunk", Text: msg.Content})
	}

	for _, call := range msg.ToolCalls {
		status := "completed"
		if !answered[call.ID] {
			status = "failed"
		}

		s.sendUpdate(sessionID, NotifyEvent{
			Kind:       "tool_call",
			ToolCallID: call.ID,
			Title:      call.Name,
			ToolKind:   replayToolKind(call.Name),
			Status:     status,
			RawInput:   replayRawInput(call.Arguments),
			Locations:  replayToolLocations(call.Arguments),
		})

		update := NotifyEvent{
			Kind:       "tool_call_update",
			ToolCallID: call.ID,
			Status:     status,
		}
		if status == "failed" {
			update.Content = "tool call cancelled: the prompt was interrupted before the result was recorded"
		}
		s.sendUpdate(sessionID, update)
	}
}

// replayRawInput converts the raw JSON arguments string to json.RawMessage,
// returning nil for empty or invalid JSON.
func replayRawInput(args string) json.RawMessage {
	if args == "" || !json.Valid([]byte(args)) {
		return nil
	}

	return json.RawMessage(args)
}

// replayToolKind maps a go-magnetar tool name to an ACP tool kind. It mirrors
// the mapping used by the session manager's live streaming handler
// (internal/acp/session/notify.go); the protocol core keeps its own copy to
// stay decoupled from the session package (which imports acp).
func replayToolKind(name string) string {
	switch {
	case name == "file_read" || name == "archive_read":
		return "read"
	case name == "file_write" || name == "edit" || name == "gopls_go_rename_symbol":
		return "edit"
	case name == "exec":
		return "execute"
	case name == "file_list" || name == "system_grep" ||
		strings.HasPrefix(name, "gopls_go_") || strings.HasSuffix(name, "_search") ||
		name == "search" || name == "rag_search" || name == "web_search":
		return "search"
	case strings.HasPrefix(name, "web_fetch") || strings.HasPrefix(name, "github_") ||
		strings.HasPrefix(name, "gitlab_") || strings.HasPrefix(name, "confluence_") ||
		strings.HasPrefix(name, "jira_") || name == "cve" || name == "last_response":
		return "fetch"
	case strings.HasPrefix(name, "agent_") || strings.HasPrefix(name, "flow_"):
		return "think"
	default:
		return "other"
	}
}

// replayToolLocations extracts file paths from well-known string argument
// fields, mirroring the live streaming handler.
func replayToolLocations(args string) []string {
	if args == "" {
		return nil
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(args), &fields); err != nil {
		return nil
	}

	var locations []string

	for _, key := range []string{"path", "filename", "file", "archive_path"} {
		raw, ok := fields[key]
		if !ok {
			continue
		}

		var path string
		if err := json.Unmarshal(raw, &path); err == nil && path != "" {
			locations = append(locations, path)
		}
	}

	return locations
}

// replayToolOutput extracts a human-readable output text from a stored tool
// result. Tool results are JSON objects with "status"/"result" fields;
// plain strings (e.g. sub-agent answers) are forwarded as-is. Unlike the
// live streaming handler the text is not truncated: the client must see the
// full stored history.
func replayToolOutput(output string) string {
	var resp struct {
		Status string `json:"status"`
		Result string `json:"result"`
	}

	if json.Unmarshal([]byte(output), &resp) == nil && resp.Status != "" {
		return resp.Result
	}

	return output
}
