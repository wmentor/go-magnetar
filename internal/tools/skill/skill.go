package skill

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

type Tool struct {
	skillStore plugin.SkillStore
	printer    printer.Printer
}

func NewTool(skillStore plugin.SkillStore, p printer.Printer) *Tool {
	return &Tool{
		skillStore: skillStore,
		printer:    p,
	}
}

type Params struct {
	Name string `json:"name" jsonschema_description:"The name of the skill to retrieve"`
}

func (t *Tool) Name() string {
	return "skill"
}

func (t *Tool) Description() string {
	return "Retrieve the content and metadata of a skill by its name"
}

func (t *Tool) FetchSkill(ctx context.Context, params *Params) (any, error) {
	if params == nil {
		return nil, errors.New("skill tool invalid params")
	}

	t.printer.ToolCall(printer.IconSearch, "skill", "name", params.Name)

	skill, err := t.skillStore.Get(ctx, params.Name)
	if err != nil {
		return nil, fmt.Errorf("skill %q not found: %w", params.Name, err)
	}

	if !skill.Enable {
		return nil, fmt.Errorf("skill %q is disabled", params.Name)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Skill name: %s\n", skill.Name)
	fmt.Fprintf(&sb, "Skill directory: %s\n", skill.Location)
	sb.WriteString("Note: Resolve all relative paths mentioned in the skill instructions against the Skill directory above.\n\n")
	sb.WriteString("Skill content:\n")
	sb.WriteString(skill.Content)

	return &tools.Response{
		Status: tools.StatusOK,
		Result: sb.String(),
	}, nil
}
