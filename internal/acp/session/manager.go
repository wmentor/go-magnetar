package session

import (
	"context"
	"errors"
	"fmt"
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

	mu       sync.Mutex
	sessions map[string]*session
}

// NewManager creates a session manager that spawns agents named agentName
// using the shared plugin state.
func NewManager(state *plugin.State, agentName string) *Manager {
	return &Manager{
		state:     state,
		agentName: agentName,
		sessions:  make(map[string]*session),
	}
}

// NewSession creates a new agent session rooted at cwd and returns its unique
// session ID.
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

	// Shallow-copy the shared state so per-session fields (Root) do not leak
	// into other sessions or the startup state.
	state := m.state.Clone()

	if cwd != "" {
		guard, err := security.NewFileGuard(cwd, sessionGuardConfig{})
		if err != nil {
			return "", fmt.Errorf("acp/session: create file guard for cwd %q: %w", cwd, err)
		}
		guard.SetState(state)
		state.Root = guard
	}

	a, err := chat.New(m.agentName, state, nil)
	if err != nil {
		if state.Root != nil {
			_ = state.Root.Close()
		}
		return "", fmt.Errorf("acp/session: create agent %q: %w", m.agentName, err)
	}

	id := uuid.NewString()

	m.mu.Lock()
	m.sessions[id] = &session{agent: a, guard: state.Root}
	m.mu.Unlock()

	return id, nil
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
			return StopCancelled, nil
		}
		return StopRefusal, fmt.Errorf("acp/session: prompt in session %q: %w", sessionID, err)
	}

	return StopEndTurn, nil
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
