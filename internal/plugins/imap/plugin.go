package imapplugin

import (
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tools/imap"
)

func init() { plugin.Register("imap", &Plugin{}) }

type Plugin struct {
	listTool   *imap.ListFoldersTool
	searchTool *imap.SearchTool
	readTool   *imap.ReadTool
}

func (p *Plugin) Init(s *plugin.State, _ plugin.Hub) error {
	if !s.Config.Bool("imap.enable") {
		return nil
	}
	p.listTool = imap.NewListFoldersTool(s)
	s.ToolStore.Register(p.listTool.Name(), p.listTool.Description(), p.listTool.Exec)
	p.searchTool = imap.NewSearchTool(s)
	s.ToolStore.Register(p.searchTool.Name(), p.searchTool.Description(), p.searchTool.Exec)
	p.readTool = imap.NewReadTool(s)
	s.ToolStore.Register(
		p.readTool.Name(),
		p.readTool.Description(),
		p.readTool.Exec,
		tools.OptionSequential(),
	)
	return nil
}
