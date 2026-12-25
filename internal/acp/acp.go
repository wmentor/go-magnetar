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
	// Tool events carry a per-call ToolCallID so concurrent tool calls are
	// attributed correctly; notify may be invoked concurrently.
	Prompt(ctx context.Context, sessionID, text string, notify NotifyFunc) (string, error)
	// Cancel cancels the in-flight prompt of the given session, if any.
	Cancel(sessionID string)
}

// PermissionFunc asks the client to approve an action described by message
// on behalf of the given session. It returns true only when the client
// explicitly selects an "allow" option; cancellation, rejection, protocol
// errors and timeouts all yield false (fail-closed).
type PermissionFunc func(ctx context.Context, sessionID, message string) bool

// PermissionBinder is an optional SessionBackend extension. When the backend
// implements it, Serve binds the backend to the connection's outgoing
// permission channel before processing any messages, so that agent tools can
// request human approval via "session/request_permission" while a prompt is
// in flight.
type PermissionBinder interface {
	BindPermissions(fn PermissionFunc)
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
// Filesystem requests are handled purely as INCOMING client requests.
// Permission requests ("session/request_permission") are OUTGOING
// agent-to-client requests: Serve keeps a pending-request map correlating
// client responses (messages without a method) by JSON-RPC id. All writes
// to out are serialized by a mutex.
//
// Serve blocks until ctx is cancelled (returns ctx.Err()) or in reaches EOF
// (returns nil). Non-EOF read errors and output write errors are returned
// wrapped with context. In-flight request handlers are awaited before
// returning, so ctx-cancel latency depends on the backend honoring ctx in
// Prompt: a backend that ignores ctx keeps Serve blocked until Prompt returns.
func Serve(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend, version string) error {
	return ServeWithBinder(ctx, in, out, backend, version, nil)
}

// ServeWithBinder is Serve with an explicit permission binder. When binder is
// non-nil it is bound to this connection's outgoing permission channel for
// the duration of the call; otherwise the backend itself is used if it
// implements PermissionBinder.
func ServeWithBinder(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend, version string, binder PermissionBinder) error {
	return serve(ctx, in, out, backend, version, binder, nil)
}

// serve is the shared implementation of Serve, ServeWithBinder and
// ServeWithRegistry. When reg is nil, session state lives in a private
// per-connection registry whose guards are closed when the call returns
// (stdio semantics). When reg is non-nil, session state is shared across
// Serve calls and guards are owned by the registry owner, which closes them
// on process shutdown — never at the end of an individual call.
func serve(ctx context.Context, in io.Reader, out io.Writer, backend SessionBackend, version string,
	binder PermissionBinder, reg *SessionRegistry,
) error {
	if backend == nil {
		return ErrNilBackend
	}

	if in == nil || out == nil {
		return ErrNilStream
	}

	shared := reg != nil
	if reg == nil {
		reg = NewSessionRegistry()
	}

	s := &server{
		backend:  backend,
		version:  version,
		out:      out,
		sessions: reg,
		tools:    make(map[string]map[string]*toolState),
		pending:  make(map[uint64]chan *rpcInResponse),
	}

	if !shared {
		// Private registry: close all session file guards when Serve returns.
		// A shared registry outlives this call; its owner closes the guards.
		defer s.closeSessions()
	} else {
		// Shared registry: only release per-connection tool call tracking.
		defer s.clearTools()
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Bind the permission channel so agent tools can ask the client for
	// approval while prompts are in flight. An explicit binder takes
	// precedence; otherwise the backend is used if it implements the
	// interface.
	if binder == nil {
		binder, _ = backend.(PermissionBinder)
	}

	if binder != nil {
		binder.BindPermissions(s.requestPermission)
		defer binder.BindPermissions(nil)
	}

	var wg sync.WaitGroup

	// Fail all pending outgoing requests when Serve returns, releasing any
	// handler blocked on a permission response that will never arrive.
	// Registered FIRST so it runs LAST (LIFO), after the WaitGroup wait.
	defer s.cancelPending()

	// Await in-flight handlers on every exit path.
	defer wg.Wait()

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
			// No more responses can arrive: release pending permission
			// waiters (fail-closed) before awaiting in-flight handlers.
			s.cancelPending()

			return ctx.Err()
		case res := <-lines:
			if len(res.line) > 0 {
				s.dispatch(ctx, &wg, res.line)
			}

			if err := s.writeError(); err != nil {
				return fmt.Errorf("acp: write output failed: %w", err)
			}

			if res.err != nil {
				// The input stream ended: no permission responses can arrive
				// anymore. Release pending waiters (fail-closed) so blocked
				// handlers can finish before the wait below.
				s.cancelPending()

				// Await in-flight handlers before checking the output error:
				// a prompt goroutine may fail its final write after the EOF
				// line was read, and that failure must not be swallowed.
				wg.Wait()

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

	// sessions holds the sessionID -> session state registry. It is either
	// private to this connection (stdio) or shared across Serve calls
	// (HTTP mode); the registry itself is mutex-protected.
	sessions *SessionRegistry

	toolMu sync.Mutex
	tools  map[string]map[string]*toolState // sessionID -> toolCallID -> tool call state

	toolSeq atomic.Uint64

	reqSeq  atomic.Uint64
	pendMu  sync.Mutex
	pending map[uint64]chan *rpcInResponse // outgoing request id -> response channel

	// promptMu guards prompts, the per-connection count of in-flight
	// session/prompt handlers. session/load consults it to reject reloading
	// a session whose history is being mutated by a running prompt. In
	// shared-registry (HTTP) mode prompts on other connections are not
	// visible here; the backend's own busy check covers that case.
	promptMu sync.Mutex
	prompts  map[string]int // sessionID -> in-flight prompt count

	// clientTerminalAuth records whether the client declared
	// clientCapabilities.auth.terminal in initialize. Terminal auth methods
	// are advertised only to clients that support launching the agent in
	// an interactive terminal. Written and read by initialize, which is
	// handled sequentially (only session/prompt runs concurrently).
	clientTerminalAuth bool
}

// promptInFlight reports whether this connection has a running session/prompt
// handler for the given session.
func (s *server) promptInFlight(sessionID string) bool {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()

	return s.prompts[sessionID] > 0
}

// beginPrompt marks a prompt as in flight for the session. endPrompt must be
// called when the prompt handler returns.
func (s *server) beginPrompt(sessionID string) {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()

	if s.prompts == nil {
		s.prompts = make(map[string]int)
	}

	s.prompts[sessionID]++
}

// endPrompt clears the in-flight mark of a finished prompt.
func (s *server) endPrompt(sessionID string) {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()

	if s.prompts[sessionID] <= 1 {
		delete(s.prompts, sessionID)

		return
	}

	s.prompts[sessionID]--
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

// toolState tracks a single tool call of a session so that tool_call_update
// notifications can reuse the toolCallId and title reported by the tool_call
// event. Tool calls are keyed by the backend-provided ToolCallID, so
// interleaved updates for multiple concurrent tool calls within one session
// are attributed to the correct call.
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

	// A message without a method is a response to an agent-initiated request
	// (e.g. "session/request_permission"). Correlate it by JSON-RPC id.
	if req.Method == "" {
		s.deliverResponse(&req)

		return
	}

	// Prompts are long-running: handle them concurrently so that other
	// messages on the stream (cancel, fs, permission) are not blocked.
	if req.Method == "session/prompt" {
		wg.Go(func() {
			s.handle(ctx, &req)
		})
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
		result, rerr = s.handleAuthenticate(ctx, req.Params)
	case "session/new":
		result, rerr = s.handleSessionNew(ctx, req.Params)
	case "session/load":
		result, rerr = s.handleSessionLoad(ctx, req.Params)
	case "session/list":
		result, rerr = s.handleSessionList(req.Params)
	case "session/delete":
		result, rerr = s.handleSessionDelete(req.Params)
	case "session/set_title":
		result, rerr = s.handleSessionSetTitle(req.Params)
	case "session/prompt":
		result, rerr = s.handleSessionPrompt(ctx, req.Params)
	case "session/cancel":
		s.handleSessionCancel(req.Params)
	case "fs/read_text_file":
		result, rerr = s.handleFsRead(req.Params)
	case "fs/write_text_file":
		result, rerr = s.handleFsWrite(req.Params)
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

	// Terminal auth methods may be advertised only when the client can
	// launch the configured agent program in an interactive terminal.
	s.clientTerminalAuth = params.ClientCapabilities.Auth.Terminal

	// Advertise session/load only when the backend implements the optional
	// SessionLoader extension; plain backends keep the capability off.
	_, canLoad := s.backend.(SessionLoader)

	// Advertise sessionCapabilities.list / sessionCapabilities.delete only
	// when the backend implements the optional SessionLister / SessionDeleter
	// extensions, per the ACP v1 capability shape (empty object = supported).
	var caps sessionCapabilities

	if _, canList := s.backend.(SessionLister); canList {
		caps.List = &struct{}{}
	}

	if _, canDelete := s.backend.(SessionDeleter); canDelete {
		caps.Delete = &struct{}{}
	}

	if _, canTitle := s.backend.(SessionTitler); canTitle {
		caps.Title = &struct{}{}
	}

	return &initializeResult{
		ProtocolVersion: protocolVersion,
		AgentCapabilities: agentCapabilities{
			LoadSession:         canLoad,
			SessionCapabilities: caps,
			PromptCapabilities: promptCapabilities{
				Image:           false,
				Audio:           false,
				EmbeddedContext: true,
			},
		},
		AuthMethods: s.advertisedAuthMethods(),
		AgentInfo:   implementation{Name: "go-magnetar", Version: s.version},
	}, nil
}

// handleSessionNew creates a new backend session rooted at the requested cwd.
// While the backend requires authentication, session creation fails with
// AUTH_REQUIRED carrying the available auth methods.
func (s *server) handleSessionNew(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	if rerr := s.checkAuth(); rerr != nil {
		return nil, rerr
	}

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

	// Registering replaces (and closes) any previous guard under the same
	// ID, so a backend reusing an ID must not leak the old handle.
	s.sessions.set(sessionID, &sessionState{cwd: cwd, guard: guard})

	return &sessionNewResult{SessionID: sessionID}, nil
}

// closeSessions releases all session file guards of a private registry and
// the per-session tool call tracking. Only called for per-connection
// registries; shared registries are closed by their owner on shutdown.
func (s *server) closeSessions() {
	s.sessions.CloseAll()
	s.clearTools()
}

// clearTools releases per-session tool call tracking, which is always
// per-connection state.
func (s *server) clearTools() {
	s.toolMu.Lock()
	clear(s.tools)
	s.toolMu.Unlock()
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

	if _, ok := s.sessions.guard(params.SessionID); !ok {
		return nil, invalidParams(ErrUnknownSession)
	}

	// Mark the prompt in flight so a concurrent session/load on this
	// connection is rejected instead of replaying a mutating history.
	s.beginPrompt(params.SessionID)
	defer s.endPrompt(params.SessionID)

	text := promptText(params.Prompt)

	notify := func(ev NotifyEvent) {
		s.sendUpdate(params.SessionID, ev)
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

// sendUpdate forwards a backend notify event as a session/update notification.
// Tool events are keyed by the backend-provided ToolCallID so concurrent tool
// calls within one session are attributed correctly.
func (s *server) sendUpdate(sessionID string, ev NotifyEvent) {
	var update any

	switch ev.Kind {
	case "agent_message_chunk", "agent_thought_chunk":
		update = chunkUpdate{
			SessionUpdate: ev.Kind,
			Content:       textContent{Type: "text", Text: ev.Text},
		}
	case "tool_call", "tool_call_update":
		update = s.toolUpdate(sessionID, ev)
	case KindSessionInfoUpdate:
		update = sessionInfoUpdate{SessionUpdate: KindSessionInfoUpdate, Title: ev.Title}
	case KindCompaction:
		// Deliver as a visible message chunk with structured _meta details:
		// standard ACP clients render the notice, aware clients can react.
		update = compactionUpdate{
			SessionUpdate: "agent_message_chunk",
			Content:       textContent{Type: "text", Text: ev.Text},
			Meta:          ev.Meta,
		}
	default:
		// Unknown kinds are forwarded as text chunks to stay forward-compatible.
		update = chunkUpdate{
			SessionUpdate: ev.Kind,
			Content:       textContent{Type: "text", Text: ev.Text},
		}
	}

	s.writeMessage(&rpcNotification{
		JSONRPC: "2.0",
		Method:  "session/update",
		Params:  sessionUpdateParams{SessionID: sessionID, Update: update},
	})
}

// toolUpdate builds a tool_call/tool_call_update session update from a notify
// event, tracking per-call state so that updates reuse the id and title of
// the originating tool_call event.
func (s *server) toolUpdate(sessionID string, ev NotifyEvent) toolCallUpdate {
	id := ev.ToolCallID
	if id == "" {
		// Backend did not provide an id: synthesize one so the notification
		// never carries an empty toolCallId.
		id = fmt.Sprintf("tool-%d", s.toolSeq.Add(1))
	}

	s.toolMu.Lock()

	calls, ok := s.tools[sessionID]
	if !ok {
		calls = make(map[string]*toolState)
		s.tools[sessionID] = calls
	}

	st, ok := calls[id]
	if !ok {
		st = &toolState{id: id}
		calls[id] = st
	}

	if ev.Title != "" {
		st.title = ev.Title
	}

	title := st.title

	s.toolMu.Unlock()

	up := toolCallUpdate{
		SessionUpdate: ev.Kind,
		ToolCallID:    id,
		Title:         title,
		Kind:          ev.ToolKind,
		Status:        ev.Status,
		RawInput:      ev.RawInput,
	}

	if up.Status == "" {
		if ev.Kind == "tool_call" {
			up.Status = "pending"
		} else {
			up.Status = "completed"
		}
	}

	for _, path := range ev.Locations {
		up.Locations = append(up.Locations, toolCallLocation{Path: path})
	}

	if ev.Content != "" {
		up.Content = []toolCallContent{{
			Type:    "content",
			Content: textContent{Type: "text", Text: ev.Content},
		}}
	}

	return up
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

// sessionPath validates the session and the requested path and returns the
// session's file guard. Only a lexical containment pre-check is done here;
// the guard's directory rules (cwd registered as the only "rw" rule, deny by
// default) additionally reject any path outside the session cwd when the
// operation runs.
func (s *server) sessionPath(sessionID, path string) (plugin.FileGuard, *rpcError) {
	st, ok := s.sessions.get(sessionID)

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

// requestPermission sends an outgoing "session/request_permission" request to
// the client and waits for the user's decision. It returns true only when the
// client selects an option whose kind starts with "allow". Rejection,
// cancellation, protocol errors, context cancellation and stream shutdown all
// yield false (fail-closed).
func (s *server) requestPermission(ctx context.Context, sessionID, message string) bool {
	id := s.reqSeq.Add(1)
	ch := make(chan *rpcInResponse, 1)

	s.pendMu.Lock()
	s.pending[id] = ch
	s.pendMu.Unlock()

	defer func() {
		s.pendMu.Lock()
		delete(s.pending, id)
		s.pendMu.Unlock()
	}()

	toolCallID := fmt.Sprintf("tool-%d", s.toolSeq.Add(1))

	s.writeMessage(&rpcOutRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  "session/request_permission",
		Params: permissionParams{
			SessionID: sessionID,
			ToolCall: permissionToolCall{
				ToolCallID: toolCallID,
				Title:      message,
				Kind:       "execute",
				Status:     "pending",
			},
			Options: []permissionOption{
				{OptionID: "allow-once", Name: "Allow once", Kind: "allow_once"},
				{OptionID: "reject-once", Name: "Reject", Kind: "reject_once"},
			},
		},
	})

	var resp *rpcInResponse

	select {
	case resp = <-ch:
	case <-ctx.Done():
		return false
	}

	if resp == nil || resp.Error != nil || len(resp.Result) == 0 {
		return false
	}

	var result permissionResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return false
	}

	if result.Outcome.Outcome != "selected" {
		return false
	}

	return strings.HasPrefix(result.Outcome.OptionID, "allow")
}

// deliverResponse routes an incoming response to the waiter registered in the
// pending map. Unknown ids are ignored (the waiter may have timed out).
func (s *server) deliverResponse(req *rpcRequest) {
	var id uint64
	if err := json.Unmarshal(req.ID, &id); err != nil {
		return
	}

	s.pendMu.Lock()
	ch, ok := s.pending[id]
	if ok {
		delete(s.pending, id)
	}
	s.pendMu.Unlock()

	if !ok {
		return
	}

	// Re-parse the original request fields into the response type: rpcRequest
	// has no Result/Error fields, so they must be recovered from the raw line.
	resp := &rpcInResponse{
		ID:     req.ID,
		Result: req.Result,
		Error:  req.Error,
	}

	ch <- resp
}

// cancelPending unblocks all waiters of outgoing requests with a nil response
// (fail-closed) when the connection shuts down.
func (s *server) cancelPending() {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()

	for id, ch := range s.pending {
		ch <- nil
		delete(s.pending, id)
	}
}
