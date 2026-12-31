package skillplugin

import (
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools/skill"
)

func init() {
	plugin.Register("skill", &Plugin{})
}

type Plugin struct {
	state *plugin.State
	tool  *skill.Tool
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s
	p.tool = skill.NewTool(s.SkillStore, s.Printer)
	s.ToolStore.Register(p.tool.Name(), p.tool.Description(), p.tool.FetchSkill)
	return nil
}
