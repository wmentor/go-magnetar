package clearplugin

import (
	"context"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.clear", &Plugin{})
}

// Plugin registers the /clear chat command.
type Plugin struct{}

func (p *Plugin) Init(_ *plugin.State, hub plugin.Hub) error {
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "clear",
		Aliases: []string{},
		Help:    "Clear the terminal screen.",
		Execute: func(_ context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
			return &plugin.ChatCommandResponse{Clear: true}, nil
		},
	})
	return nil
}
