package editplugin

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools/confluence"
)

func init() {
	plugin.Register("chatcmd.edit", &Plugin{})
}

type Plugin struct {
	state *plugin.State
	tool  *confluence.EditTool
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s
	p.tool = confluence.NewEditTool(s.ConcreteConfig(), s.Printer, s.RequesterFactory, s)

	if s.Config.Bool("confluence.enable") && s.Config.String("confluence.base_url") != "" {
		hub.RegisterChatCommand(plugin.ChatCommand{
			Name:    "confluence.edit",
			Help:    "Edit a Confluence page. Usage: /confluence.edit <url> <markdown_file>",
			Execute: p.execute,
		})
	}

	return nil
}

func (p *Plugin) execute(_ context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	args := params.Args
	if args == "" {
		return messagef("Usage: /confluence.edit <url> <markdown_file>"), nil
	}

	// Split args into URL and markdown file
	parts := strings.Fields(args)
	if len(parts) < 2 {
		return messagef("Usage: /confluence.edit <url> <markdown_file>"), nil
	}

	url := parts[0]
	markdownFile := parts[1]

	// Extract page ID from URL
	pageID, err := confluence.ExtractPageIDURL(url)
	if err != nil {
		return messagef("Error extracting page ID from URL: %v\n", err), nil
	}

	if strings.Contains(url, "/x/") || strings.Contains(url, "/p/") {
		pageID, err = confluence.ResolveShortPageID(pageID)
		if err != nil {
			return messagef("Error resolve page ID from short URL: %v\n", err), nil
		}
	}

	// Read markdown content from file
	markdownContent, err := os.ReadFile(markdownFile)
	if err != nil {
		return messagef("Error reading markdown file %s: %v\n", markdownFile, err), nil
	}

	result, err := p.tool.EditPage(context.Background(), &confluence.EditPageParams{
		PageID:   pageID,
		Markdown: string(markdownContent),
	})
	if err != nil {
		return nil, errors.Wrap(err, "edit page")
	}
	_ = result // ignore return value

	return plugin.NopChatCommandResponse, nil
}

// messagef returns a usage or error message as the command output. Like the /tool error
// responses, it sets NoLog, because the message is not a result to keep.
func messagef(format string, args ...any) *plugin.ChatCommandResponse {
	var sb strings.Builder
	fmt.Fprintf(&sb, format, args...)
	return &plugin.ChatCommandResponse{Stdout: sb.String(), NoLog: true}
}
