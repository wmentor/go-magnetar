package skill

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// mockPrinter is a minimal mock of the printer.Printer interface.
type mockPrinter struct {
	toolCalls []string
}

func (m *mockPrinter) Verbose(_ bool)           {}
func (m *mockPrinter) Debug(_ string, _ ...any) {}
func (m *mockPrinter) Info(_ string, _ ...any)  {}
func (m *mockPrinter) Warn(_ string, _ ...any)  {}
func (m *mockPrinter) Error(_ string, _ ...any) {}
func (m *mockPrinter) ToolCall(_ string, message string, _ ...any) {
	m.toolCalls = append(m.toolCalls, message)
}
func (m *mockPrinter) Print(_ string, _ string, _ ...any) {}
func (m *mockPrinter) PrintRaw(_ string)                  {}
func (m *mockPrinter) StreamOutput(_ string, _ string)    {}
func (m *mockPrinter) Ask(_ string) string                { return "" }
func (m *mockPrinter) ToolEmptyLine()                     {}
func (m *mockPrinter) EmptyLine()                         {}
func (m *mockPrinter) SetActivity(_ string)               {}
func (m *mockPrinter) SetFlowProgress(_, _ int)           {}

// mockSkillStore is a mock implementation of plugin.SkillStore.
type mockSkillStore struct {
	skills map[string]*plugin.Skill
	err    error
}

func (m *mockSkillStore) List(_ context.Context) ([]*plugin.Skill, error) {
	if m.err != nil {
		return nil, m.err
	}
	result := make([]*plugin.Skill, 0, len(m.skills))
	for _, s := range m.skills {
		result = append(result, s)
	}
	return result, nil
}

func (m *mockSkillStore) Get(_ context.Context, skillName string) (*plugin.Skill, error) {
	if m.err != nil {
		return nil, m.err
	}
	s, ok := m.skills[skillName]
	if !ok {
		return nil, errors.New("skill not found")
	}
	return s, nil
}

func TestNewTool(t *testing.T) {
	t.Parallel()

	store := &mockSkillStore{}
	prt := &mockPrinter{}

	tool := NewTool(store, prt)

	require.NotNil(t, tool)
	assert.Equal(t, store, tool.skillStore)
	assert.Equal(t, prt, tool.printer)
}

func TestTool_Name(t *testing.T) {
	t.Parallel()

	tool := NewTool(&mockSkillStore{}, &mockPrinter{})
	assert.Equal(t, "skill", tool.Name())
}

func TestTool_Description(t *testing.T) {
	t.Parallel()

	tool := NewTool(&mockSkillStore{}, &mockPrinter{})
	assert.Contains(t, tool.Description(), "skill")
}

func TestTool_FetchSkill(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		params     *Params
		store      *mockSkillStore
		wantErr    bool
		errContain string
		wantResult string
	}{
		{
			name:       "nil params",
			params:     nil,
			store:      &mockSkillStore{},
			wantErr:    true,
			errContain: "invalid params",
		},
		{
			name:   "skill not found",
			params: &Params{Name: "nonexistent"},
			store: &mockSkillStore{
				skills: map[string]*plugin.Skill{},
			},
			wantErr:    true,
			errContain: "not found",
		},
		{
			name:   "skill disabled",
			params: &Params{Name: "my-skill"},
			store: &mockSkillStore{
				skills: map[string]*plugin.Skill{
					"my-skill": {
						Name:     "my-skill",
						Content:  "some content",
						Enable:   false,
						Location: "/tmp/skills/my-skill",
					},
				},
			},
			wantErr:    true,
			errContain: "disabled",
		},
		{
			name:   "skill enabled",
			params: &Params{Name: "my-skill"},
			store: &mockSkillStore{
				skills: map[string]*plugin.Skill{
					"my-skill": {
						Name:     "my-skill",
						Content:  "Do something useful.",
						Enable:   true,
						Location: "/home/user/.go-magnetar/skills/my-skill",
					},
				},
			},
			wantErr: false,
			wantResult: "Skill name: my-skill\n" +
				"Skill directory: /home/user/.go-magnetar/skills/my-skill\n" +
				"Note: Resolve all relative paths mentioned in the skill instructions against the Skill directory above.\n\n" +
				"Skill content:\n" +
				"Do something useful.",
		},
		{
			name:   "store returns error",
			params: &Params{Name: "broken"},
			store: &mockSkillStore{
				skills: map[string]*plugin.Skill{},
				err:    errors.New("connection lost"),
			},
			wantErr:    true,
			errContain: "not found",
		},
		{
			name:   "empty name",
			params: &Params{Name: ""},
			store: &mockSkillStore{
				skills: map[string]*plugin.Skill{},
			},
			wantErr:    true,
			errContain: "not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			prt := &mockPrinter{}
			tool := NewTool(tt.store, prt)

			result, err := tool.FetchSkill(context.Background(), tt.params)

			if tt.wantErr {
				require.Error(t, err)
				if tt.errContain != "" {
					assert.Contains(t, err.Error(), tt.errContain)
				}
				assert.Nil(t, result)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)

			resp, ok := result.(*tools.Response)
			require.True(t, ok, "result should be *tools.Response")
			assert.Equal(t, tools.StatusOK, resp.Status)
			assert.Equal(t, tt.wantResult, resp.Result)

			// Verify printer was called
			require.Len(t, prt.toolCalls, 1)
			assert.Equal(t, "skill", prt.toolCalls[0])
		})
	}
}
