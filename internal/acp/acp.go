package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
)

// SessionBackend abstracts agent sessions. Implemented elsewhere; uses only plain types.
type SessionBackend interface {
	// NewSession creates a new agent session rooted at cwd and returns its sessionID.
	NewSession(ctx context.Context, cwd string) (string, error)
	// Prompt runs a user prompt in the given session and returns the stop reason:
	// "end_turn", "cancelled" or "refusal". notify receives streaming updates with
	// kinds "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update".
	Prompt(ctx context.Context, sessionID, text string, notify func(kind, text string)) (string, error)
	// Cancel cancels the in-flight prompt of the given session, if any.
	Cancel(sessionID string)
}

// Serve reads newline-delimited JSON-RPC 2.0 requests from in and writes
// responses and notifications to out, speaking a minimal ACP surface.
// All agent work is delegated to backend. The stream on out contains only
// JSON-RPC messages; Serve itself never logs anywhere.
//
// Concurrency model: "session/prompt" requests run in their own goroutines so
// that multiple sessions can be prompted in parallel and client-to-agent
// messages ("fs/read_text_file", "fs/write_text_file",
// "session/request_permission", "session/cancel") arriving while a prompt is
// in flight are handled without blocking. All other methods are fast and are
// handled sequentially in dispatch order, which guarantees that session/new
// completes before a subsequent session/prompt on the same stream is routed.
// Filesystem and permission requests are handled purely as INCOMING client
// requests; this server never issues outgoing agent-to-client requests, so no
// pending-request map is needed. All writes to out are serialized by a mutex.
//
// Serve blocks until ctx is cancelled (returns ctx.Err()) or in reaches EOF
// (returns nil). Non-EOF read errors and output write errors are returned
// wrapped with context. In-flight request handlers are awaited before
// returning, so ctx-cancel latency depends on the backend honoring ctx in
// Prompt: a backend that ignores ctx keeps Serve blocked until Prompt returns.
func Serve(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend, version string) error {
	if backend == nil {
		return ErrNilBackend
	}

	if in == nil || out == nil {
		return ErrNilStream
	}

	s := &server{
		backend:  backend,
		version:  version,
		out:      out,
		sessions: make(map[string]*sessionState),
		tools:    make(map[string]*toolState),
	}

	// Close all session file guards when Serve returns.
	defer s.closeSessions()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup

	// The reader goroutine decouples blocking reads from ctx cancellation.
	// If Serve returns while a read is blocked, the goroutine finishes on the
	// next read completion or when the underlying stream is closed by the owner.
	lines := make(chan readResult)

	go func() {
		reader := bufio.NewReader(in)

		for {
			line, err := reader.ReadBytes('\n')

			select {
			case lines <- readResult{line: line, err: err}:
			case <-ctx.Done():
				return
			}

			if err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			wg.Wait()

			return ctx.Err()
		case res := <-lines:
			if len(res.line) > 0 {
				s.dispatch(ctx, &wg, res.line)
			}

			if err := s.writeError(); err != nil {
				wg.Wait()

				return fmt.Errorf("acp: write output failed: %w", err)
			}

			if res.err != nil {
				wg.Wait()

				// Re-check the output error AFTER awaiting in-flight handlers:
				// a prompt goroutine may fail its final write after the EOF
				// line was read, and that failure must not be swallowed.
				if err := s.writeError(); err != nil {
					return fmt.Errorf("acp: write output failed: %w", err)
				}

				if errors.Is(res.err, io.EOF) {
					return nil
				}

				return fmt.Errorf("acp: read input failed: %w", res.err)
			}
		}
	}
}

// readResult carries one input line (possibly partial) and the read error, if any.
type readResult struct {
	line []byte
	err  error
}

// server holds the per-connection state of a Serve call.
type server struct {
	backend SessionBackend
	version string

	out    io.Writer
	outMu  sync.Mutex
	outErr error // first write error; guarded by outMu

	sessMu   sync.Mutex
	sessions map[string]*sessionState // sessionID -> session state

	toolMu sync.Mutex
	tools  map[string]*toolState // sessionID -> last tool call state

	toolSeq atomic.Uint64
}

// sessionState holds the per-session filesystem access control. guard is a
// plugin.FileGuard bound to the canonical session cwd at session/new time
// with the cwd registered as the only "rw" directory rule; all filesystem
// access goes through it and every path outside the cwd is denied by the
// guard's deny-by-default rule matching.
//
// Limitation: the guard's rules are lexical (filepath.Clean based). Symlinks
// inside the cwd that point outside it are followed by the OS and are not
// resolved by the guard. This matches the project-wide FileGuard security
// model (cooperative agent/IDE threat model).
type sessionState struct {
	cwd   string
	guard plugin.FileGuard
}

// toolState tracks the last tool call of a session so that tool_call_update
// notifications can reuse the toolCallId generated for the tool_call event.
// Note: the SessionBackend notify contract carries no tool call identifier,
// so only the LAST tool call per session can be tracked; interleaved updates
// for multiple concurrent tool calls within one session are attributed to
// the most recent tool_call event.
type toolState struct {
	id    string
	title string
}

// dispatch parses one input line and routes it to a handler goroutine.
func (s *server) dispatch(ctx context.Context, wg *sync.WaitGroup, line []byte) {
	trimmed := strings.TrimSpace(string(line))
	if trimmed == "" {
		return
	}

	var req rpcRequest
	if err := json.Unmarshal([]byte(trimmed), &req); err != nil {
		s.writeResponse(&rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: codeParseError, Message: "parse error: " + err.Error()},
		})

		return
	}

	// A message without a method is a response to an agent-initiated request.
	// This minimal server never issues outgoing requests, so such messages
	// are silently ignored.
	if req.Method == "" {
		return
	}

	// Prompts are long-running: handle them concurrently so that other
	// messages on the stream (cancel, fs, permission) are not blocked.
	if req.Method == "session/prompt" {
		wg.Add(1)

		go func() {
			defer wg.Done()
			s.handle(ctx, &req)
		}()

		return
	}

	s.handle(ctx, &req)
}

// handle routes a single request or notification to its method handler.
func (s *server) handle(ctx context.Context, req *rpcRequest) {
	isNotification := len(req.ID) == 0

	var (
		result any
		rerr   *rpcError
	)

	switch req.Method {
	case "initialize":
		result, rerr = s.handleInitialize(req.Params)
	case "authenticate":
		result = struct{}{}
	case "session/new":
		result, rerr = s.handleSessionNew(ctx, req.Params)
	case "session/prompt":
		result, rerr = s.handleSessionPrompt(ctx, req.Params)
	case "session/cancel":
		s.handleSessionCancel(req.Params)
	case "fs/read_text_file":
		result, rerr = s.handleFsRead(req.Params)
	case "fs/write_text_file":
		result, rerr = s.handleFsWrite(req.Params)
	case "session/request_permission":
		result, rerr = s.handlePermission(req.Params)
	default:
		rerr = &rpcError{Code: codeMethodNotFound, Message: "method not found: " + req.Method}
	}

	if isNotification {
		return
	}

	resp := &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rerr}
	s.writeResponse(resp)
}

// writeResponse serializes a response onto the output stream.
func (s *server) writeResponse(resp *rpcResponse) {
	s.writeMessage(resp)
}

// writeMessage marshals and writes a single JSON-RPC message followed by a
// newline. The outMu mutex guarantees that concurrent handlers never
// interleave their writes.
func (s *server) writeMessage(msg any) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	s.outMu.Lock()
	defer s.outMu.Unlock()

	if s.outErr != nil {
		return
	}

	if _, err := s.out.Write(append(data, '\n')); err != nil {
		s.outErr = err
	}
}

// writeError returns the first output write error, if any. Once the output
// stream is broken (e.g. broken pipe), Serve stops instead of running forever.
func (s *server) writeError() error {
	s.outMu.Lock()
	defer s.outMu.Unlock()

	return s.outErr
}

// invalidParams builds a JSON-RPC invalid-params error with context.
func invalidParams(err error) *rpcError {
	return &rpcError{Code: codeInvalidParams, Message: fmt.Errorf("%w: %w", ErrInvalidParams, err).Error()}
}

// internalError builds a JSON-RPC internal error with context.
func internalError(err error) *rpcError {
	return &rpcError{Code: codeInternalError, Message: err.Error()}
}

// handleInitialize implements the ACP initialize handshake. If the client
// requests a protocol version other than 1, the server responds with its own
// supported version (1), per the ACP version negotiation rules.
func (s *server) handleInitialize(raw json.RawMessage) (any, *rpcError) {
	var params initializeParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, invalidParams(err)
		}
	}

	return &initializeResult{
		ProtocolVersion: protocolVersion,
		AgentCapabilities: agentCapabilities{
			LoadSession: false,
			PromptCapabilities: promptCapabilities{
				Image:           false,
				Audio:           false,
				EmbeddedContext: true,
			},
		},
		AuthMethods: []any{},
		AgentInfo:   implementation{Name: "go-magnetar", Version: s.version},
	}, nil
}

// handleSessionNew creates a new backend session rooted at the requested cwd.
func (s *server) handleSessionNew(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	var params sessionNewParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	if params.Cwd == "" {
		return nil, invalidParams(errors.New("cwd is required"))
	}

	cwd, err := filepath.Abs(params.Cwd)
	if err != nil {
		return nil, invalidParams(fmt.Errorf("resolve cwd: %w", err))
	}

	// Canonicalize the cwd so the sandbox references a symlink-free base
	// directory.
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, invalidParams(fmt.Errorf("resolve cwd symlinks: %w", err))
	}

	// Create a FileGuard bound to the session cwd with the cwd registered
	// as the only "rw" directory rule (sessionGuardConfig). Every subsequent
	// filesystem access for this session goes through it; paths outside the
	// cwd match no rule and are denied by the guard's deny-by-default policy.
	guard, err := security.NewFileGuard(cwd, sessionGuardConfig{})
	if err != nil {
		return nil, internalError(fmt.Errorf("create session file guard: %w", err))
	}

	sessionID, err := s.backend.NewSession(ctx, cwd)
	if err != nil {
		_ = guard.Close()

		return nil, internalError(fmt.Errorf("new session failed: %w", err))
	}

	s.sessMu.Lock()

	if prev, ok := s.sessions[sessionID]; ok {
		// Defensive: a backend reusing an id must not leak the old handle.
		_ = prev.guard.Close()
	}

	s.sessions[sessionID] = &sessionState{cwd: cwd, guard: guard}
	s.sessMu.Unlock()

	return &sessionNewResult{SessionID: sessionID}, nil
}

// closeSessions releases all session file guards.
func (s *server) closeSessions() {
	s.sessMu.Lock()
	defer s.sessMu.Unlock()

	for id, st := range s.sessions {
		_ = st.guard.Close()
		delete(s.sessions, id)
	}
}

// handleSessionPrompt concatenates the prompt content blocks and runs the
// backend prompt, forwarding every notify callback as a session/update
// notification bound to the session.
func (s *server) handleSessionPrompt(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	var params sessionPromptParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	if params.SessionID == "" {
		return nil, invalidParams(errors.New("sessionId is required"))
	}

	if _, ok := s.sessionGuard(params.SessionID); !ok {
		return nil, invalidParams(ErrUnknownSession)
	}

	text := promptText(params.Prompt)

	notify := func(kind, chunk string) {
		s.sendUpdate(params.SessionID, kind, chunk)
	}

	stopReason, err := s.backend.Prompt(ctx, params.SessionID, text, notify)
	if err != nil {
		return nil, internalError(fmt.Errorf("prompt failed: %w", err))
	}

	return &sessionPromptResult{StopReason: stopReason}, nil
}

// promptText flattens ACP content blocks into plain text. Text blocks are
// joined with newlines; embedded resource text is included as context.
func promptText(blocks []contentBlock) string {
	var sb strings.Builder

	for _, block := range blocks {
		var text string

		switch block.Type {
		case "text":
			text = block.Text
		case "resource":
			if block.Resource != nil {
				text = block.Resource.Text
			}
		}

		if text == "" {
			continue
		}

		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}

		sb.WriteString(text)
	}

	return sb.String()
}

// sendUpdate forwards a backend notify callback as a session/update notification.
func (s *server) sendUpdate(sessionID, kind, text string) {
	var update any

	switch kind {
	case "agent_message_chunk", "agent_thought_chunk":
		update = chunkUpdate{
			SessionUpdate: kind,
			Content:       textContent{Type: "text", Text: text},
		}
	case "tool_call":
		// Generate a fresh toolCallId per tool_call event and remember it so
		// that subsequent tool_call_update events reference the same call.
		id := fmt.Sprintf("tool-%d", s.toolSeq.Add(1))

		s.toolMu.Lock()
		s.tools[sessionID] = &toolState{id: id, title: text}
		s.toolMu.Unlock()

		update = toolCallUpdate{
			SessionUpdate: kind,
			ToolCallID:    id,
			Title:         text,
			Status:        "pending",
		}
	case "tool_call_update":
		id, title := s.lastTool(sessionID)
		if id == "" {
			// Orphan update without a preceding tool_call: synthesize an id
			// so the notification never carries an empty toolCallId.
			id = fmt.Sprintf("tool-%d", s.toolSeq.Add(1))

			s.toolMu.Lock()
			s.tools[sessionID] = &toolState{id: id}
			s.toolMu.Unlock()
		}

		update = toolCallUpdate{
			SessionUpdate: kind,
			ToolCallID:    id,
			Title:         title,
			Status:        text,
		}
	default:
		// Unknown kinds are forwarded as text chunks to stay forward-compatible.
		update = chunkUpdate{
			SessionUpdate: kind,
			Content:       textContent{Type: "text", Text: text},
		}
	}

	s.writeMessage(&rpcNotification{
		JSONRPC: "2.0",
		Method:  "session/update",
		Params:  sessionUpdateParams{SessionID: sessionID, Update: update},
	})
}

// lastTool returns the id and title of the last tool call of a session.
func (s *server) lastTool(sessionID string) (string, string) {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()

	if st, ok := s.tools[sessionID]; ok {
		return st.id, st.title
	}

	return "", ""
}

// handleSessionCancel cancels the in-flight prompt of a session. This is a
// notification: no response is written.
func (s *server) handleSessionCancel(raw json.RawMessage) {
	var params sessionCancelParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return
	}

	if params.SessionID == "" {
		return
	}

	s.backend.Cancel(params.SessionID)
}

// sessionGuard returns the filesystem guard registered for a session.
func (s *server) sessionGuard(sessionID string) (plugin.FileGuard, bool) {
	s.sessMu.Lock()
	defer s.sessMu.Unlock()

	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, false
	}

	return st.guard, true
}

// sessionPath validates the session and the requested path and returns the
// session's file guard. Only a lexical containment pre-check is done here;
// the guard's directory rules (cwd registered as the only "rw" rule, deny by
// default) additionally reject any path outside the session cwd when the
// operation runs.
func (s *server) sessionPath(sessionID, path string) (plugin.FileGuard, *rpcError) {
	s.sessMu.Lock()
	st, ok := s.sessions[sessionID]
	s.sessMu.Unlock()

	if !ok {
		return nil, invalidParams(ErrUnknownSession)
	}

	if path == "" {
		return nil, invalidParams(errors.New("path is required"))
	}

	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(st.cwd, abs)
	}

	abs = filepath.Clean(abs)

	rel, err := filepath.Rel(st.cwd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, invalidParams(ErrPathOutsideCwd)
	}

	return st.guard, nil
}

// fsError maps a guarded filesystem operation error to a JSON-RPC error.
// Access denials by the guard's directory rules (paths outside the session
// cwd) are reported as invalid params with ErrPathOutsideCwd; all other
// failures are internal errors.
func fsError(op string, err error) *rpcError {
	if errors.Is(err, security.ErrForbidden) {
		return invalidParams(fmt.Errorf("%w: %w", ErrPathOutsideCwd, err))
	}

	return internalError(fmt.Errorf("%s failed: %w", op, err))
}

// handleFsRead reads a text file restricted to the session cwd. Access goes
// through the session's plugin.FileGuard, whose directory rules allow only
// the cwd (deny by default). Note: the rules are lexical — symlinks inside
// the cwd pointing outside are followed by the OS (project-wide FileGuard
// security model).
func (s *server) handleFsRead(raw json.RawMessage) (any, *rpcError) {
	var params fsReadParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	guard, rerr := s.sessionPath(params.SessionID, params.Path)
	if rerr != nil {
		return nil, rerr
	}

	data, err := guard.ReadFile(params.Path)
	if err != nil {
		return nil, fsError("read file", err)
	}

	return &fsReadResult{Content: string(data)}, nil
}

// handleFsWrite writes a text file restricted to the session cwd. Access goes
// through the session's plugin.FileGuard: paths outside the cwd match no
// directory rule and are denied before any file is created or truncated.
func (s *server) handleFsWrite(raw json.RawMessage) (any, *rpcError) {
	var params fsWriteParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	guard, rerr := s.sessionPath(params.SessionID, params.Path)
	if rerr != nil {
		return nil, rerr
	}

	if err := guard.WriteFile(params.Path, []byte(params.Content), 0o600); err != nil {
		return nil, fsError("write file", err)
	}

	return struct{}{}, nil
}

// handlePermission implements a minimal auto-approval policy: it selects the
// first option whose kind starts with "allow" (e.g. "allow_once",
// "allow_always"). If no allow option is present, the request is cancelled.
// A production implementation would ask the human user instead.
func (s *server) handlePermission(raw json.RawMessage) (any, *rpcError) {
	var params permissionParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	for _, opt := range params.Options {
		if strings.HasPrefix(opt.Kind, "allow") {
			return &permissionResult{
				Outcome: permissionOutcome{Outcome: "selected", OptionID: opt.OptionID},
			}, nil
		}
	}

	return &permissionResult{Outcome: permissionOutcome{Outcome: "cancelled"}}, nil
}
