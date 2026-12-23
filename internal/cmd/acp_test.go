package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestACPHTTPHandler(t *testing.T) {
	t.Parallel()

	t.Run("rejects non-POST methods", func(t *testing.T) {
		t.Parallel()

		handler := newACPHTTPHandler(context.Background(), &stubBackend{sessionID: "s1"}, "test", nil)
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
		handler := newACPHTTPHandler(context.Background(), backend, "test", nil)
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

// jsonQuote marshals s as a JSON string literal.
func jsonQuote(s string) string {
	data, _ := json.Marshal(s)

	return string(data)
}

// Compile-time check that the stub satisfies the backend contract.
var _ acp.SessionBackend = (*stubBackend)(nil)
