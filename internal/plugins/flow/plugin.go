package flowplugin

import (
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
	flowtool "github.com/wmentor/go-magnetar/internal/tools/flow"
)

func init() {
	plugin.Register("flow", &Plugin{})
}

type Plugin struct {
	state     *plugin.State
	flowTools []*flowtool.FlowTool
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	// Register task_state tool
	tool := flowtool.NewTaskStateTool(s.Printer)
	s.ToolStore.Register(tool.Name(), tool.Description(), tool.Exec, tools.OptionSequential())

	// Register task_create tool
	taskCreateTool := flowtool.NewTaskCreateTool(s.Printer)
	s.ToolStore.Register(taskCreateTool.Name(), taskCreateTool.Description(), taskCreateTool.Exec, tools.OptionSequential())

	// Register task_results tool
	taskResultsTool := flowtool.NewTaskResultsTool(s.Printer)
	s.ToolStore.Register(taskResultsTool.Name(), taskResultsTool.Description(), taskResultsTool.Exec, tools.OptionSequential())

	// Register flow tools if FlowStore is available
	if s.FlowStore != nil {
		p.flowTools = make([]*flowtool.FlowTool, 0)

		for _, flowInfo := range s.FlowStore.List() {
			if flowInfo.HideTool {
				continue
			}

			flowTool := flowtool.NewFlowTool(flowInfo.Name, s)
			p.flowTools = append(p.flowTools, flowTool)
			s.ToolStore.Register(flowTool.Name(), flowTool.Description(), flowTool.Exec, tools.OptionSequential())
		}
	}

	return nil
}
