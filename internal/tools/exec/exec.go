package exec

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/security"
	"github.com/wmentor/go-magnetar/internal/shell"
	"github.com/wmentor/go-magnetar/internal/tools"
)

const (
	execTimeout       = 1 * time.Minute
	execOutputMaxSize = 64 * 1024
)

type fixedSizeWriter struct {
	data    []byte
	written int
	limit   int
	full    bool
}

func newFixedSizeWriter(limit int) *fixedSizeWriter {
	return &fixedSizeWriter{limit: limit, data: make([]byte, limit)}
}

func (w *fixedSizeWriter) Write(p []byte) (int, error) {
	remain := w.limit - w.written
	if len(p) > remain {
		p = p[:remain]
		w.full = true
	}

	n := copy(w.data[w.written:], p)
	w.written += n
	return n, nil
}

func (w *fixedSizeWriter) String() string {
	return string(w.data[:w.written])
}

func (w *fixedSizeWriter) Truncated() bool {
	return w.full
}

// streamingWriter tees output to both a capture buffer and the printer for real-time display.
type streamingWriter struct {
	capture *fixedSizeWriter
	printer printer.Printer
	label   string
	mu      sync.Mutex // Protects concurrent writes from stdout and stderr
}

func (w *streamingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	n, err := w.capture.Write(p)

	// Send to printer for real-time display
	if n > 0 {
		w.printer.StreamOutput(w.label, string(p[:n]))
	}

	return n, err
}

type Tool struct {
	cfg       *config.Config
	printer   printer.Printer
	state     *plugin.State
	execGuard *security.ExecGuard
}

func New(cfg *config.Config, p printer.Printer, state *plugin.State) *Tool {
	t := &Tool{
		cfg:       cfg,
		printer:   p,
		state:     state,
		execGuard: security.NewExecGuard(cfg),
	}
	t.execGuard.SetAskFunc(t.askUserForCommand)
	return t
}

func (t *Tool) Name() string {
	return "exec"
}

func (t *Tool) Description() string {
	return "Execute a shell command via \"sh -c\". The command runs with a clean environment " +
		"and the current working directory. Stdin can be provided for input."
}

func (t *Tool) Exec(ctx context.Context, params *ExecParams) (any, error) {
	if params == nil {
		params = &ExecParams{}
	}

	t.printer.ToolCall(printer.IconTool, "exec", "command", params.Command)

	if t.state.ReadOnly {
		t.printer.ToolCall(printer.IconBlocked, "the exec tool is forbidden in read-only mode", "command", params.Command)
		return nil, fmt.Errorf("the exec tool is forbidden in read-only mode")
	}

	allowed, reason := t.checkSecurity(ctx, params.Command)
	if !allowed {
		t.printer.Print(printer.IconBlocked, "exec: blocked dangerous command", "command", params.Command, "reason", reason)
		return nil, fmt.Errorf("exec blocked: %s", reason)
	}

	timeout := t.cfg.Duration("exec.timeout")
	if timeout != 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, execTimeout)
		defer cancel()
	}

	// #nosec G204 -- command validation is done in checkSecurity
	cmd := exec.CommandContext(ctx, "sh", "-c", params.Command)
	cmd.Stdin = strings.NewReader(params.Stdin)
	cmd.Dir = t.state.RootFor(ctx).Name()

	cmd.Env = makeEnvs()

	// Create streaming writer that tees output to both capture buffer and printer
	capture := newFixedSizeWriter(execOutputMaxSize)
	label := fmt.Sprintf("exec: %s", params.Command)
	writer := &streamingWriter{
		capture: capture,
		printer: t.printer,
		label:   label,
	}
	cmd.Stdout = writer
	cmd.Stderr = writer

	shell.SetupProcOpts(cmd)

	cmdErr := cmd.Run()

	if cmdErr != nil {
		t.printer.Error("exec: command failed", "command", params.Command, "error", cmdErr)
		if capture.Truncated() {
			return nil, fmt.Errorf("exec command failed: %w (output truncated to %d bytes)", cmdErr, execOutputMaxSize)
		}
		return nil, fmt.Errorf("exec command failed: %w\n%s", cmdErr, capture.String())
	}

	if capture.Truncated() {
		t.printer.Print(printer.IconAlert, "exec truncated output", "command", params.Command)
		return &tools.Response{
			Status: tools.StatusOK,
			Result: capture.String() + fmt.Sprintf("\n(output truncated to %d bytes)", execOutputMaxSize),
		}, nil
	}

	return &tools.Response{
		Status: tools.StatusOK,
		Result: capture.String(),
	}, nil
}

func (t *Tool) checkSecurity(ctx context.Context, command string) (bool, string) {
	if err := t.execGuard.Check(ctx, command, t.state.ReadOnly); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// askUserForCommand requests human confirmation before executing a guarded
// command via the AskService injected into plugin.State (printer-based in
// interactive modes, ACP permission request in ACP mode). Without an
// AskService the command is denied (fail-closed).
func (t *Tool) askUserForCommand(ctx context.Context, command, reason string) bool {
	if t.state.AskService == nil {
		t.printer.Print(printer.IconBlocked, "exec: no approval service, command denied", "command", command, "reason", reason)
		return false
	}

	message := fmt.Sprintf("Approve command execution: %s (reason: %s)", command, reason)

	return t.state.AskService.Ask(ctx, message)
}

func makeEnvs() []string {
	envs := []string{}
	for _, rec := range os.Environ() {
		pair := strings.SplitN(rec, "=", 2)
		key := pair[0]

		if envFilter.MatchString(key) {
			continue
		}
		envs = append(envs, rec)
	}
	return envs
}

var envFilter = regexp.MustCompile(`(?i)(pass|secr|cred|token|key|auth|pwd|cert|sign|salt|bearer|amqp|connect)`)

type ExecParams struct {
	Command string `json:"command" jsonschema_description:"The shell command to execute"`
	Stdin   string `json:"stdin,omitempty" jsonschema_description:"Standard input to pass to the command (optional)"`
}
