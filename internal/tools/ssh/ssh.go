package ssh

import (
	"context"
	"fmt"
	"os/user"
	"strings"
	"sync"
	"time"

	"github.com/melbahja/goph/v2"

	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/security"
	"github.com/wmentor/go-magnetar/internal/tools"
)

const (
	execTimeout       = 1 * time.Minute
	execOutputMaxSize = 64 * 1024
)

// fixedSizeWriter is a bounded buffer that tracks whether it's full.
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
	return "ssh"
}

func (t *Tool) Description() string {
	return "Execute a shell command on a remote server via SSH. Connection parameters (user, port, key, " +
		"password, use_ssh_agent) are loaded from ssh.* config."
}

func (t *Tool) Exec(ctx context.Context, params *SSHParams) (any, error) {
	if params == nil {
		params = &SSHParams{}
	}

	t.printer.ToolCall(printer.IconTool, "ssh", "command", params.Command, "addr", params.Addr)

	if t.state.ReadOnly {
		t.printer.ToolCall(printer.IconBlocked, "the ssh tool is forbidden in read-only mode", "command", params.Command)
		return nil, fmt.Errorf("the ssh tool is forbidden in read-only mode")
	}

	if !t.cfg.Bool("ssh.enable") {
		t.printer.Print(printer.IconBlocked, "ssh: disabled")
		return nil, fmt.Errorf("ssh disabled")
	}

	allowed, reason := t.checkSecurity(ctx, params.Command)
	if !allowed {
		t.printer.Print(printer.IconBlocked, "ssh: blocked dangerous command", "command", params.Command, "reason", reason)
		return nil, fmt.Errorf("ssh blocked: %s", reason)
	}

	if params.Addr == "" {
		t.printer.Error("ssh: no address provided")
		return nil, fmt.Errorf("no address provided")
	}

	sshUser := t.cfg.String("ssh.user")
	if params.User != "" {
		sshUser = strings.TrimSpace(params.User)
	}
	if sshUser == "" {
		usr, err := user.Current()
		if err != nil {
			t.printer.Error("ssh: failed to get current user", "err", err)
			return nil, fmt.Errorf("failed to get current user: %w", err)
		}
		sshUser = usr.Username
	}

	remoteDir := t.cfg.String("ssh.remote_dir")
	if params.Dir != "" {
		remoteDir = strings.TrimSpace(params.Dir)
	}
	if remoteDir == "" {
		remoteDir = "$HOME"
	}

	timeout := t.cfg.Int("ssh.timeout")
	if timeout <= 0 {
		timeout = 120
	}

	var opts []goph.Option
	if key := t.cfg.String("ssh.key"); key != "" {
		key = common.ExpandHome(key)
		opts = append(opts, goph.WithKeyFile(key, ""))
	} else if password := t.cfg.String("ssh.password"); password != "" {
		opts = append(opts, goph.WithPassword(password))
	} else if t.cfg.Bool("ssh.use_ssh_agent") {
		opts = append(opts, goph.WithDefaultAgent())
	} else {
		t.printer.Error("ssh: no authentication method configured")
		return nil, fmt.Errorf("no authentication method configured")
	}

	opts = append(opts, goph.WithTimeout(time.Duration(timeout)*time.Second), goph.WithInsecureIgnoreHostKey())

	client, err := goph.New(sshUser, params.Addr, opts...)
	if err != nil {
		t.printer.Error("ssh: connection failed", "addr", params.Addr, "err", err)
		return nil, fmt.Errorf("ssh connection failed: %w", err)
	}
	defer client.Close()

	cmdStr := params.Command
	if remoteDir != "" {
		cmdStr = "cd " + remoteDir + " && " + params.Command
	}
	cmd, err := client.Command("sh", "-c", cmdStr)
	if err != nil {
		t.printer.Error("ssh: failed to create command", "command", params.Command, "err", err)
		return nil, fmt.Errorf("failed to create SSH command: %w", err)
	}

	// Create streaming writer that tees output to both capture buffer and printer
	capture := newFixedSizeWriter(execOutputMaxSize)
	label := fmt.Sprintf("ssh: %s@%s: %s", sshUser, params.Addr, params.Command)
	writer := &streamingWriter{
		capture: capture,
		printer: t.printer,
		label:   label,
	}
	cmd.Stdout = writer
	cmd.Stderr = writer
	if params.Stdin != "" {
		cmd.Stdin = strings.NewReader(params.Stdin)
	}

	cmdErr := cmd.Run()
	if cmdErr != nil {
		t.printer.Error("ssh: command execution failed", "command", params.Command, "err", cmdErr)
		if capture.Truncated() {
			return nil, fmt.Errorf("command execution failed: %w (output truncated to %d bytes)", cmdErr, execOutputMaxSize)
		}
		return nil, fmt.Errorf("command execution failed: %w\n%s", cmdErr, capture.String())
	}

	if capture.Truncated() {
		t.printer.Print(printer.IconAlert, "ssh truncated output", "command", params.Command)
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
		t.printer.Print(printer.IconBlocked, "ssh: no approval service, command denied", "command", command, "reason", reason)
		return false
	}

	message := fmt.Sprintf("Approve SSH command execution: %s (reason: %s)", command, reason)

	return t.state.AskService.Ask(ctx, message)
}

type SSHParams struct {
	Command string `json:"command" jsonschema_description:"The shell command to execute"`
	Stdin   string `json:"stdin,omitempty" jsonschema_description:"Standard input to pass to the command (optional)"`
	Addr    string `json:"addr" jsonschema_description:"Remote server address (hostname or hostname:port, required)"`
	User    string `json:"user,omitempty" jsonschema_description:"SSH username (optional, if not provided uses ssh.user from config)"`
	Dir     string `json:"dir,omitempty" jsonschema_description:"Remote working directory (optional, if not provided uses ssh.remote_dir from config)"`
}
