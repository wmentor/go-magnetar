package skillplugin

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/response"
)

type mockSkillStore struct {
	skills  []*plugin.Skill
	listCtx context.Context
}

func (m *mockSkillStore) List(ctx context.Context) ([]*plugin.Skill, error) {
	m.listCtx = ctx
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.skills, nil
}

func (m *mockSkillStore) Get(ctx context.Context, skillName string) (*plugin.Skill, error) {
	for _, s := range m.skills {
		if s.Name == skillName {
			return s.Clone(), nil
		}
	}
	return nil, errors.New("skill not found")
}

func TestListSkills(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		skills   []*plugin.Skill
		expected string
	}{
		{
			name:   "no skills",
			skills: []*plugin.Skill{},
			expected: `Available skills:
`,
		},
		{
			name: "one enabled skill",
			skills: []*plugin.Skill{
				{
					Name:        "coding",
					Description: "Programming assistant",
					Content:     "You are a coding expert...",
					Enable:      true,
				},
			},
			expected: "Available skills:\n  * `coding` - Programming assistant\n",
		},
		{
			name: "mix of enabled and disabled skills",
			skills: []*plugin.Skill{
				{
					Name:        "coding",
					Description: "Programming assistant",
					Content:     "You are a coding expert...",
					Enable:      true,
				},
				{
					Name:        "disabled-skill",
					Description: "This is disabled",
					Content:     "Disabled content",
					Enable:      false,
				},
				{
					Name:        "writing",
					Description: "Writing assistant",
					Content:     "You are a writing expert...",
					Enable:      true,
				},
			},
			expected: "Available skills:\n  * `coding` - Programming assistant\n  * `writing` - Writing assistant\n",
		},
		{
			name: "skill without description",
			skills: []*plugin.Skill{
				{
					Name:        "coding",
					Description: "",
					Content:     "You are a coding expert...",
					Enable:      true,
				},
			},
			expected: "Available skills:\n  * `coding`\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Helper()
			store := &mockSkillStore{skills: tc.skills}
			answer := listSkills(context.Background(), store)
			assert.Equal(t, tc.expected, answer)
		})
	}
}

func TestListSkillsPropagatesContext(t *testing.T) {
	t.Parallel()

	type ctxKey struct{}
	reqCtx := context.WithValue(context.Background(), ctxKey{}, "trace-123")

	store := &mockSkillStore{}
	state := &plugin.State{
		SkillStore:    store,
		ResponseStore: response.New(plugin.DefaultResponseStoreSize),
	}
	p := &Plugin{}
	hub := &mockHub{}
	assert.NoError(t, p.Init(state, hub))

	// /skill command is always first
	cmd := hub.RegisteredCommands[0]
	assert.Equal(t, "skill", cmd.Name)

	_, err := cmd.Execute(reqCtx, &plugin.ChatCommandInput{Args: ""})
	assert.NoError(t, err)
	assert.Equal(t, "trace-123", store.listCtx.Value(ctxKey{}))

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	resp, err := cmd.Execute(canceledCtx, &plugin.ChatCommandInput{Args: ""})
	assert.NoError(t, err)
	assert.Contains(t, resp.Stdout, context.Canceled.Error())
}

// mockHub implements Hub interface for testing
type mockHub struct {
	RegisteredCommands []plugin.ChatCommand
}

func (m *mockHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	m.RegisteredCommands = append(m.RegisteredCommands, cmd)
}

func (m *mockHub) RegisterPreprocessor(fn plugin.PreprocessorFunc) {
	// no-op
}

func (m *mockHub) Go(f func(ctx context.Context)) {
	// no-op
}

func (m *mockHub) Stop() {
	// no-op
}

// findCommand finds a registered command by name.
func findCommand(hub *mockHub, name string) *plugin.ChatCommand {
	for i := range hub.RegisteredCommands {
		if hub.RegisteredCommands[i].Name == name {
			return &hub.RegisteredCommands[i]
		}
	}
	return nil
}

// TestExecute tests the Execute function of the /skill command
func TestExecute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		setupStore        func() plugin.SkillStore
		args              string
		wantErr           bool
		wantStdout        string
		wantMessagesCount int
		wantUserContent   string
		wantToolCallName  string
		wantToolCallSkill string
	}{
		{
			name: "no args - list skills",
			setupStore: func() plugin.SkillStore {
				return &mockSkillStore{
					skills: []*plugin.Skill{},
				}
			},
			args:              "",
			wantErr:           false,
			wantStdout:        "Available skills:\n",
			wantMessagesCount: 0,
		},
		{
			name: "enabled skill with content",
			setupStore: func() plugin.SkillStore {
				return &mockSkillStore{
					skills: []*plugin.Skill{
						{
							Name:    "coding",
							Content: "You are a coding expert...",
							Enable:  true,
						},
					},
				}
			},
			args:              "coding",
			wantErr:           false,
			wantStdout:        "Loaded skill: coding\n\n",
			wantMessagesCount: 3,
			wantUserContent:   "Use instructions from skill: coding",
			wantToolCallName:  "skill",
			wantToolCallSkill: "coding",
		},
		{
			name: "enabled skill with optional text",
			setupStore: func() plugin.SkillStore {
				return &mockSkillStore{
					skills: []*plugin.Skill{
						{
							Name:    "coding",
							Content: "You are a coding expert...",
							Enable:  true,
						},
					},
				}
			},
			args:              "coding Write a haiku about Go",
			wantErr:           false,
			wantStdout:        "Loaded skill: coding\n\n",
			wantMessagesCount: 3,
			wantUserContent:   "Write a haiku about Go",
			wantToolCallName:  "skill",
			wantToolCallSkill: "coding",
		},
		{
			name: "disabled skill",
			setupStore: func() plugin.SkillStore {
				return &mockSkillStore{
					skills: []*plugin.Skill{
						{
							Name:    "writing",
							Content: "You are a writing expert...",
							Enable:  false,
						},
					},
				}
			},
			args:              "writing",
			wantErr:           true,
			wantStdout:        "",
			wantMessagesCount: 0,
		},
		{
			name: "non-existent skill",
			setupStore: func() plugin.SkillStore {
				return &mockSkillStore{
					skills: []*plugin.Skill{},
				}
			},
			args:              "nonexistent",
			wantErr:           true,
			wantStdout:        "",
			wantMessagesCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := tt.setupStore()
			responseStore := response.New(plugin.DefaultResponseStoreSize)
			state := &plugin.State{
				SkillStore:    store,
				ResponseStore: responseStore,
			}

			// Create plugin and register commands
			p := &Plugin{}
			hub := &mockHub{}
			err := p.Init(state, hub)
			assert.NoError(t, err)

			// Find the /skill command
			skillCommand := findCommand(hub, "skill")
			assert.NotNil(t, skillCommand)

			input := &plugin.ChatCommandInput{
				Args: tt.args,
			}

			ctx := context.Background()
			resp, err := skillCommand.Execute(ctx, input)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if resp != nil {
					assert.Equal(t, tt.wantStdout, resp.Stdout)
					assert.Len(t, resp.Messages, tt.wantMessagesCount)

					if tt.wantMessagesCount > 0 {
						// Verify message structure
						assert.Equal(t, "user", resp.Messages[0].Role)
						assert.Equal(t, tt.wantUserContent, resp.Messages[0].Content)

						assert.Equal(t, "assistant", resp.Messages[1].Role)
						assert.Len(t, resp.Messages[1].ToolCalls, 1)
						assert.Equal(t, tt.wantToolCallName, resp.Messages[1].ToolCalls[0].Function.Name)
						assert.Contains(t, resp.Messages[1].ToolCalls[0].Function.Arguments, tt.wantToolCallSkill)

						assert.Equal(t, "tool", resp.Messages[2].Role)
						assert.Equal(t, tt.wantToolCallName, resp.Messages[2].Name)
						assert.Contains(t, resp.Messages[2].Content, "Skill name:")
						assert.Contains(t, resp.Messages[2].Content, "Skill content:")
					}
				}
			}
		})
	}
}

// TestIndividualSkillCommands tests that individual skill commands are registered
// for each enabled skill and that disabled skills are filtered out.
func TestIndividualSkillCommands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		skills           []*plugin.Skill
		wantCommandNames []string
		wantCommandCount int
	}{
		{
			name:             "no skills - only /skill command",
			skills:           []*plugin.Skill{},
			wantCommandNames: []string{"skill"},
			wantCommandCount: 1,
		},
		{
			name: "one enabled skill",
			skills: []*plugin.Skill{
				{
					Name:        "coding",
					Description: "Programming assistant",
					Content:     "You are a coding expert...",
					Enable:      true,
				},
			},
			wantCommandNames: []string{"skill", "coding"},
			wantCommandCount: 2,
		},
		{
			name: "disabled skill not registered",
			skills: []*plugin.Skill{
				{
					Name:        "coding",
					Description: "Programming assistant",
					Content:     "You are a coding expert...",
					Enable:      true,
				},
				{
					Name:        "disabled-skill",
					Description: "This is disabled",
					Content:     "Disabled content",
					Enable:      false,
				},
			},
			wantCommandNames: []string{"skill", "coding"},
			wantCommandCount: 2,
		},
		{
			name: "multiple enabled skills",
			skills: []*plugin.Skill{
				{
					Name:        "coding",
					Description: "Programming assistant",
					Content:     "You are a coding expert...",
					Enable:      true,
				},
				{
					Name:        "writing",
					Description: "Writing assistant",
					Content:     "You are a writing expert...",
					Enable:      true,
				},
				{
					Name:        "review",
					Description: "Code review assistant",
					Content:     "You are a code reviewer...",
					Enable:      true,
				},
			},
			wantCommandNames: []string{"skill", "coding", "writing", "review"},
			wantCommandCount: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &mockSkillStore{skills: tt.skills}
			state := &plugin.State{
				SkillStore:    store,
				ResponseStore: response.New(plugin.DefaultResponseStoreSize),
			}

			p := &Plugin{}
			hub := &mockHub{}
			err := p.Init(state, hub)
			assert.NoError(t, err)

			assert.Len(t, hub.RegisteredCommands, tt.wantCommandCount)

			for _, wantName := range tt.wantCommandNames {
				cmd := findCommand(hub, wantName)
				assert.NotNil(t, cmd, "expected command %q to be registered", wantName)
			}
		})
	}
}

// TestIndividualSkillCommandExecution tests that individual skill commands
// correctly execute the skill when invoked.
func TestIndividualSkillCommandExecution(t *testing.T) {
	t.Parallel()

	store := &mockSkillStore{
		skills: []*plugin.Skill{
			{
				Name:        "coding",
				Description: "Programming assistant",
				Content:     "You are a coding expert...",
				Enable:      true,
			},
			{
				Name:        "disabled-skill",
				Description: "This is disabled",
				Content:     "Disabled content",
				Enable:      false,
			},
		},
	}

	state := &plugin.State{
		SkillStore:    store,
		ResponseStore: response.New(plugin.DefaultResponseStoreSize),
	}

	p := &Plugin{}
	hub := &mockHub{}
	err := p.Init(state, hub)
	assert.NoError(t, err)

	// Verify /coding command exists and works
	codingCmd := findCommand(hub, "coding")
	assert.NotNil(t, codingCmd)

	// Execute /coding with a message
	resp, err := codingCmd.Execute(context.Background(), &plugin.ChatCommandInput{
		Args: "Write a haiku about Go",
	})
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "Loaded skill: coding\n\n", resp.Stdout)
	assert.Len(t, resp.Messages, 3)
	assert.Equal(t, "Write a haiku about Go", resp.Messages[0].Content)

	// Verify /coding with no message uses default instruction
	resp, err = codingCmd.Execute(context.Background(), &plugin.ChatCommandInput{
		Args: "",
	})
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "Loaded skill: coding\n\n", resp.Stdout)
	assert.Equal(t, "Use instructions from skill: coding", resp.Messages[0].Content)

	// Verify disabled skill command was NOT registered
	disabledCmd := findCommand(hub, "disabled-skill")
	assert.Nil(t, disabledCmd)
}

// TestIndividualSkillCommandHelp tests that individual skill commands have proper help text.
func TestIndividualSkillCommandHelp(t *testing.T) {
	t.Parallel()

	store := &mockSkillStore{
		skills: []*plugin.Skill{
			{
				Name:        "coding",
				Description: "Programming assistant",
				Content:     "You are a coding expert...",
				Enable:      true,
			},
			{
				Name:        "review",
				Description: "",
				Content:     "Review code...",
				Enable:      true,
			},
		},
	}

	state := &plugin.State{
		SkillStore:    store,
		ResponseStore: response.New(plugin.DefaultResponseStoreSize),
	}

	p := &Plugin{}
	hub := &mockHub{}
	err := p.Init(state, hub)
	assert.NoError(t, err)

	codingCmd := findCommand(hub, "coding")
	assert.NotNil(t, codingCmd)
	assert.Equal(t, "Run skill `coding` (Programming assistant)", codingCmd.Help)

	reviewCmd := findCommand(hub, "review")
	assert.NotNil(t, reviewCmd)
	assert.Equal(t, "Run skill `review` ()", reviewCmd.Help)
}

// TestShortDescription tests the shortDescription helper function.
func TestShortDescription(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "short description unchanged",
			input: "Short desc",
			want:  "Short desc",
		},
		{
			name:  "exactly 61 runes unchanged",
			input: "1234567890123456789012345678901234567890123456789012345678901",
			want:  "1234567890123456789012345678901234567890123456789012345678901",
		},
		{
			name:  "long description truncated",
			input: "This is a very long description that should be truncated because it exceeds the maximum allowed length for display",
			want:  "This is a very long description that...",
		},
		{
			name:  "empty description",
			input: "",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := shortDescription(tt.input)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestNilSkillStore tests that Init handles nil SkillStore gracefully.
func TestNilSkillStore(t *testing.T) {
	t.Parallel()

	state := &plugin.State{
		SkillStore:    nil,
		ResponseStore: response.New(plugin.DefaultResponseStoreSize),
	}

	p := &Plugin{}
	hub := &mockHub{}
	err := p.Init(state, hub)
	assert.NoError(t, err)

	// Only /skill command should be registered
	assert.Len(t, hub.RegisteredCommands, 1)
	assert.Equal(t, "skill", hub.RegisteredCommands[0].Name)
}
