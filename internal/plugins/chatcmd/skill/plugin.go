package skillplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.skill", &Plugin{})
}

// Plugin registers the /skill chat command.
type Plugin struct {
	state *plugin.State
}

func (p *Plugin) Init(state *plugin.State, hub plugin.Hub) error {
	p.state = state

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "skill",
		Aliases: []string{"sk"},
		Help:    "List available skills or load/activate a skill",
		Execute: p.executeSkill,
	})

	// Register individual commands for each enabled skill
	if state.SkillStore != nil {
		skills, err := state.SkillStore.List(context.Background())
		if err == nil {
			for _, skill := range skills {
				if skill == nil || !skill.Enable {
					continue
				}

				hub.RegisterChatCommand(plugin.ChatCommand{
					Name:    skill.Name,
					Aliases: []string{},
					Help:    fmt.Sprintf("Run skill `%s` (%s)", skill.Name, shortDescription(skill.Description)),
					Execute: func(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
						// Prepend skill name to args so executeSkill can parse it
						newArgs := skill.Name
						if params.Args != "" {
							newArgs += " " + params.Args
						}
						return p.executeSkill(ctx, &plugin.ChatCommandInput{Args: newArgs})
					},
				})
			}
		}
	}

	return nil
}

// shortDescription truncates a description to fit in help text.
func shortDescription(description string) string {
	runes := []rune(description)
	if len(runes) > 61 {
		description = string(runes[:36]) + "..."
	}
	return description
}

// executeSkill handles the /skill command execution.
func (p *Plugin) executeSkill(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	args := params.Args
	if args == "" {
		return &plugin.ChatCommandResponse{
			Stdout: listSkills(ctx, p.state.SkillStore),
		}, nil
	}

	parts := strings.SplitN(args, " ", 2)
	skillName := strings.TrimSpace(parts[0])
	optionalText := ""
	if len(parts) == 2 {
		optionalText = strings.TrimSpace(parts[1])
	}

	skill, err := p.state.SkillStore.Get(ctx, skillName)
	if err != nil {
		return nil, fmt.Errorf("failed to load skill '%s': %w", skillName, err)
	}

	if !skill.Enable {
		return nil, fmt.Errorf("skill '%s' is not enabled", skillName)
	}

	// If no user message, generate default instruction
	if optionalText == "" {
		optionalText = fmt.Sprintf("Use instructions from skill: %s", skillName)
	}

	// Build skill content for tool response
	skillContent := skill.String()

	// Generate unique call ID
	callID := "call_skill_" + uuid.NewString()[:8]

	// Build tool call arguments safely using json.Marshal
	toolArgs, err := json.Marshal(map[string]string{"name": skillName})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal skill arguments: %w", err)
	}

	// Build synthetic messages
	messages := []openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleUser,
			Content: optionalText,
		},
		{
			Role: openai.ChatMessageRoleAssistant,
			ToolCalls: []openai.ToolCall{{
				ID:   callID,
				Type: openai.ToolTypeFunction,
				Function: openai.FunctionCall{
					Name:      "skill",
					Arguments: string(toolArgs),
				},
			}},
		},
		{
			Role:       openai.ChatMessageRoleTool,
			ToolCallID: callID,
			Name:       "skill",
			Content:    skillContent,
		},
	}

	return &plugin.ChatCommandResponse{
		Stdout:   fmt.Sprintf("Loaded skill: %s\n\n", skillName),
		Messages: messages,
	}, nil
}

func listSkills(ctx context.Context, skillStore plugin.SkillStore) string {
	skills, err := skillStore.List(ctx)
	if err != nil {
		return fmt.Sprintf("failed to list skills: %v\n", err)
	}

	var sb strings.Builder
	sb.WriteString("Available skills:\n")

	for _, skill := range skills {
		if !skill.Enable {
			continue
		}
		if skill.Description != "" {
			fmt.Fprintf(&sb, "  * `%s` - %s\n", skill.Name, skill.Description)
		} else {
			fmt.Fprintf(&sb, "  * `%s`\n", skill.Name)
		}
	}

	return sb.String()
}

// MakeApplySkillMessage creates a skill message that can be sent to the agent.
// This is a public function that can be used by other packages.
func MakeApplySkillMessage(skill *plugin.Skill, optionalText string) string {
	var sb strings.Builder

	sb.WriteString("# SKILL: `")
	sb.WriteString(skill.Name)
	sb.WriteString("`\n\n")
	sb.WriteString(skill.Content)

	sb.WriteString("\n\nIMPORTANT: to solve the next problem, use the skill `")
	sb.WriteString(skill.Name)
	sb.WriteString("`\n")

	if optionalText != "" {
		sb.WriteString("# Problem:\n\n")
		sb.WriteString(optionalText)
		sb.WriteString("\n")
	}

	return sb.String()
}
