package flowplugin

import (
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
	flowtool "github.com/wmentor/go-magnetar/internal/tools/flow"
)

func init() {
	plugin.Register("task_state", &Plugin{})
}

type Plugin struct {
	state *plugin.State
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	// Register task_state tool
	tool := flowtool.NewTaskStateTool(s.Printer)
	s.ToolStore.Register(tool.Name(), tool.Description(), tool.Exec, tools.OptionSequential())

	return nil
}
