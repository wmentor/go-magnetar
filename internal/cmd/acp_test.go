package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// stubBackend is a minimal acp.SessionBackend for transport tests.
type stubBackend struct {
	sessionID string
	prompted  string
}

func (s *stubBackend) NewSession(_ context.Context, _ string) (string, error) {
	return s.sessionID, nil
}

func (s *stubBackend) Prompt(_ context.Context, _, text string, notify acp.NotifyFunc) (string, error) {
	s.prompted = text

	if notify != nil {
		notify(acp.NotifyEvent{Kind: "agent_message_chunk", Text: "chunk:" + text})
	}

	return "end_turn", nil
}

func (s *stubBackend) Cancel(_ string) {}

// newACPTestState builds a plugin.State with only Config set from YAML content.
func newACPTestState(t *testing.T, yaml string) *plugin.State {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yml")

	content := "version: \"1.0\"\n" + yaml
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	return &plugin.State{Config: cfg}
}

func TestValidateACPMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode string
		want string
	}{
		{"empty defaults to stdio", "", "stdio"},
		{"stdio passes through", "stdio", "stdio"},
		{"http passes through", "http", "http"},
		{"invalid value rejected", "websocket", ""},
		{"case sensitive", "STDIO", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := validateACPMode(tt.mode); got != tt.want {
				t.Fatalf("validateACPMode(%q) = %q, want %q", tt.mode, got, tt.want)
			}
		})
	}
}

func TestACPListenAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "defaults",
			yaml: "",
			want: ":12124",
		},
		{
			name: "explicit host and port",
			yaml: "acp:\n  server:\n    host: 127.0.0.1\n    port: 9000\n",
			want: "127.0.0.1:9000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := newACPTestState(t, tt.yaml)

			if got := acpListenAddr(state); got != tt.want {
				t.Fatalf("acpListenAddr() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestACPEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "default endpoint",
			yaml: "",
			want: "/acp",
		},
		{
			name: "custom endpoint",
			yaml: "acp:\n  server:\n    endpoint: /agent\n",
			want: "/agent",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := newACPTestState(t, tt.yaml)

			if got := acpEndpoint(state); got != tt.want {
				t.Fatalf("acpEndpoint() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestACPSessionMaxSessions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		yaml string
		want int
	}{
		{name: "default 30", yaml: "", want: 30},
		{
			name: "explicit limit",
			yaml: "acp:\n  session:\n    max_sessions: 10\n",
			want: 10,
		},
		{
			name: "zero disables retention",
			yaml: "acp:\n  session:\n    max_sessions: 0\n",
			want: 0,
		},
		{
			name: "negative disables retention",
			yaml: "acp:\n  session:\n    max_sessions: -1\n",
			want: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := newACPTestState(t, tt.yaml)

			if got := acpSessionMaxSessions(state); got != tt.want {
				t.Fatalf("acpSessionMaxSessions() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestACPHTTPHandler(t *testing.T) {
	t.Parallel()

	t.Run("rejects non-POST methods", func(t *testing.T) {
		t.Parallel()

		handler := newACPHTTPHandler(context.Background(), &stubBackend{sessionID: "s1"}, "test", nil, acp.NewSessionRegistry())
		srv := httptest.NewServer(handler)
		defer srv.Close()

		resp, err := http.Get(srv.URL) //nolint:noctx // test-only request
		if err != nil {
			t.Fatalf("GET request: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusMethodNotAllowed)
		}

		if got := resp.Header.Get("Allow"); got != http.MethodPost {
			t.Fatalf("Allow = %q, want %q", got, http.MethodPost)
		}
	})

	t.Run("serves ndjson JSON-RPC over POST", func(t *testing.T) {
		t.Parallel()

		backend := &stubBackend{sessionID: "sess-1"}
		handler := newACPHTTPHandler(context.Background(), backend, "test", nil, acp.NewSessionRegistry())
		srv := httptest.NewServer(handler)
		defer srv.Close()

		cwd := t.TempDir()

		var body strings.Builder
		body.WriteString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}` + "\n")
		body.WriteString(`{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":` + jsonQuote(cwd) + `}}` + "\n")
		body.WriteString(`{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"sess-1",` +
			`"prompt":[{"type":"text","text":"hello"}]}}` + "\n")

		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, strings.NewReader(body.String()))
		if err != nil {
			t.Fatalf("create request: %v", err)
		}

		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("POST request: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
		}

		if ct := resp.Header.Get("Content-Type"); ct != "application/x-ndjson" {
			t.Fatalf("Content-Type = %q, want application/x-ndjson", ct)
		}

		responses := map[float64]map[string]any{}

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}

			var msg map[string]any
			if err := json.Unmarshal([]byte(line), &msg); err != nil {
				t.Fatalf("invalid JSON line %q: %v", line, err)
			}

			if id, ok := msg["id"].(float64); ok {
				responses[id] = msg
			}
		}

		if err := scanner.Err(); err != nil {
			t.Fatalf("read response: %v", err)
		}

		for _, id := range []float64{1, 2, 3} {
			msg, ok := responses[id]
			if !ok {
				t.Fatalf("missing response for id %v", id)
			}

			if _, hasErr := msg["error"]; hasErr {
				t.Fatalf("response for id %v carries error: %v", id, msg["error"])
			}
		}

		result, ok := responses[2]["result"].(map[string]any)
		if !ok || result["sessionId"] != "sess-1" {
			t.Fatalf("session/new result = %v, want sessionId sess-1", responses[2]["result"])
		}

		promptResult, ok := responses[3]["result"].(map[string]any)
		if !ok || promptResult["stopReason"] != "end_turn" {
			t.Fatalf("session/prompt result = %v, want stopReason end_turn", responses[3]["result"])
		}

		if backend.prompted != "hello" {
			t.Fatalf("backend received prompt %q, want %q", backend.prompted, "hello")
		}
	})
}

// postACP sends one ndjson JSON-RPC POST and returns the decoded responses
// keyed by numeric request id.
func postACP(t *testing.T, srv *httptest.Server, body string) map[float64]map[string]any {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, strings.NewReader(body))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	responses := map[float64]map[string]any{}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("invalid JSON line %q: %v", line, err)
		}

		if id, ok := msg["id"].(float64); ok {
			responses[id] = msg
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("read response: %v", err)
	}

	return responses
}

// TestACPHTTPHandlerCrossPostSessions is the regression test for the HTTP
// cross-POST session bug: a session created via session/new in POST #1 must
// be usable for session/prompt and fs/* requests in POST #2, because the
// session registry is shared across Serve calls.
func TestACPHTTPHandlerCrossPostSessions(t *testing.T) {
	t.Parallel()

	t.Run("prompt and fs on second POST reuse session", func(t *testing.T) {
		t.Parallel()

		backend := &stubBackend{sessionID: "sess-1"}
		registry := acp.NewSessionRegistry()
		defer registry.CloseAll()

		handler := newACPHTTPHandler(context.Background(), backend, "test", nil, registry)
		srv := httptest.NewServer(handler)
		defer srv.Close()

		cwd := t.TempDir()

		if err := os.WriteFile(filepath.Join(cwd, "a.txt"), []byte("file body"), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}

		// POST #1: create the session, then the stream ends.
		responses := postACP(t, srv, `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":`+jsonQuote(cwd)+`}}`+"\n")

		result, ok := responses[1]["result"].(map[string]any)
		if !ok || result["sessionId"] != "sess-1" {
			t.Fatalf("session/new result = %v, want sessionId sess-1", responses[1])
		}

		// POST #2: prompt, fs read and fs write with the same session ID.
		var body strings.Builder
		body.WriteString(`{"jsonrpc":"2.0","id":1,"method":"session/prompt","params":{"sessionId":"sess-1",` +
			`"prompt":[{"type":"text","text":"hello"}]}}` + "\n")
		body.WriteString(`{"jsonrpc":"2.0","id":2,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"a.txt"}}` + "\n")
		body.WriteString(`{"jsonrpc":"2.0","id":3,"method":"fs/write_text_file",` +
			`"params":{"sessionId":"sess-1","path":"out.txt","content":"written"}}` + "\n")
		body.WriteString(`{"jsonrpc":"2.0","id":4,"method":"fs/read_text_file","params":{"sessionId":"sess-1","path":"../escape.txt"}}` + "\n")
		body.WriteString(`{"jsonrpc":"2.0","id":5,"method":"session/prompt","params":{"sessionId":"ghost",` +
			`"prompt":[{"type":"text","text":"hello"}]}}` + "\n")

		responses = postACP(t, srv, body.String())

		for _, id := range []float64{1, 2, 3} {
			msg, ok := responses[id]
			if !ok {
				t.Fatalf("missing response for id %v", id)
			}

			if _, hasErr := msg["error"]; hasErr {
				t.Fatalf("response for id %v carries error: %v", id, msg["error"])
			}
		}

		promptResult, ok := responses[1]["result"].(map[string]any)
		if !ok || promptResult["stopReason"] != "end_turn" {
			t.Fatalf("session/prompt result = %v, want stopReason end_turn", responses[1]["result"])
		}

		readResult, ok := responses[2]["result"].(map[string]any)
		if !ok || readResult["content"] != "file body" {
			t.Fatalf("fs/read result = %v, want file body", responses[2]["result"])
		}

		data, err := os.ReadFile(filepath.Join(cwd, "out.txt"))
		if err != nil || string(data) != "written" {
			t.Fatalf("fs/write did not write session file: %q, %v", data, err)
		}

		// Sandbox enforcement survives across POSTs: outside-cwd reads and
		// unknown sessions are still rejected.
		for _, id := range []float64{4, 5} {
			if _, hasErr := responses[id]["error"]; !hasErr {
				t.Fatalf("response for id %v must carry an error: %v", id, responses[id])
			}
		}
	})

	t.Run("parallel POSTs prompt different sessions", func(t *testing.T) {
		t.Parallel()

		backend := &countingStubBackend{}
		registry := acp.NewSessionRegistry()
		defer registry.CloseAll()

		handler := newACPHTTPHandler(context.Background(), backend, "test", nil, registry)
		srv := httptest.NewServer(handler)
		defer srv.Close()

		const sessions = 4

		var body strings.Builder
		for i := 1; i <= sessions; i++ {
			body.WriteString(`{"jsonrpc":"2.0","id":` + strconv.Itoa(i) +
				`,"method":"session/new","params":{"cwd":` + jsonQuote(t.TempDir()) + `}}` + "\n")
		}

		responses := postACP(t, srv, body.String())
		for i := 1; i <= sessions; i++ {
			if _, hasErr := responses[float64(i)]["error"]; hasErr {
				t.Fatalf("session/new %d failed: %v", i, responses[float64(i)])
			}
		}

		var wg sync.WaitGroup

		for i := 1; i <= sessions; i++ {
			wg.Go(func() {
				line := `{"jsonrpc":"2.0","id":1,"method":"session/prompt","params":{"sessionId":` +
					jsonQuote("sess-"+strconv.Itoa(i)) + `,"prompt":[{"type":"text","text":"go"}]}}` + "\n"

				out := postACP(t, srv, line)

				result, ok := out[1]["result"].(map[string]any)
				if !ok || result["stopReason"] != "end_turn" {
					t.Errorf("parallel prompt %d result = %v, want stopReason end_turn", i, out[1])
				}
			})
		}

		wg.Wait()

		if got := backend.promptCount(); got != sessions {
			t.Fatalf("backend prompt count = %d, want %d", got, sessions)
		}
	})
}

// countingStubBackend is a concurrency-safe stub backend issuing sequential
// session IDs and counting prompts.
type countingStubBackend struct {
	mu       sync.Mutex
	seq      int
	prompted int
}

func (s *countingStubBackend) NewSession(_ context.Context, _ string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.seq++

	return "sess-" + strconv.Itoa(s.seq), nil
}

func (s *countingStubBackend) Prompt(_ context.Context, _, _ string, _ acp.NotifyFunc) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.prompted++

	return "end_turn", nil
}

func (s *countingStubBackend) Cancel(_ string) {}

func (s *countingStubBackend) promptCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.prompted
}

// jsonQuote marshals s as a JSON string literal.
func jsonQuote(s string) string {
	data, _ := json.Marshal(s)

	return string(data)
}

// Compile-time check that the stub satisfies the backend contract.
var _ acp.SessionBackend = (*stubBackend)(nil)
