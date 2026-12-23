package session

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/google/uuid"

	"github.com/wmentor/go-magnetar/internal/acp"
	chat "github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
)

// Stop reasons returned by Prompt. The strings are part of the public contract
// shared with the ACP protocol core.
const (
	// StopEndTurn indicates the agent finished its turn successfully.
	StopEndTurn = "end_turn"
	// StopCancelled indicates the prompt context was cancelled or Cancel was called.
	StopCancelled = "cancelled"
	// StopRefusal indicates the agent failed with an error.
	StopRefusal = "refusal"
)

// session owns one chat agent instance and the cancellation handle of the
// currently running prompt. mu serializes prompts within a single session.
type session struct {
	agent *chat.Agent

	// guard is the per-session FileGuard rooted at the session cwd. It is
	// installed into the prompt context via plugin.WithFileGuard so agent
	// file tools resolve paths against the session cwd instead of the
	// startup working directory.
	guard plugin.FileGuard

	// cwd is the canonical session working directory recorded in persisted
	// session files. Empty when the session was created without a cwd.
	cwd string

	mu sync.Mutex // serializes prompts within the session

	cancelMu sync.Mutex         // guards cancel independently of the prompt lock
	cancel   context.CancelFunc // cancellation handle of the running prompt; nil when idle
}

// Manager manages multiple concurrent ACP sessions. Each session owns one
// chat agent instance; agent output is streamed to the notify callback passed
// to Prompt. Manager is safe for concurrent use.
type Manager struct {
	state     *plugin.State
	agentName string

	// store persists session histories after prompts. Nil disables
	// persistence entirely (the default for NewManager).
	store *store

	mu       sync.Mutex
	sessions map[string]*session
}

// NewManager creates a session manager that spawns agents named agentName
// using the shared plugin state. Session persistence is disabled; use
// NewManagerWithStore to enable it.
func NewManager(state *plugin.State, agentName string) *Manager {
	return &Manager{
		state:     state,
		agentName: agentName,
		sessions:  make(map[string]*session),
	}
}

// NewManagerWithStore creates a session manager with disk persistence
// enabled. Session histories are saved atomically under
// <config_dir>/acp-sessions/<sessionID>.json after every prompt that ends
// with StopEndTurn or StopCancelled, and LoadSession restores them. An empty
// dir disables persistence, making the manager behave like NewManager.
func NewManagerWithStore(state *plugin.State, agentName, dir string) *Manager {
	m := NewManager(state, agentName)
	if dir != "" {
		m.store = newStore(filepath.Join(dir, sessionsDirName))
	}
	return m
}

// NewSession creates a new agent session rooted at cwd and returns its unique
// session ID.
//
// cwd is canonicalized (filepath.Abs + filepath.EvalSymlinks) exactly like
// session/load, so the session sandbox references a symlink-free base
// directory regardless of how the caller resolved the path. The ACP protocol
// layer canonicalizes cwd before calling NewSession; doing it here as well
// keeps direct callers consistent (canonicalization is idempotent).
//
// A per-session security.FileGuard rooted at cwd is created and bound to the
// session state (for read-only enforcement). Project context (AGENTS.md /
// CLAUDE.md) is loaded from cwd, and every prompt runs with the guard
// installed via plugin.WithFileGuard, so agent file tools are sandboxed to
// the session cwd rather than the startup working directory.
func (m *Manager) NewSession(_ context.Context, cwd string) (string, error) {
	if m.state == nil {
		return "", ErrNilState
	}

	canonicalCwd, err := canonicalizeCwd(cwd)
	if err != nil {
		return "", err
	}

	return m.createSession(uuid.NewString(), canonicalCwd)
}

// createSession builds a session under the given fixed ID and registers it
// atomically. On any failure the freshly created guard is closed to avoid
// leaks. NewSession generates a fresh UUID, so collisions cannot occur there;
// LoadSession passes a client-requested ID and may get ErrSessionExists.
func (m *Manager) createSession(id, cwd string) (string, error) {
	s, err := m.buildSession(cwd)
	if err != nil {
		return "", err
	}

	if err := m.registerSession(id, s); err != nil {
		s.closeGuard()
		return "", err
	}

	return id, nil
}

// buildSession constructs an unregistered session: it clones the shared
// state, installs a per-session FileGuard rooted at cwd and creates the chat
// agent. The caller owns the returned session and must either register it
// via registerSession or close its guard. On agent creation failure the
// guard is closed to avoid leaks.
func (m *Manager) buildSession(cwd string) (*session, error) {
	// Shallow-copy the shared state so per-session fields (Root) do not leak
	// into other sessions or the startup state.
	state := m.state.Clone()

	if cwd != "" {
		guard, err := security.NewFileGuard(cwd, sessionGuardConfig{})
		if err != nil {
			return nil, fmt.Errorf("acp/session: create file guard for cwd %q: %w", cwd, err)
		}
		guard.SetState(state)
		state.Root = guard
	}

	a, err := chat.New(m.agentName, state, nil)
	if err != nil {
		if state.Root != nil {
			_ = state.Root.Close()
		}
		return nil, fmt.Errorf("acp/session: create agent %q: %w", m.agentName, err)
	}

	return &session{agent: a, guard: state.Root, cwd: cwd}, nil
}

// registerSession inserts the session under id atomically: the existence
// check and the insertion happen in the same m.mu critical section, so two
// concurrent registrations of the same ID cannot both succeed. On collision
// the session is NOT registered and ErrSessionExists is returned; the caller
// must close the session guard.
func (m *Manager) registerSession(id string, s *session) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.sessions[id]; exists {
		return fmt.Errorf("acp/session: register session %q: %w", id, ErrSessionExists)
	}

	m.sessions[id] = s

	return nil
}

// closeGuard closes the session FileGuard, if any. It is used to release
// resources of sessions that failed to register.
func (s *session) closeGuard() {
	if s.guard != nil {
		_ = s.guard.Close()
	}
}

// Prompt runs a user prompt in the given session, streaming agent output to
// notify, and returns the stop reason: "end_turn" on success, "cancelled" when
// the context is cancelled or Cancel is called, "refusal" on agent error (the
// error is returned alongside so the caller can log it).
//
// Prompts within one session are serialized; different sessions run in
// parallel. The notify callback is invoked synchronously from the streaming
// handler; the protocol layer serializes writes.
func (m *Manager) Prompt(ctx context.Context, sessionID, text string, notify acp.NotifyFunc) (string, error) {
	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	m.mu.Unlock()

	if !ok {
		return "", fmt.Errorf("acp/session: prompt %q: %w", sessionID, ErrUnknownSession)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Carry the ACP session ID so tools (via plugin.AskService) can bind
	// permission requests to this session.
	runCtx = acp.WithSessionID(runCtx, sessionID)

	// Sandbox agent file tools to the session cwd for the whole prompt.
	if s.guard != nil {
		runCtx = plugin.WithFileGuard(runCtx, s.guard)
	}

	s.cancelMu.Lock()
	s.cancel = cancel
	s.cancelMu.Unlock()

	defer func() {
		s.cancelMu.Lock()
		s.cancel = nil
		s.cancelMu.Unlock()
	}()

	processed := s.agent.ProcessInput(runCtx, text)

	_, err := s.agent.AskLoop(runCtx, processed, &chat.AskLoopConfig{
		StreamHandler: newNotifyHandler(notify),
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			// Persist partial progress so a cancelled turn survives restarts.
			m.saveSession(sessionID, s)
			return StopCancelled, nil
		}
		return StopRefusal, fmt.Errorf("acp/session: prompt in session %q: %w", sessionID, err)
	}

	m.saveSession(sessionID, s)

	return StopEndTurn, nil
}

// saveSession persists the session history best-effort. It must be called
// while holding s.mu so Messages() is read without racing the agent loop.
// Save failures are logged and never fail the prompt.
func (m *Manager) saveSession(sessionID string, s *session) {
	if m.store == nil {
		return
	}

	if err := m.store.save(sessionID, s.cwd, s.agent.Messages()); err != nil && m.state.Printer != nil {
		m.state.Printer.Warn("acp/session: persist session failed", "session", sessionID, "err", err)
	}
}

// Cancel cancels the in-flight prompt of the given session, if any.
// It is a no-op for idle or unknown sessions and safe to call repeatedly.
func (m *Manager) Cancel(sessionID string) {
	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	m.mu.Unlock()

	if !ok {
		return
	}

	s.cancelMu.Lock()
	defer s.cancelMu.Unlock()

	if s.cancel != nil {
		s.cancel()
	}
}
