package session

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/wmentor/go-magnetar/internal/acp"
	chat "github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
	"github.com/wmentor/go-magnetar/internal/stream"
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

	// autoTitle is derived from the first user message on the first save
	// and never recomputed afterwards (immutable). manualTitle overrides it
	// when set via SetTitle. title() resolves the effective value under
	// the prompt lock; currentTitle() reads it under titleMu so listings
	// never block behind a running prompt.
	autoTitle   string
	manualTitle string
	titleMu     sync.Mutex // guards autoTitle/manualTitle independently of the prompt lock

	mu sync.Mutex // serializes prompts within the session

	// pending counts prompts that have been admitted under m.mu but have
	// not yet acquired mu (queued or starting). Guarded by cancelMu and
	// included in isBusy, so CloseSession/eviction cannot close a session
	// between the map lookup in Prompt and the prompt lock acquisition.
	pending int

	cancelMu sync.Mutex         // guards cancel/pending independently of the prompt lock
	cancel   context.CancelFunc // cancellation handle of the running prompt; nil when idle

	activityMu sync.Mutex // guards activity independently of the prompt lock
	activity   time.Time  // last activity: creation, registration and prompt start/end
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

	// maxSessions caps the number of sessions kept: the most recently
	// active ones stay registered in memory and their history files stay
	// on disk; older idle sessions are evicted from memory and older
	// history files are pruned. Busy sessions are always exempt. Zero or
	// negative disables both. Set via SetMaxSessions.
	maxSessions int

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
// CLAUDE.md / GEMINI.md) is loaded from cwd, and every prompt runs with the
// guard installed via plugin.WithFileGuard, so agent file tools are sandboxed
// to the session cwd rather than the startup working directory.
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

	// Enforce the in-memory retention limit: the freshly registered session
	// is the most recently active one, so only older idle sessions evict.
	m.evictExcess(m.maxSessions)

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

	s.touch(time.Now())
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
	// Admit the prompt under m.mu: the pending counter marks the session
	// busy from lookup until the prompt lock is acquired, so CloseSession
	// and idle eviction cannot close it while this prompt is queued.
	m.mu.Lock()
	s, ok := m.sessions[sessionID]

	if ok {
		s.cancelMu.Lock()
		s.pending++
		s.cancelMu.Unlock()
	}
	m.mu.Unlock()

	if !ok {
		return "", fmt.Errorf("acp/session: prompt %q: %w", sessionID, ErrUnknownSession)
	}

	defer func() {
		s.cancelMu.Lock()
		s.pending--
		s.cancelMu.Unlock()
	}()

	s.mu.Lock()
	defer s.mu.Unlock()

	// Re-validate registration: CloseAll may have closed the session while
	// this prompt was queued on s.mu (CloseAll does not gate new prompts).
	// Running on a closed session would use an already-closed FileGuard.
	m.mu.Lock()
	registered := m.sessions[sessionID] == s
	m.mu.Unlock()

	if !registered {
		return "", fmt.Errorf("acp/session: prompt %q: %w", sessionID, ErrUnknownSession)
	}

	s.touch(time.Now())
	defer func() { s.touch(time.Now()) }()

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

	// Announce automatic compaction to the client so it knows the agent's
	// working context was summarized (the persisted full history is intact).
	// The callback runs synchronously inside AskLoop under s.mu; notify is
	// safe for concurrent use per the backend contract.
	s.agent.SetOnCompaction(func(before, after int) {
		if notify == nil {
			return
		}
		notify(acp.NotifyEvent{
			Kind: acp.KindCompaction,
			Text: fmt.Sprintf("[context compacted: %d → %d messages]", before, after),
			Meta: map[string]any{
				"compaction": map[string]any{"before": before, "after": after},
			},
		})
	})
	defer s.agent.SetOnCompaction(nil)

	handler := newNotifyHandler(notify)

	// Install a demoted handler into the context so nested agents (agent_*
	// tools, flow steps) stream into this session: their tool lifecycle
	// events are forwarded unchanged, while their text/reasoning deltas are
	// sent as thought chunks instead of mixing into the main agent's reply.
	// The top-level agent keeps the full handler via AskLoopConfig.
	if nh, ok := handler.(*notifyHandler); ok {
		runCtx = stream.WithHandler(runCtx, &subagentHandler{inner: nh})
	}

	_, err := s.agent.AskLoop(runCtx, processed, &chat.AskLoopConfig{
		StreamHandler: handler,
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			// Persist partial progress so a cancelled turn survives restarts.
			m.saveSession(sessionID, s, notify)
			return StopCancelled, nil
		}
		return StopRefusal, fmt.Errorf("acp/session: prompt in session %q: %w", sessionID, err)
	}

	m.saveSession(sessionID, s, notify)

	return StopEndTurn, nil
}

// SetMaxSessions sets the unified retention limit: the max most recently
// active sessions stay registered in memory (older idle sessions are evicted
// on registration) and the max most recently updated history files stay on
// disk (older files are pruned after every successful save). Busy sessions
// are always exempt. Zero or negative disables both. DefaultMaxSessions (30)
// is the recommended default used by acpFlow. Must be called before the
// manager is shared across goroutines.
func (m *Manager) SetMaxSessions(limit int) {
	m.maxSessions = limit
}

// saveSession persists the session history best-effort. It must be called
// while holding s.mu so FullMessages() is read without racing the agent loop.
// The archival full log is persisted (never the compacted working context),
// so compaction never destroys the stored conversation.
// On the first save the auto title is derived from the first user message
// (no LLM) and announced to the client via a session_info_update notify
// event. Save failures are logged and never fail the prompt. After a
// successful save the store is pruned to maxSessions files, exempting live
// sessions.
func (m *Manager) saveSession(sessionID string, s *session, notify acp.NotifyFunc) {
	msgs := s.agent.FullMessages()

	// Derive the auto title once, on the first save that has user text.
	// It is immutable afterwards; manual titles override it.
	newTitle := s.setAutoTitle(deriveTitle(msgs))
	title := s.currentTitle()

	if m.store != nil {
		if err := m.store.save(sessionID, s.cwd, title, msgs); err != nil {
			if m.state.Printer != nil {
				m.state.Printer.Warn("acp/session: persist session failed", "session", sessionID, "err", err)
			}

			return
		}

		m.pruneHistory()
	}

	// Announce the freshly generated title so clients can update their
	// session lists without polling (ACP session_info_update).
	if newTitle && notify != nil {
		notify(acp.NotifyEvent{Kind: acp.KindSessionInfoUpdate, Title: title})
	}
}

// pruneHistory enforces the maxSessions disk retention limit, exempting all
// live sessions. Best-effort: failures are logged, never propagated.
func (m *Manager) pruneHistory() {
	if m.store == nil || m.maxSessions <= 0 {
		return
	}

	m.mu.Lock()

	keep := make(map[string]bool, len(m.sessions))
	for id := range m.sessions {
		keep[id] = true
	}
	m.mu.Unlock()

	if err := m.store.prune(m.maxSessions, keep); err != nil && m.state.Printer != nil {
		m.state.Printer.Warn("acp/session: prune session history failed", "err", err)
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

	s.cancelInFlight()
}
