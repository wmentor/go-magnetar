package sessionplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.save", &Plugin{})
}

// Plugin registers the /save.session chat command.
type Plugin struct{}

func (p *Plugin) Init(_ *plugin.State, hub plugin.Hub) error {
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "session.save",
		Aliases: []string{},
		Help:    "Save current conversation session to a file.",
		Execute: func(_ context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
			args := params.Args
			if args == "" {
				return &plugin.ChatCommandResponse{Stdout: "Usage: /session.save <filename>\n"}, nil
			}

			filename := filepath.Clean(common.ExpandHome(args))
			// Save the archival full log, not the working context: after
			// /compact the working context is a summary, and saving it
			// would permanently lose the conversation history.
			msgs := params.AgentHandler.FullMessages()

			data, err := json.MarshalIndent(msgs, "", "  ")
			if err != nil {
				return &plugin.ChatCommandResponse{Stdout: fmt.Sprintf("Error marshaling messages: %v\n", err)}, nil
			}

			if err := os.WriteFile(filename, data, 0o644); err != nil {
				return &plugin.ChatCommandResponse{Stdout: fmt.Sprintf("Error saving file: %v\n", err)}, nil
			}

			return &plugin.ChatCommandResponse{Stdout: fmt.Sprintf("Session saved to %s\n", filename)}, nil
		},
	})
	return nil
}
