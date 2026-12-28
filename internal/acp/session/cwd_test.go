package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tools/file/read"
)

// TestNewSessionRootsAgentAtCwd verifies that each session gets its own
// FileGuard rooted at the session cwd: project context is loaded from cwd
// and the shared startup state is not mutated.
func TestNewSessionRootsAgentAtCwd(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contextFile string
		content     string
		wantLoaded  bool
	}{
		{name: "AGENTS.md loaded from cwd", contextFile: "AGENTS.md", content: "project-alpha rules", wantLoaded: true},
		{name: "CLAUDE.md fallback", contextFile: "CLAUDE.md", content: "project-beta rules", wantLoaded: true},
		{name: "GEMINI.md fallback", contextFile: "GEMINI.md", content: "project-gamma rules", wantLoaded: true},
		{name: "no context file", wantLoaded: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := newTestManager(t)
			m.state.AgentStore = &fakeAgentStore{agents: map[string]*plugin.Agent{
				"test-agent": {Name: "test-agent", Prompt: "base prompt", LoadContext: true},
			}}

			cwd := t.TempDir()
			if tt.contextFile != "" {
				if err := os.WriteFile(filepath.Join(cwd, tt.contextFile), []byte(tt.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			id, err := m.NewSession(t.Context(), cwd)
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}

			m.mu.Lock()
			s := m.sessions[id]
			m.mu.Unlock()

			if s.guard == nil {
				t.Fatal("session guard is nil, want per-session FileGuard")
			}
			// NewSession canonicalizes cwd (symlinks resolved), so compare
			// against the resolved directory (e.g. /var -> /private/var).
			wantCwd, cerr := filepath.EvalSymlinks(cwd)
			if cerr != nil {
				t.Fatalf("resolve cwd: %v", cerr)
			}
			if got := s.guard.Name(); got != wantCwd {
				t.Errorf("session guard root = %q, want %q", got, wantCwd)
			}

			// Project context must come from the session cwd.
			system := s.agent.Messages()[0].Content
			if tt.wantLoaded {
				if !strings.Contains(system, tt.content) {
					t.Errorf("system prompt does not contain project context %q", tt.content)
				}
			} else if strings.Contains(system, "Project context") {
				t.Error("system prompt contains project context, want none")
			}

			// The shared startup state must not be mutated.
			if m.state.Root != nil {
				t.Error("shared state Root was mutated by NewSession")
			}
		})
	}
}

// TestNewSessionCanonicalizesCwd verifies that NewSession resolves symlinked
// cwds itself, mirroring session/load, so direct callers get a symlink-free
// sandbox base even without protocol-layer canonicalization.
func TestNewSessionCanonicalizesCwd(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "symlinked cwd resolved to real directory"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := newTestManager(t)

			base := t.TempDir()
			realDir := filepath.Join(base, "real")
			if err := os.Mkdir(realDir, 0o755); err != nil {
				t.Fatal(err)
			}

			link := filepath.Join(base, "link")
			if err := os.Symlink(realDir, link); err != nil {
				t.Fatal(err)
			}

			id, err := m.NewSession(t.Context(), link)
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}

			wantCwd, err := filepath.EvalSymlinks(realDir)
			if err != nil {
				t.Fatal(err)
			}

			m.mu.Lock()
			s := m.sessions[id]
			m.mu.Unlock()

			if s.cwd != wantCwd {
				t.Errorf("session cwd = %q, want %q", s.cwd, wantCwd)
			}
			if s.guard.Name() != wantCwd {
				t.Errorf("guard root = %q, want %q", s.guard.Name(), wantCwd)
			}
		})
	}
}

// TestNewSessionGuardsAreIsolated verifies that two sessions with different
// cwds get independent guards: each confines access to its own cwd.
func TestNewSessionGuardsAreIsolated(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)

	cwdA := t.TempDir()
	cwdB := t.TempDir()

	if err := os.WriteFile(filepath.Join(cwdA, "a.txt"), []byte("A"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwdB, "b.txt"), []byte("B"), 0o600); err != nil {
		t.Fatal(err)
	}

	idA, err := m.NewSession(t.Context(), cwdA)
	if err != nil {
		t.Fatalf("NewSession A error: %v", err)
	}
	idB, err := m.NewSession(t.Context(), cwdB)
	if err != nil {
		t.Fatalf("NewSession B error: %v", err)
	}

	m.mu.Lock()
	sA, sB := m.sessions[idA], m.sessions[idB]
	m.mu.Unlock()

	if sA.guard == sB.guard {
		t.Fatal("sessions share the same guard")
	}

	// Session A can read its own file but not session B's.
	if _, err := sA.guard.ReadFile("a.txt"); err != nil {
		t.Errorf("guard A ReadFile(a.txt) error: %v", err)
	}
	if _, err := sA.guard.ReadFile(filepath.Join(cwdB, "b.txt")); !errors.Is(err, security.ErrForbidden) {
		t.Errorf("guard A ReadFile(cwdB/b.txt) error = %v, want ErrForbidden", err)
	}
	if _, err := sB.guard.ReadFile("b.txt"); err != nil {
		t.Errorf("guard B ReadFile(b.txt) error: %v", err)
	}
}

// TestPromptContextCarriesSessionGuard verifies that file tools executed with
// the prompt context resolve paths against the session cwd, not the startup
// working directory. It uses a real file_read tool bound to the shared state.
func TestPromptContextCarriesSessionGuard(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)

	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "session.txt"), []byte("session data"), 0o600); err != nil {
		t.Fatal(err)
	}

	id, err := m.NewSession(t.Context(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()

	// Simulate the tool-side view: a tool bound to the shared startup state
	// (Root == nil) must still see the session guard via the prompt context.
	tool := read.New(m.state.ConcreteConfig(), m.state.Printer, m.state)

	ctx := plugin.WithFileGuard(t.Context(), s.guard)
	res, err := tool.Exec(ctx, &read.FileReadParams{Filename: "session.txt"})
	if err != nil {
		t.Fatalf("file_read with session guard error: %v", err)
	}
	resp, ok := res.(*tools.Response)
	if !ok {
		t.Fatalf("file_read result type = %T, want *tools.Response", res)
	}
	if !strings.Contains(resp.Result, "session data") {
		t.Errorf("file_read result = %q, want session file content", resp.Result)
	}

	// Without the override the same relative path must not resolve to the
	// session cwd (startup state has no Root; the file does not exist in the
	// process working directory).
	if _, err := tool.Exec(t.Context(), &read.FileReadParams{Filename: "session.txt"}); err == nil {
		t.Error("file_read without session guard succeeded, want failure")
	}
}
