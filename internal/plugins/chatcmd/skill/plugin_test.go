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

	cmd := hub.RegisteredCommands[0]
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

// TestExecute tests the Execute function of the skill command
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
					skills: []*plugin.Skill{
						{
							Name:        "coding",
							Description: "Programming assistant",
							Content:     "You are a coding expert...",
							Enable:      true,
						},
					},
				}
			},
			args:              "",
			wantErr:           false,
			wantStdout:        "Available skills:\n  * `coding` - Programming assistant\n",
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

			// Create plugin and register command
			p := &Plugin{}
			hub := &mockHub{}
			err := p.Init(state, hub)
			assert.NoError(t, err)

			// Get the registered command
			commands := hub.RegisteredCommands
			assert.Len(t, commands, 1)
			skillCommand := commands[0]

			input := &plugin.ChatCommandInput{
				Args: tt.args,
			}

			ctx := context.Background()
			response, err := skillCommand.Execute(ctx, input)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if response != nil {
					assert.Equal(t, tt.wantStdout, response.Stdout)
					assert.Len(t, response.Messages, tt.wantMessagesCount)

					if tt.wantMessagesCount > 0 {
						// Verify message structure
						assert.Equal(t, "user", response.Messages[0].Role)
						assert.Equal(t, tt.wantUserContent, response.Messages[0].Content)

						assert.Equal(t, "assistant", response.Messages[1].Role)
						assert.Len(t, response.Messages[1].ToolCalls, 1)
						assert.Equal(t, tt.wantToolCallName, response.Messages[1].ToolCalls[0].Function.Name)
						assert.Contains(t, response.Messages[1].ToolCalls[0].Function.Arguments, tt.wantToolCallSkill)

						assert.Equal(t, "tool", response.Messages[2].Role)
						assert.Equal(t, tt.wantToolCallName, response.Messages[2].Name)
						assert.Contains(t, response.Messages[2].Content, "Skill name:")
						assert.Contains(t, response.Messages[2].Content, "Skill content:")
					}
				}
			}
		})
	}
}
