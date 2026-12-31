package skillplugin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/mask"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// mockSkillStore is a mock implementation of plugin.SkillStore.
type mockSkillStore struct {
	skills map[string]*plugin.Skill
}

func (m *mockSkillStore) List(_ context.Context) ([]*plugin.Skill, error) {
	result := make([]*plugin.Skill, 0, len(m.skills))
	for _, s := range m.skills {
		result = append(result, s)
	}
	return result, nil
}

func (m *mockSkillStore) Get(_ context.Context, skillName string) (*plugin.Skill, error) {
	s, ok := m.skills[skillName]
	if !ok {
		return nil, assert.AnError
	}
	return s, nil
}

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

// mockHub is a minimal mock of the plugin.Hub interface.
type mockHub struct{}

func (m *mockHub) RegisterChatCommand(_ plugin.ChatCommand)       {}
func (m *mockHub) RegisterPreprocessor(_ plugin.PreprocessorFunc) {}
func (m *mockHub) Go(_ func(ctx context.Context))                 {}
func (m *mockHub) Stop()                                          {}

// newTestToolStore creates a real tools.Store with a minimal config.
func newTestToolStore(t *testing.T) *tools.Store {
	t.Helper()

	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")
	configContent := `version: "1.0"
profile: default
profiles:
  default:
    llm:
      model: test-model
`
	require.NoError(t, os.WriteFile(configPath, []byte(configContent), 0o644))

	cfg, err := config.Load(configPath)
	require.NoError(t, err)

	maskService := mask.NewService(cfg)
	return tools.NewStore(maskService)
}

func TestPlugin_Init(t *testing.T) {
	t.Parallel()

	skillStore := &mockSkillStore{
		skills: map[string]*plugin.Skill{
			"test-skill": {
				Name:     "test-skill",
				Content:  "Test content",
				Enable:   true,
				Location: "/tmp/skills/test-skill",
			},
		},
	}

	prt := &mockPrinter{}
	toolStore := newTestToolStore(t)

	state := &plugin.State{
		SkillStore: skillStore,
		Printer:    prt,
		ToolStore:  toolStore,
	}

	p := &Plugin{}
	err := p.Init(state, &mockHub{})
	require.NoError(t, err)

	// Verify tool was registered in the real store
	tool, err := toolStore.GetTool("skill")
	require.NoError(t, err, "skill tool should be registered")
	assert.Equal(t, "skill", tool.Name)

	// Verify plugin state
	assert.Equal(t, state, p.state)
	assert.NotNil(t, p.tool)
}

func TestPlugin_Init_MultipleCalls(t *testing.T) {
	t.Parallel()

	skillStore := &mockSkillStore{
		skills: map[string]*plugin.Skill{},
	}

	prt := &mockPrinter{}
	toolStore := newTestToolStore(t)

	state := &plugin.State{
		SkillStore: skillStore,
		Printer:    prt,
		ToolStore:  toolStore,
	}

	p := &Plugin{}

	// Call Init multiple times - should not panic
	err := p.Init(state, &mockHub{})
	require.NoError(t, err)

	err = p.Init(state, &mockHub{})
	require.NoError(t, err)

	// Tool should still be registered
	tool, err := toolStore.GetTool("skill")
	require.NoError(t, err)
	assert.Equal(t, "skill", tool.Name)
}

func TestPlugin_Init_ToolDescription(t *testing.T) {
	t.Parallel()

	skillStore := &mockSkillStore{
		skills: map[string]*plugin.Skill{},
	}

	prt := &mockPrinter{}
	toolStore := newTestToolStore(t)

	state := &plugin.State{
		SkillStore: skillStore,
		Printer:    prt,
		ToolStore:  toolStore,
	}

	p := &Plugin{}
	err := p.Init(state, &mockHub{})
	require.NoError(t, err)

	tool, err := toolStore.GetTool("skill")
	require.NoError(t, err)

	def := tool.Definition()
	assert.Contains(t, def.Function.Description, "skill")
}
