package imapplugin

import (
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tools/imap"
)

func init() { plugin.Register("imap", &Plugin{}) }

type Plugin struct{ tool *imap.Tool }

func (p *Plugin) Init(s *plugin.State, _ plugin.Hub) error {
	if !s.Config.Bool("imap.enable") {
		return nil
	}
	p.tool = imap.New(s)
	s.ToolStore.Register("imap_list_folders", "List folders in the configured IMAP account.", p.tool.ListFolders, tools.OptionSequential())
	s.ToolStore.Register("imap_search", "Search messages in an IMAP folder and return their UIDs.", p.tool.Search, tools.OptionSequential())
	s.ToolStore.Register(
		"imap_read",
		"Read one IMAP message by sequence number or UID, including its Markdown body and attachment names.",
		p.tool.Read,
		tools.OptionSequential(),
	)
	return nil
}
