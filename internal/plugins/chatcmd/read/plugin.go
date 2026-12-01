package readplugin

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tools/file/read"
)

func init() {
	plugin.Register("chatcmd.read", &Plugin{})
}

const (
	timeout = time.Second * 30
)

var fromTest = false //nolint:unused // used in tests.

type Plugin struct {
	state *plugin.State
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "read",
		Help:    "Read the contents of a file. Usage: /read <filename>",
		Execute: p.execute,
	})

	return nil
}

func (p *Plugin) execute(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := params.Args
	if args == "" {
		return &plugin.ChatCommandResponse{Stdout: "Usage: /read <filename>"}, nil
	}

	filename := common.ExpandHome(filepath.Clean(args))

	// Create a new tool instance with nil root for unrestricted file access
	tool := read.New(p.state.ConcreteConfig(), p.state.Printer, nil, p.state)

	content, err := tool.Exec(ctx, &read.FileReadParams{Filename: filename})
	if err != nil {
		return &plugin.ChatCommandResponse{Stdout: fmt.Sprintf("Error reading file %s: %v\n", filename, err)}, nil
	}

	// Extract the result from the tools.Response struct if needed
	var text string
	switch v := content.(type) {
	case string:
		text = v
	case *tools.Response:
		text = v.Result
	default:
		return &plugin.ChatCommandResponse{Stdout: "Error: unexpected response type from file_read tool\n"}, nil
	}

	p.state.ResponseStore.Push(text)
	return &plugin.ChatCommandResponse{Stdout: text}, nil
}
