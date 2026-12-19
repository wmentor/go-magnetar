package agentplugin

import (
	"context"
	"testing"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func TestSplitArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		n     int
		want  []string
	}{
		{
			name:  "single word",
			input: "hello",
			n:     2,
			want:  []string{"hello"}, // Single element when no space found
		},
		{
			name:  "two words",
			input: "hello world",
			n:     2,
			want:  []string{"hello", "world"},
		},
		{
			name:  "three words with n=2",
			input: "hello world foo",
			n:     2,
			want:  []string{"hello", "world foo"},
		},
		{
			name:  "empty string",
			input: "",
			n:     2,
			want:  []string{""},
		},
		{
			name:  "multiple spaces",
			input: "hello   world",
			n:     2,
			want:  []string{"hello", "  world"},
		},
		{
			name:  "n=3 with 3 words",
			input: "one two three",
			n:     3,
			want:  []string{"one", "two", "three"},
		},
		{
			name:  "n=3 with 4 words",
			input: "one two three four",
			n:     3,
			want:  []string{"one", "two", "three four"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := splitArgs(tt.input, tt.n)
			if len(result) != len(tt.want) {
				t.Errorf("splitArgs() = %v, want %v", result, tt.want)
				return
			}
			for i := range result {
				if result[i] != tt.want[i] {
					t.Errorf("splitArgs()[%d] = %q, want %q", i, result[i], tt.want[i])
				}
			}
		})
	}
}

func TestAgentPlugin_Init(t *testing.T) {
	t.Parallel()

	p := &Plugin{}
	hub := &mockHub{}

	err := p.Init(&plugin.State{}, hub)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if len(hub.commands) != 2 {
		t.Errorf("expected 2 commands registered, got %d", len(hub.commands))
	}

	if hub.commands[0].Name != "agent" {
		t.Errorf("expected first command name 'agent', got '%s'", hub.commands[0].Name)
	}

	if hub.commands[1].Name != "continue" {
		t.Errorf("expected second command name 'continue', got '%s'", hub.commands[1].Name)
	}

	if len(hub.commands[0].Aliases) != 0 {
		t.Errorf("expected no aliases for 'agent', got %v", hub.commands[0].Aliases)
	}

	if len(hub.commands[1].Aliases) != 0 {
		t.Errorf("expected no aliases for 'continue', got %v", hub.commands[1].Aliases)
	}
}

func TestAgentPlugin_Init_WithHiddenAgents(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		agents        []*plugin.Agent
		expectedCmds  int
		expectedNames []string
	}{
		{
			name: "all visible agents registered",
			agents: []*plugin.Agent{
				{Name: "research", Description: "Research assistant"},
				{Name: "coding", Description: "Coding assistant"},
			},
			expectedCmds:  4, // agent + continue + research + coding
			expectedNames: []string{"agent", "continue", "research", "coding"},
		},
		{
			name: "hidden agents not registered",
			agents: []*plugin.Agent{
				{Name: "research", Description: "Research assistant"},
				{Name: "internal", Description: "Internal agent", HideCommand: true},
				{Name: "coding", Description: "Coding assistant"},
			},
			expectedCmds:  4, // agent + continue + research + coding (internal skipped)
			expectedNames: []string{"agent", "continue", "research", "coding"},
		},
		{
			name: "disabled agents not registered",
			agents: []*plugin.Agent{
				{Name: "research", Description: "Research assistant"},
				{Name: "disabled", Description: "Disabled agent", Disable: true},
				{Name: "coding", Description: "Coding assistant"},
			},
			expectedCmds:  4, // agent + continue + research + coding (disabled skipped)
			expectedNames: []string{"agent", "continue", "research", "coding"},
		},
		{
			name: "generic agent not registered",
			agents: []*plugin.Agent{
				{Name: "generic", Description: "Generic agent"},
				{Name: "research", Description: "Research assistant"},
			},
			expectedCmds:  3, // agent + continue + research (generic skipped)
			expectedNames: []string{"agent", "continue", "research"},
		},
		{
			name: "all agents hidden",
			agents: []*plugin.Agent{
				{Name: "internal1", Description: "Internal 1", HideCommand: true},
				{Name: "internal2", Description: "Internal 2", HideCommand: true},
			},
			expectedCmds:  2, // only agent + continue
			expectedNames: []string{"agent", "continue"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			store := &listingAgentStore{agents: tt.agents}
			state := &plugin.State{AgentStore: store}
			hub := &mockHub{}
			p := &Plugin{}

			err := p.Init(state, hub)
			if err != nil {
				t.Fatalf("Init() error = %v", err)
			}

			if len(hub.commands) != tt.expectedCmds {
				t.Errorf("expected %d commands, got %d", tt.expectedCmds, len(hub.commands))
			}

			for i, expectedName := range tt.expectedNames {
				if i >= len(hub.commands) {
					t.Errorf("missing command at index %d: expected %q", i, expectedName)
					continue
				}
				if hub.commands[i].Name != expectedName {
					t.Errorf("command[%d].Name = %q, want %q", i, hub.commands[i].Name, expectedName)
				}
			}
		})
	}
}

type mockHub struct {
	commands []plugin.ChatCommand
}

func (h *mockHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	h.commands = append(h.commands, cmd)
}

func (h *mockHub) RegisterPreprocessor(fn plugin.PreprocessorFunc) {
	// no-op for testing
}

func (h *mockHub) Go(f func(ctx context.Context)) {
	// no-op for testing
}

func (h *mockHub) Stop() {
	// no-op for testing
}
