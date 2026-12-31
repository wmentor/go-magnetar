package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSkill_Clone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		skill *Skill
	}{
		{
			"empty skill",
			&Skill{},
		},
		{
			"skill with all fields",
			&Skill{
				Name:        "test-skill",
				Description: "test description",
				Content:     "test content",
				Enable:      true,
				Location:    "/path/to/skill",
			},
		},
		{
			"skill with empty content",
			&Skill{
				Name:        "empty-content-skill",
				Description: "description with empty content",
				Enable:      false,
			},
		},
		{
			"skill with disabled flag",
			&Skill{
				Name:   "disabled-skill",
				Enable: false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cloned := tt.skill.Clone()

			if cloned == nil {
				t.Fatal("Clone() returned nil")
			}

			if cloned.Name != tt.skill.Name {
				t.Errorf("Name: got %q, want %q", cloned.Name, tt.skill.Name)
			}

			if cloned.Description != tt.skill.Description {
				t.Errorf("Description: got %q, want %q", cloned.Description, tt.skill.Description)
			}

			if cloned.Content != tt.skill.Content {
				t.Errorf("Content: got %q, want %q", cloned.Content, tt.skill.Content)
			}

			if cloned.Enable != tt.skill.Enable {
				t.Errorf("Enable: got %v, want %v", cloned.Enable, tt.skill.Enable)
			}

			if cloned.Location != tt.skill.Location {
				t.Errorf("Location: got %q, want %q", cloned.Location, tt.skill.Location)
			}

			if cloned == tt.skill {
				t.Error("Clone() returned same pointer")
			}
		})
	}
}

func TestSkill_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		skill    *Skill
		expected string
	}{
		{
			name: "full skill",
			skill: &Skill{
				Name:     "coding",
				Content:  "You are a coding expert.",
				Enable:   true,
				Location: "/home/user/.go-magnetar/skills/coding",
			},
			expected: "Skill name: coding\n" +
				"Skill directory: /home/user/.go-magnetar/skills/coding\n" +
				"Note: Resolve all relative paths mentioned in the skill instructions against the Skill directory above.\n\n" +
				"Skill content:\n" +
				"You are a coding expert.",
		},
		{
			name: "empty fields",
			skill: &Skill{
				Name:     "",
				Content:  "",
				Location: "",
			},
			expected: "Skill name: \n" +
				"Skill directory: \n" +
				"Note: Resolve all relative paths mentioned in the skill instructions against the Skill directory above.\n\n" +
				"Skill content:\n",
		},
		{
			name: "multiline content",
			skill: &Skill{
				Name:     "review",
				Content:  "Line 1\nLine 2\nLine 3",
				Location: "/tmp/skills/review",
			},
			expected: "Skill name: review\n" +
				"Skill directory: /tmp/skills/review\n" +
				"Note: Resolve all relative paths mentioned in the skill instructions against the Skill directory above.\n\n" +
				"Skill content:\n" +
				"Line 1\nLine 2\nLine 3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, tt.skill.String())
		})
	}
}
