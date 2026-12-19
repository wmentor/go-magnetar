package flowcmdplugin

import (
	"context"
	"fmt"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.flow", &Plugin{})
}

type Plugin struct {
	state *plugin.State
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "flow",
		Help:    "List available flows or execute a flow: /flow [name] [input]",
		Execute: p.execute,
	})

	return nil
}

func (p *Plugin) execute(ctx context.Context, input *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	if p.state.FlowStore == nil {
		return &plugin.ChatCommandResponse{
			Stdout: "Flow system is not initialized",
			NoLog:  true,
		}, nil
	}

	args := strings.TrimSpace(input.Args)

	// No args: list flows
	if args == "" {
		flows := p.state.FlowStore.List()
		if len(flows) == 0 {
			return &plugin.ChatCommandResponse{
				Stdout: "No flows available",
				NoLog:  true,
			}, nil
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Available flows:\n\n")
		for _, f := range flows {
			if f.HideCommand {
				continue
			}
			fmt.Fprintf(&sb, "- **%s**: %s\n", f.Name, f.Description)
		}

		return &plugin.ChatCommandResponse{
			Stdout: sb.String(),
			NoLog:  true,
		}, nil
	}

	// Has args: execute flow
	parts := strings.SplitN(args, " ", 2)
	flowName := parts[0]
	flowInput := ""
	if len(parts) > 1 {
		flowInput = parts[1]
	}

	if err := p.state.FlowStore.Exec(ctx, flowName, flowInput); err != nil {
		return &plugin.ChatCommandResponse{
			Stdout: fmt.Sprintf("Flow execution failed: %v", err),
			NoLog:  true,
		}, nil
	}

	return &plugin.ChatCommandResponse{
		Stdout: fmt.Sprintf("Flow '%s' completed successfully", flowName),
		NoLog:  true,
	}, nil
}
