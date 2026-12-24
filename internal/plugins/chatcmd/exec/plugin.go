package execplugin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/security"
	"github.com/wmentor/go-magnetar/internal/shell"
)

func init() {
	plugin.Register("chatcmd.exec", &Plugin{})
}

type Plugin struct {
	state     *plugin.State
	execGuard *security.ExecGuard
}

func (p *Plugin) Init(state *plugin.State, hub plugin.Hub) error {
	p.state = state
	p.execGuard = security.NewExecGuard(state.Config)
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "exec",
		Aliases: nil,
		Help:    "Execute a shell command. Usage: /exec <command> [args...]",
		Execute: p.execute,
	})
	return nil
}

func (p *Plugin) execute(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	args := strings.TrimSpace(params.Args)
	if args == "" {
		return &plugin.ChatCommandResponse{Stdout: "Usage: /exec <command> [args...]"}, nil
	}

	// security: block dangerous patterns
	if err := p.execGuard.Check(ctx, args, p.state.ReadOnly); err != nil {
		//nolint:nilerr // Intentionally return nil error: blocked command is a user-facing message, not a system error.
		return &plugin.ChatCommandResponse{Stdout: "Error: command blocked by security policy"}, nil
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", args)

	buffer := bytes.NewBuffer(nil)

	buffer.WriteString("```plain\n")

	cmd.Stdout = buffer
	cmd.Stderr = buffer

	shell.SetupProcOpts(cmd)

	err := cmd.Run()
	if err != nil {
		// Check if context was cancelled
		if ctx.Err() != nil {
			return nil, fmt.Errorf("command cancelled")
		}
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			fmt.Fprintf(buffer, "\n[Exit code: %d]\n", exitErr.ExitCode())
		} else {
			fmt.Fprintf(buffer, "\n[Error: %v]\n", err)
		}
	}

	buffer.WriteString("```\n")

	p.state.ResponseStore.Push(buffer.String())

	return &plugin.ChatCommandResponse{Stdout: buffer.String()}, nil
}
