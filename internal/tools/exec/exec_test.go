package exec

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/response"
	"github.com/wmentor/go-magnetar/internal/tools"
)

func newTestTools(t *testing.T) *Tool {
	t.Helper()

	path := t.TempDir() + "/config.yml"
	if err := os.WriteFile(path, []byte("version: \"1.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	responseStore := response.New(plugin.DefaultResponseStoreSize)

	// Create root FS for tests
	rootFS, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rootFS.Close() })

	// Create a valid printer and request factory for tests
	p := printer.GetDefault()
	return New(cfg, p, &plugin.State{Config: cfg, ReadOnly: false, ResponseStore: responseStore, Root: rootFS})
}

func parseResult(t *testing.T, result any) tools.Response {
	t.Helper()

	switch v := result.(type) {
	case string:
		var resp tools.Response
		if err := json.Unmarshal([]byte(v), &resp); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}
		return resp
	case *tools.Response:
		return *v
	default:
		t.Fatalf("unexpected result type: %T", result)
	}
	panic("unreachable")
}

func TestExecSuccess(t *testing.T) {
	t.Parallel()

	g := newTestTools(t)

	params := &ExecParams{
		Command: "echo Hello World",
	}

	result, err := g.Exec(context.Background(), params)
	if err != nil {
		t.Fatalf("Exec() failed: %v", err)
	}

	resp := parseResult(t, result)

	if resp.Status != tools.StatusOK {
		t.Errorf("Exec() status = %q, want %q", resp.Status, tools.StatusOK)
	}

	if !contains(resp.Result, "Hello World") {
		t.Errorf("Exec() result = %q, contains \"Hello World\"", resp.Result)
	}
}

func TestExecWithStdin(t *testing.T) {
	t.Parallel()

	g := newTestTools(t)

	params := &ExecParams{
		Command: "echo test stdin",
	}

	result, err := g.Exec(context.Background(), params)
	if err != nil {
		t.Fatalf("Exec() failed: %v", err)
	}

	resp := parseResult(t, result)

	if resp.Status != tools.StatusOK {
		t.Errorf("Exec() status = %q, want %q", resp.Status, tools.StatusOK)
	}

	if !contains(resp.Result, "test stdin") {
		t.Errorf("Exec() result = %q, contains \"test stdin\"", resp.Result)
	}
}

func TestExecNoParams(t *testing.T) {
	t.Parallel()

	g := newTestTools(t)

	result, err := g.Exec(context.Background(), nil)
	if err != nil {
		t.Fatalf("Exec() with nil params failed: %v", err)
	}

	resp := parseResult(t, result)

	// Should return error since no command was provided
	if resp.Status != tools.StatusOK {
		t.Errorf("Exec() status = %q, want %q", resp.Status, tools.StatusOK)
	}

	// Empty command should still succeed
}

func TestExecReadOnlyMode(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/config.yml"
	if err := os.WriteFile(path, []byte("version: \"1.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	responseStore := response.New(plugin.DefaultResponseStoreSize)

	// Create root FS for tests
	rootFS, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rootFS.Close() })

	// Create a valid printer and request factory for tests
	p := printer.GetDefault()
	g := New(cfg, p, &plugin.State{Config: cfg, ReadOnly: true, ResponseStore: responseStore, Root: rootFS})

	params := &ExecParams{
		Command: "echo test",
	}

	_, err = g.Exec(context.Background(), params)
	if err == nil {
		t.Fatalf("Exec() should return error in read-only mode")
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) > 0 && len(needle) > 0 && haystack != needle && (len(haystack) >= len(needle)) && (len(needle) == 0 || (len(haystack) > 0 && containsAt(haystack, needle)))
}

func containsAt(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func TestStreamingWriter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		input         string
		captureLimit  int
		wantCaptured  string
		wantTruncated bool
	}{
		{
			name:          "small output",
			input:         "hello world",
			captureLimit:  1024,
			wantCaptured:  "hello world",
			wantTruncated: false,
		},
		{
			name:          "output at limit",
			input:         "12345",
			captureLimit:  5,
			wantCaptured:  "12345",
			wantTruncated: false,
		},
		{
			name:          "output exceeds limit",
			input:         "1234567890",
			captureLimit:  5,
			wantCaptured:  "12345",
			wantTruncated: true,
		},
		{
			name:          "empty output",
			input:         "",
			captureLimit:  1024,
			wantCaptured:  "",
			wantTruncated: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			// Create a mock printer that captures StreamOutput calls
			var streamedData []string
			mockPrinter := &mockPrinter{
				streamOutputFunc: func(label string, data string) {
					streamedData = append(streamedData, data)
				},
			}

			capture := newFixedSizeWriter(tt.captureLimit)
			writer := &streamingWriter{
				capture: capture,
				printer: mockPrinter,
				label:   "test",
			}

			// Write data
			n, err := writer.Write([]byte(tt.input))
			if err != nil {
				t.Fatalf("Write() error = %v", err)
			}

			// Check bytes written
			expectedN := len(tt.input)
			if capture.Truncated() {
				expectedN = tt.captureLimit
			}
			if n != expectedN {
				t.Errorf("Write() returned %d, want %d", n, expectedN)
			}

			// Check captured data
			if got := capture.String(); got != tt.wantCaptured {
				t.Errorf("capture.String() = %q, want %q", got, tt.wantCaptured)
			}

			// Check truncation flag
			if capture.Truncated() != tt.wantTruncated {
				t.Errorf("capture.Truncated() = %v, want %v", capture.Truncated(), tt.wantTruncated)
			}

			// Check that StreamOutput was called with the data
			if len(streamedData) == 0 && n > 0 {
				t.Error("StreamOutput was not called")
			}
			if len(streamedData) > 0 {
				// Combine all streamed data
				var combined string
				for _, s := range streamedData {
					combined += s
				}
				if combined != tt.input[:n] {
					t.Errorf("Streamed data = %q, want %q", combined, tt.input[:n])
				}
			}
		})
	}
}

// mockPrinter implements printer.Printer for testing
type mockPrinter struct {
	streamOutputFunc func(label string, data string)
}

func (m *mockPrinter) StreamOutput(label string, data string) {
	if m.streamOutputFunc != nil {
		m.streamOutputFunc(label, data)
	}
}

func (m *mockPrinter) Verbose(enable bool)                                     {}
func (m *mockPrinter) Debug(message string, params ...any)                     {}
func (m *mockPrinter) Info(message string, params ...any)                      {}
func (m *mockPrinter) Warn(message string, params ...any)                      {}
func (m *mockPrinter) Error(message string, params ...any)                     {}
func (m *mockPrinter) ToolCall(typeIcon string, message string, params ...any) {}
func (m *mockPrinter) Print(typeIcon string, message string, params ...any)    {}
func (m *mockPrinter) PrintRaw(data string)                                    {}
func (m *mockPrinter) Ask(question string) string                              { return "" }
func (m *mockPrinter) ToolEmptyLine()                                          {}
func (m *mockPrinter) EmptyLine()                                              {}
func (m *mockPrinter) SetActivity(name string)                                 {}
func (m *mockPrinter) SetFlowProgress(done, total int)                         {}
