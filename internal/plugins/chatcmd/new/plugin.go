package newplugin

import (
	"context"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.new", &Plugin{})
}

// Plugin registers the /new chat command.
type Plugin struct{}

func (p *Plugin) Init(_ *plugin.State, hub plugin.Hub) error {
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name: "new",
		Help: "Start a new session and clear conversation history.",
		Execute: func(_ context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
			params.AgentHandler.Reset()
			return &plugin.ChatCommandResponse{Stdout: "New session started. Context cleared."}, nil
		},
	})
	return nil
}
