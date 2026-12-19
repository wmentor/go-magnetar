package agentplugin

import (
	"context"
	"fmt"
	"strings"

	"github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.agent", &Plugin{})
}

type Plugin struct {
	state *plugin.State
	agent *agent.Agent
}

func (p *Plugin) Init(state *plugin.State, hub plugin.Hub) error {
	p.state = state
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "agent",
		Aliases: []string{},
		Help:    "List available subagents or switch by name. Usage: /agent [agent_name] [request]",
		Execute: p.execute,
	})

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "continue",
		Aliases: []string{},
		Help:    "Continue conversation with the last used agent. Usage: /continue <message>",
		Execute: p.continueAgent,
	})

	if state.AgentStore == nil {
		return nil
	}

	for _, agent := range state.AgentStore.List() {
		if agent == nil || agent.Disable {
			continue
		}

		if agent.Name == "generic" {
			continue
		}

		if agent.HideCommand {
			continue
		}

		hub.RegisterChatCommand(plugin.ChatCommand{
			Name:    agent.Name,
			Aliases: []string{},
			Help:    fmt.Sprintf("Run subagent `%s` (%s)", agent.Name, shortDescription(agent.Description)),
			Execute: func(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
				return p.execAgent(ctx, agent.Name, params.Args)
			},
		})
	}

	return nil
}

func shortDescription(description string) string {
	runes := []rune(description)

	if len(runes) > 61 {
		description = string(runes[:36]) + "..."
	}

	return description
}

func (p *Plugin) execute(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	args := strings.TrimSpace(params.Args)
	if args == "" {
		return &plugin.ChatCommandResponse{
			Stdout: listAgents(p.state.AgentStore),
			NoLog:  true,
		}, nil
	}

	// Split agent name from request
	parts := splitArgs(args, 2)
	if len(parts) == 0 || parts[0] == "" {
		return &plugin.ChatCommandResponse{
			Stdout: "Error: agent name is required\n",
			NoLog:  true,
		}, nil
	}

	agentName := parts[0]
	request := ""
	if len(parts) > 1 {
		request = parts[1]
	}

	return p.execAgent(ctx, agentName, request)
}

func (p *Plugin) execAgent(ctx context.Context, agentName string, request string) (*plugin.ChatCommandResponse, error) {
	// Create subagent
	sa, err := agent.New(agentName, p.state, nil)
	if err != nil {
		return &plugin.ChatCommandResponse{
			Stdout: fmt.Sprintf("Error creating subagent %q: %v\n", agentName, err),
			NoLog:  true,
		}, nil
	}

	p.state.Printer.SetActivity(agentName)
	defer p.state.Printer.SetActivity("")

	// Store the subagent instance
	p.agent = sa

	if strings.TrimSpace(request) == "" {
		request = "Proceed with your task."
	}

	response, err := sa.Ask(ctx, request)
	if err != nil {
		response = fmt.Sprintf("Error asking subagent %q: %v\n", agentName, err)
		p.state.ResponseStore.Push(response)
		return &plugin.ChatCommandResponse{
			Stdout: response,
			NoLog:  true,
		}, nil
	}

	p.state.ResponseStore.Push(response)

	return &plugin.ChatCommandResponse{
		Stdout: response,
		NoLog:  true,
	}, nil
}

func (p *Plugin) continueAgent(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	if p.agent == nil {
		return &plugin.ChatCommandResponse{
			Stdout: "Error: no agent available to continue the conversation\n",
			NoLog:  true,
		}, nil
	}

	request := strings.TrimSpace(params.Args)
	if request == "" {
		return &plugin.ChatCommandResponse{
			Stdout: "Error: message is required\n",
			NoLog:  true,
		}, nil
	}

	agentName := p.agent.Name()
	p.state.Printer.SetActivity(agentName)
	defer p.state.Printer.SetActivity("")

	response, err := p.agent.Ask(ctx, request)
	if err != nil {
		response = fmt.Sprintf("Error continuing conversation: %v\n", err)
	}

	p.state.ResponseStore.Push(response)

	return &plugin.ChatCommandResponse{
		Stdout: response,
		NoLog:  true,
	}, nil
}

func listAgents(agentStore plugin.AgentStore) string {
	var sb strings.Builder
	sb.WriteString("Available agents:\n")
	if agentStore == nil {
		return sb.String()
	}

	for _, agent := range agentStore.List() {
		if agent.Disable {
			continue
		}
		if agent.HideCommand {
			continue
		}
		if agent.Description != "" {
			fmt.Fprintf(&sb, "  * `%s` - %s\n", agent.Name, agent.Description)
		} else {
			fmt.Fprintf(&sb, "  * `%s`\n", agent.Name)
		}
	}
	return sb.String()
}

// splitArgs splits the input string into at most n parts, separated by a space.
// It returns a slice of at least length 1.
func splitArgs(s string, n int) []string {
	result := make([]string, 0, n)
	start := 0
	count := 0

	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			if count == 0 {
				result = append(result, s[start:i])
				count++
				start = i + 1
			} else if count < n-1 {
				result = append(result, s[start:i])
				count++
				start = i + 1
			}
		}
	}
	result = append(result, s[start:])

	// Ensure at least one element
	if len(result) == 0 {
		result = []string{""}
	}

	return result
}
