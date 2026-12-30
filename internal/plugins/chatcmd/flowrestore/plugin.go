package flowrestorecmdplugin

import (
	"context"
	"fmt"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.flowrestore", &Plugin{})
}

type Plugin struct {
	state *plugin.State
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "flow-restore",
		Help:    "Restore a flow from a checkpoint file: /flow-restore <checkpoint-file>",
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

	if args == "" {
		return &plugin.ChatCommandResponse{
			Stdout: "Usage: /flow-restore <checkpoint-file>",
			NoLog:  true,
		}, nil
	}

	if err := p.state.FlowStore.Restore(ctx, args); err != nil {
		return &plugin.ChatCommandResponse{
			Stdout: fmt.Sprintf("Flow restore failed: %v", err),
			NoLog:  true,
		}, nil
	}

	return &plugin.ChatCommandResponse{
		Stdout: "Flow restored and completed successfully",
		NoLog:  true,
	}, nil
}
