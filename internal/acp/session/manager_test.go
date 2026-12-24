package session

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// fakeClient is a plugin.Client returning canned HTTP responses.
type fakeClient struct {
	mu   sync.Mutex
	resp func(req *http.Request) (*http.Response, error)
}

func (c *fakeClient) Do(req *http.Request) (*http.Response, error) {
	c.mu.Lock()
	fn := c.resp
	c.mu.Unlock()
	return fn(req)
}

// fakeFactory is a plugin.ClientFactory handing out a single fake client.
type fakeFactory struct {
	client *fakeClient
}

func (f *fakeFactory) Get() plugin.Client { return f.client }

func (f *fakeFactory) Put(_ plugin.Client) {}

func (f *fakeFactory) GetRetrier() plugin.Client { return f.Get() }

// fakeAgentStore is a minimal plugin.AgentStore with one agent.
type fakeAgentStore struct {
	agents map[string]*plugin.Agent
}

func (s *fakeAgentStore) Get(name string) (*plugin.Agent, error) {
	if a, ok := s.agents[name]; ok {
		return a, nil
	}
	return nil, plugin.ErrAgentNotFound
}

func (s *fakeAgentStore) List() []*plugin.Agent {
	result := make([]*plugin.Agent, 0, len(s.agents))
	for _, a := range s.agents {
		result = append(result, a)
	}
	return result
}

// passthroughMask is a plugin.MaskService that returns input unchanged.
type passthroughMask struct{}

func (passthroughMask) Process(_ context.Context, input string) string { return input }

// jsonResponse builds a canned HTTP response with a JSON body.
func jsonResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

const finalAnswerJSON = `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"final answer"}}]}`

// newTestManager builds a Manager backed by fake infrastructure (no real LLM).
// The returned fakeClient allows tests to control HTTP responses.
func newTestManager(t *testing.T) (*Manager, *fakeClient) {
	t.Helper()

	m, client, _ := newTestManagerWithConfigDir(t)
	return m, client
}

// newTestManagerWithConfigDir is newTestManager that also returns the config
// directory, so persistence tests can locate <configDir>/acp-sessions/.
func newTestManagerWithConfigDir(t *testing.T) (*Manager, *fakeClient, string) {
	t.Helper()

	configDir := t.TempDir()
	cfgPath := filepath.Join(configDir, "config.yml")
	if err := os.WriteFile(cfgPath, []byte("version: \"1.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	client := &fakeClient{
		resp: func(_ *http.Request) (*http.Response, error) {
			return jsonResponse(finalAnswerJSON), nil
		},
	}

	state := &plugin.State{
		Config:           cfg,
		Printer:          printer.New(io.Discard, false),
		AgentStore:       &fakeAgentStore{agents: map[string]*plugin.Agent{"test-agent": {Name: "test-agent"}}},
		ToolStore:        tools.NewStore(nil),
		RequesterFactory: &fakeFactory{client: client},
		MaskService:      passthroughMask{},
	}

	return NewManager(state, "test-agent"), client, configDir
}

func TestManagerNewSession(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		agentName string
		nilState  bool
		wantErr   error
	}{
		{name: "valid session", agentName: "test-agent"},
		{name: "unknown agent", agentName: "missing-agent", wantErr: plugin.ErrAgentNotFound},
		{name: "nil state", agentName: "test-agent", nilState: true, wantErr: ErrNilState},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := newTestManager(t)
			m.agentName = tt.agentName
			if tt.nilState {
				m.state = nil
			}

			id, err := m.NewSession(t.Context(), t.TempDir())
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("NewSession error = %v, want %v", err, tt.wantErr)
				}
				if id != "" {
					t.Errorf("NewSession id = %q on error, want empty", id)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}
			if _, perr := uuid.Parse(id); perr != nil {
				t.Errorf("NewSession id %q is not a valid UUID: %v", id, perr)
			}

			// Session IDs must be unique.
			id2, err := m.NewSession(t.Context(), t.TempDir())
			if err != nil {
				t.Fatalf("second NewSession error: %v", err)
			}
			if id2 == id {
				t.Errorf("NewSession returned duplicate id %q", id)
			}
		})
	}
}

func TestManagerPromptUnknownSession(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)

	reason, err := m.Prompt(t.Context(), "no-such-session", "hello", nil)
	if !errors.Is(err, ErrUnknownSession) {
		t.Errorf("Prompt error = %v, want ErrUnknownSession", err)
	}
	if reason != "" {
		t.Errorf("Prompt reason = %q on unknown session, want empty", reason)
	}
}

func TestManagerCancelIdleAndUnknown(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)

	// Cancel on unknown session is a no-op.
	m.Cancel("no-such-session")

	id, err := m.NewSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	// Cancel on idle session is a no-op and idempotent.
	m.Cancel(id)
	m.Cancel(id)

	// The session must remain usable after idle cancels.
	reason, err := m.Prompt(t.Context(), id, "hello", nil)
	if err != nil {
		t.Fatalf("Prompt after idle Cancel error: %v", err)
	}
	if reason != StopEndTurn {
		t.Errorf("Prompt reason = %q, want %q", reason, StopEndTurn)
	}
}

func TestManagerPrompt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		cancelCtx  bool
		resp       func(req *http.Request) (*http.Response, error)
		wantReason string
		wantErr    bool
	}{
		{
			name:       "success returns end_turn",
			wantReason: StopEndTurn,
		},
		{
			name:       "cancelled context returns cancelled",
			cancelCtx:  true,
			wantReason: StopCancelled,
		},
		{
			name: "agent error returns refusal",
			resp: func(_ *http.Request) (*http.Response, error) {
				return nil, errors.New("llm unavailable")
			},
			wantReason: StopRefusal,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, client := newTestManager(t)
			if tt.resp != nil {
				client.resp = tt.resp
			}

			id, err := m.NewSession(t.Context(), t.TempDir())
			if err != nil {
				t.Fatalf("NewSession error: %v", err)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancelCtx {
				cancel()
			}

			reason, err := m.Prompt(ctx, id, "hello", nil)
			if reason != tt.wantReason {
				t.Errorf("Prompt reason = %q, want %q", reason, tt.wantReason)
			}
			if tt.wantErr && err == nil {
				t.Error("Prompt error = nil, want error")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("Prompt error = %v, want nil", err)
			}
		})
	}
}

func TestManagerCancelInFlightPrompt(t *testing.T) {
	t.Parallel()

	m, client := newTestManager(t)

	started := make(chan struct{})
	client.resp = func(req *http.Request) (*http.Response, error) {
		close(started)
		// Block until the request context is cancelled by Manager.Cancel.
		<-req.Context().Done()
		return nil, req.Context().Err()
	}

	id, err := m.NewSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	type result struct {
		reason string
		err    error
	}
	done := make(chan result, 1)
	go func() {
		reason, perr := m.Prompt(t.Context(), id, "hello", nil)
		done <- result{reason: reason, err: perr}
	}()

	<-started
	m.Cancel(id)

	res := <-done
	if res.reason != StopCancelled {
		t.Errorf("Prompt reason after Cancel = %q, want %q", res.reason, StopCancelled)
	}
	if res.err != nil {
		t.Errorf("Prompt error after Cancel = %v, want nil", res.err)
	}

	// The session must remain usable after cancellation.
	client.mu.Lock()
	client.resp = func(_ *http.Request) (*http.Response, error) {
		return jsonResponse(finalAnswerJSON), nil
	}
	client.mu.Unlock()

	reason, err := m.Prompt(t.Context(), id, "again", nil)
	if err != nil {
		t.Fatalf("Prompt after Cancel error: %v", err)
	}
	if reason != StopEndTurn {
		t.Errorf("Prompt reason after Cancel = %q, want %q", reason, StopEndTurn)
	}
}

func TestManagerPromptHistoryPersists(t *testing.T) {
	t.Parallel()

	m, _ := newTestManager(t)

	id, err := m.NewSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	for range 2 {
		if reason, perr := m.Prompt(t.Context(), id, "hello", nil); perr != nil || reason != StopEndTurn {
			t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
		}
	}

	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()

	// system + (user + assistant) * 2
	if got := len(s.agent.Messages()); got != 5 {
		t.Errorf("message history length = %d, want 5", got)
	}
}

// Compile-time check that Manager exposes the exact backend contract methods.
var _ interface {
	NewSession(ctx context.Context, cwd string) (string, error)
	Prompt(ctx context.Context, sessionID, text string, notify acp.NotifyFunc) (string, error)
	Cancel(sessionID string)
} = (*Manager)(nil)
