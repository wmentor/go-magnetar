package execplugin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/wmentor/go-magnetar/internal/command/interceptor"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.exec", &Plugin{})
}

type Plugin struct {
	state       *plugin.State
	interceptor *interceptor.Interceptor
}

func (p *Plugin) Init(state *plugin.State, hub plugin.Hub) error {
	p.state = state
	p.interceptor = interceptor.New()
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "exec",
		Aliases: []string{"e"},
		Help:    "Execute a shell command. Usage: /exec <command> [args...]",
		Execute: p.execute,
	})
	return nil
}

func (p *Plugin) execute(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	args := strings.TrimSpace(params.Args)
	if args == "" {
		fmt.Fprintln(os.Stdout, "Usage: /exec <command> [args...]")
		return plugin.NopChatCommandResponse, nil
	}

	// security: block dangerous patterns
	if p.interceptor.IsDangerous(args) {
		fmt.Fprintln(os.Stdout, "Error: command blocked by security policy")
		return plugin.NopChatCommandResponse, nil
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", args)

	buffer := bytes.NewBuffer(nil)

	buffer.WriteString("```plain\n")

	cmd.Stdout = buffer
	cmd.Stderr = buffer

	// Set process group ID so we can kill the entire process tree
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	// Set cancel function to kill the entire process group when context is cancelled
	cmd.Cancel = func() error {
		// Kill the entire process group by sending signal to negative PID
		// Use the process PID as PGID since we set Setpgid: true
		if cmd.Process != nil {
			// Kill the entire process group using negative PID
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}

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
