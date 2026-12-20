package ssh

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/response"
)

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

func newTestTools(t *testing.T) *Tool {
	t.Helper()

	path := t.TempDir() + "/config.yml"
	if err := os.WriteFile(path, []byte("version: \"1.0\"\nssh:\n  enable: true\n"), 0o600); err != nil {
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

func TestSSHExecSuccess(t *testing.T) {
	t.Parallel()

	g := newTestTools(t)

	// This test will fail because we don't have a real SSH server,
	// but we can test that the error is properly formatted
	params := &SSHParams{
		Command: "echo test",
		Addr:    "user@nonexistent:22",
	}

	_, err := g.Exec(context.Background(), params)
	if err == nil {
		t.Fatalf("Exec() should return error for non-existent server")
	}
}

func TestSSHExecNoAddr(t *testing.T) {
	t.Parallel()

	g := newTestTools(t)

	params := &SSHParams{
		Command: "echo test",
		Addr:    "",
	}

	_, err := g.Exec(context.Background(), params)
	if err == nil {
		t.Fatalf("Exec() should return error when no address provided")
	}
}

const unknownUIDEnv = "SSH_TEST_UNKNOWN_UID"

// TestSSHExecCurrentUserErrorWrapsCause checks that the error returned when
// user.Current() fails keeps the original error in its chain. user.Current()
// only fails when the process UID has no passwd entry, so the test re-runs
// itself inside a Linux user namespace mapped to an unknown UID.
func TestSSHExecCurrentUserErrorWrapsCause(t *testing.T) {
	t.Parallel()

	if os.Getenv(unknownUIDEnv) != "1" {
		if runtime.GOOS != "linux" {
			t.Skip("requires Linux user namespaces")
		}

		if _, err := exec.LookPath("unshare"); err != nil {
			t.Skip("unshare not available")
		}

		cmd := exec.Command("unshare", "-Ur", "--map-user=424242", "--map-group=424242",
			os.Args[0], "-test.run=^TestSSHExecCurrentUserErrorWrapsCause$", "-test.v")
		cmd.Env = append(os.Environ(), unknownUIDEnv+"=1")

		out, err := cmd.CombinedOutput()
		if err != nil {
			output := string(out)
			childRan := strings.Contains(output, "=== RUN   TestSSHExecCurrentUserErrorWrapsCause")
			restricted := strings.Contains(output, "Operation not permitted") || strings.Contains(output, "Permission denied")
			if !childRan && restricted {
				t.Skipf("unprivileged user namespaces unavailable: %v\n%s", err, out)
			}

			t.Fatalf("child test failed: %v\n%s", err, out)
		}

		return
	}

	if _, err := user.Current(); err == nil {
		t.Skip("current user is known, cannot exercise the user.Current() failure path")
	}

	g := newTestTools(t)

	_, err := g.Exec(context.Background(), &SSHParams{Command: "echo test", Addr: "127.0.0.1:1"})
	if err == nil {
		t.Fatal("Exec() should return error when the current user cannot be resolved")
	}

	var unknown user.UnknownUserIdError
	if !errors.As(err, &unknown) {
		t.Fatalf("Exec() error = %q, want it to wrap the user.Current() error", err)
	}
}

func TestSSHExecReadOnlyMode(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/config.yml"
	if err := os.WriteFile(path, []byte("version: \"1.0\"\nssh:\n  enable: true\n"), 0o600); err != nil {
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

	params := &SSHParams{
		Command: "echo test",
		Addr:    "user@localhost:22",
	}

	_, err = g.Exec(context.Background(), params)
	if err == nil {
		t.Fatalf("Exec() should return error in read-only mode")
	}
}

func TestSSHExecDisabled(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/config.yml"
	if err := os.WriteFile(path, []byte("version: \"1.0\"\nssh:\n  enable: false\n"), 0o600); err != nil {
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
	g := New(cfg, p, &plugin.State{Config: cfg, ReadOnly: false, ResponseStore: responseStore, Root: rootFS})

	params := &SSHParams{
		Command: "echo test",
		Addr:    "user@localhost:22",
	}

	_, err = g.Exec(context.Background(), params)
	if err == nil {
		t.Fatalf("Exec() should return error when SSH is disabled")
	}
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
