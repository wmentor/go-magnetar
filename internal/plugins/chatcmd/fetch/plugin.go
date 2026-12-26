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

	// usageMessage keeps the command in a code span, so the markdown renderer shows <url>
	// instead of dropping it as an HTML tag.
	usageMessage = "Usage: `/fetch <url> [file]`"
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
		return messagef(usageMessage), nil
	}

	parts := strings.Fields(args)
	if len(parts) == 0 {
		return messagef(usageMessage), nil
	}

	url := parts[0]
	var filename string
	if len(parts) >= 2 {
		filename = outputPath(parts[1])
	}

	content, err := p.tool.WebFetchEngine(ctx, url, true)
	if err != nil {
		return messagef("Error fetching URL: %v", err), nil
	}

	if filename != "" {
		if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
			return messagef("Error saving file: %v", err), nil
		}

		return &plugin.ChatCommandResponse{Stdout: fmt.Sprintf("Content saved to %s", filename)}, nil
	}

	// Stream content if StreamHandler is available
	if params.StreamHandler != nil {
		if err := params.StreamHandler.OnContent(ctx, content); err != nil {
			return messagef("Error streaming content: %v", err), nil
		}
		if err := params.StreamHandler.OnComplete(ctx); err != nil {
			return messagef("Error completing stream: %v", err), nil
		}
		p.state.ResponseStore.Push(content)
		return &plugin.ChatCommandResponse{Streamed: true}, nil
	}

	p.state.ResponseStore.Push(content)
	return &plugin.ChatCommandResponse{Stdout: content}, nil
}

// messagef returns a usage or error message as the command output. Like the /tool error
// responses, it sets NoLog, because the message is not a result to keep.
func messagef(format string, args ...any) *plugin.ChatCommandResponse {
	var sb strings.Builder
	fmt.Fprintf(&sb, format, args...)

	return &plugin.ChatCommandResponse{Stdout: sb.String(), NoLog: true}
}

// outputPath cleans the file argument of /fetch and expands a leading ~ to the home directory.
func outputPath(arg string) string {
	return common.ExpandHome(filepath.Clean(arg))
}
