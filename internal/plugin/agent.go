package plugin

import (
	"errors"
	"slices"
)

var (
	ErrAgentNotFound = errors.New("agent not found")
	ErrAgentName     = errors.New("agent name not found in store")
)

// Agent represents a chat agent with its configuration and state.
type Agent struct {
	Name           string
	Description    string
	Prompt         string
	Profile        string
	AvailableTools []string
	Disable        bool
	HideCommand    bool
	HideTool       bool
	LoadContext    bool
	Temperature    *float64
}

// Copy creates a deep copy of the Agent.
func (a *Agent) Copy() *Agent {
	if a == nil {
		return nil
	}

	var temperature *float64
	if a.Temperature != nil {
		temperature = new(*a.Temperature)
	}

	return &Agent{
		Name:           a.Name,
		Description:    a.Description,
		Prompt:         a.Prompt,
		Profile:        a.Profile,
		AvailableTools: slices.Clone(a.AvailableTools),
		Disable:        a.Disable,
		HideCommand:    a.HideCommand,
		HideTool:       a.HideTool,
		LoadContext:    a.LoadContext,
		Temperature:    temperature,
	}
}

type AgentStore interface {
	Get(agentName string) (*Agent, error)
	List() []*Agent
}
