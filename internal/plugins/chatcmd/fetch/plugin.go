package fetchplugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools/web/webfetch"
)

func init() {
	plugin.Register("chatcmd.fetch", &Plugin{})
}

const (
	timeout = time.Second * 30
)

type Plugin struct {
	tool  *webfetch.Tool
	state *plugin.State
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.tool = webfetch.NewTool(s.ConcreteConfig(), s.Printer, s.RequesterFactory, s)
	p.state = s

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "fetch",
		Help:    "Fetch content from a URL. Usage: /fetch <url> [file]",
		Aliases: []string{"f"},
		Execute: p.execute,
	})

	return nil
}

func (p *Plugin) execute(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := params.Args
	if args == "" {
		fmt.Fprintln(os.Stdout, "Usage: /fetch <url> [file]")
		return plugin.NopChatCommandResponse, nil
	}

	parts := strings.Fields(args)
	if len(parts) == 0 {
		fmt.Fprintln(os.Stdout, "Usage: /fetch <url> [file]")
		return plugin.NopChatCommandResponse, nil
	}

	url := parts[0]
	var filename string
	if len(parts) >= 2 {
		filename = outputPath(parts[1])
	}

	content, err := p.tool.WebFetchEngine(ctx, url, true)
	if err != nil {
		fmt.Fprintf(os.Stdout, "Error fetching URL: %v\n", err)
		return plugin.NopChatCommandResponse, nil
	}

	if filename != "" {
		if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
			fmt.Fprintf(os.Stdout, "Error saving file: %v\n", err)
			return plugin.NopChatCommandResponse, nil
		}

		return &plugin.ChatCommandResponse{Stdout: fmt.Sprintf("Content saved to %s", filename)}, nil
	}

	p.state.ResponseStore.Push(content)
	return &plugin.ChatCommandResponse{Stdout: content}, nil
}

// outputPath cleans the file argument of /fetch and expands a leading ~ to the home directory.
func outputPath(arg string) string {
	return common.ExpandHome(filepath.Clean(arg))
}
