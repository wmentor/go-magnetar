package promptplugin

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.prompt", &Plugin{})
}

type Plugin struct {
	state *plugin.State
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "prompt",
		Help:    "Show current system prompt or save it to a file.",
		Execute: p.execute,
	})
	return nil
}

func (p *Plugin) execute(_ context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	msgs := params.AgentHandler.Messages()
	if len(msgs) == 0 {
		return &plugin.ChatCommandResponse{
			Stdout: "No messages in context.\n",
		}, nil
	}

	systemPrompt := msgs[0].Content

	filename := strings.TrimSpace(params.Args)
	if filename == "" {
		return &plugin.ChatCommandResponse{
			Stdout: systemPrompt + "\n",
		}, nil
	}

	if err := os.WriteFile(filename, []byte(systemPrompt+"\n"), 0o644); err != nil {
		return nil, fmt.Errorf("prompt: failed to write file %s: %w", filename, err)
	}

	return &plugin.ChatCommandResponse{
		Stdout: fmt.Sprintf("System prompt saved to %s\n", filename),
	}, nil
}
