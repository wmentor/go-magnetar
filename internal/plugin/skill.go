package plugin

import (
	"context"
	"fmt"
	"strings"
)

type Skill struct {
	Name        string
	Description string
	Content     string
	Enable      bool
	Location    string
}

func (s *Skill) Clone() *Skill {
	return &Skill{
		Name:        s.Name,
		Description: s.Description,
		Content:     s.Content,
		Enable:      s.Enable,
		Location:    s.Location,
	}
}

// String returns the formatted skill content for tool responses.
func (s *Skill) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Skill name: %s\n", s.Name)
	fmt.Fprintf(&sb, "Skill directory: %s\n", s.Location)
	sb.WriteString("Note: Resolve all relative paths mentioned in the skill instructions against the Skill directory above.\n\n")
	sb.WriteString("Skill content:\n")
	sb.WriteString(s.Content)
	return sb.String()
}

type SkillStore interface {
	List(ctx context.Context) ([]*Skill, error)
	Get(ctx context.Context, skillName string) (*Skill, error)
}
