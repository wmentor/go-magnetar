package agent

import (
	"strings"
	"testing"
)

func TestStore_New(t *testing.T) {
	t.Parallel()

	// Use existing testdata directories
	agents1Dir := "testdata/agents1"
	agents2Dir := "testdata/agents2"

	// Test with both directories
	store := NewStore(agents1Dir, agents2Dir)

	agents := store.List()

	if len(agents) != 4 {
		t.Errorf("expected 3 agents, got %d", len(agents))
	}

	// Check agent1
	_, err := store.Get("agent1")
	if err != nil {
		t.Fatalf("expected agent1 to exist: %v", err)
	}

	// Check agent2
	agent2, err := store.Get("agent2")
	if err != nil {
		t.Fatalf("expected agent2 to exist: %v", err)
	}
	if !agent2.Disable {
		t.Error("expected agent2.Disable to be true")
	}

	// Check agent3
	agent3, err := store.Get("agent3")
	if err != nil {
		t.Fatalf("expected agent3 to exist: %v", err)
	}
	if agent3.Description != "Third agent from dir2" {
		t.Errorf("expected description 'Third agent from dir2', got '%s'", agent3.Description)
	}
}

func TestStore_New_WithSubagents(t *testing.T) {
	t.Parallel()

	// Use existing testdata directory (agents2Dir has agent3.md with 1 subagent)
	agentsDir := "testdata/agents2"

	store := NewStore(agentsDir)
	agents := store.List()

	if len(agents) != 2 {
		t.Errorf("expected 1 agent, got %d", len(agents))
	}

	// Check agent3 has 1 subagent
	_, err := store.Get("agent3")
	if err != nil {
		t.Fatalf("expected agent3 to exist: %v", err)
	}
}

func TestStore_AddAgent_NormalizesLineEndingsAndBOM(t *testing.T) {
	t.Parallel()

	const spec = "---\nname: test-agent\ndescription: Test agent\n---\nPrompt body\n"

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:    "lf line endings",
			input:   spec,
			wantErr: false,
		},
		{
			name:    "crlf line endings",
			input:   strings.ReplaceAll(spec, "\n", "\r\n"),
			wantErr: false,
		},
		{
			name:    "lone cr line endings",
			input:   strings.ReplaceAll(spec, "\n", "\r"),
			wantErr: false,
		},
		{
			name:    "utf-8 bom prefix",
			input:   "\xef\xbb\xbf" + spec,
			wantErr: false,
		},
		{
			name:    "utf-8 bom with crlf",
			input:   "\xef\xbb\xbf" + strings.ReplaceAll(spec, "\n", "\r\n"),
			wantErr: false,
		},
		{
			name:    "missing frontmatter",
			input:   "no frontmatter here\n",
			wantErr: true,
		},
		{
			name:    "leading garbage before frontmatter",
			input:   "garbage\n---\nname: test-agent\n---\nPrompt body\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			store := NewStore()

			err := store.AddAgent(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			agent, err := store.Get("test-agent")
			if err != nil {
				t.Fatalf("expected agent to exist: %v", err)
			}
			if agent.Description != "Test agent" {
				t.Errorf("expected description 'Test agent', got '%s'", agent.Description)
			}
			if !strings.Contains(agent.Prompt, "Prompt body") {
				t.Errorf("expected prompt to contain 'Prompt body', got '%s'", agent.Prompt)
			}
		})
	}
}

func TestStore_List_SkipsNilAgents(t *testing.T) {
	t.Parallel()

	store := NewStore()
	store.agents["nil-agent"] = nil

	agents := store.List()
	for _, a := range agents {
		if a == nil {
			t.Fatal("expected List() to skip nil agents")
		}
		if a.Name == "nil-agent" {
			t.Fatal("expected nil-agent to be omitted from List()")
		}
	}
}

func TestStore_AddAgent_HideCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		spec     string
		wantHide bool
		wantErr  bool
	}{
		{
			name:     "hide.command true",
			spec:     "---\nname: hidden-agent\ndescription: Hidden agent\nhide:\n  command: true\n---\nPrompt body\n",
			wantHide: true,
			wantErr:  false,
		},
		{
			name:     "hide.command false",
			spec:     "---\nname: visible-agent\ndescription: Visible agent\nhide:\n  command: false\n---\nPrompt body\n",
			wantHide: false,
			wantErr:  false,
		},
		{
			name:     "hide section without command",
			spec:     "---\nname: partial-agent\ndescription: Partial agent\nhide:\n---\nPrompt body\n",
			wantHide: false,
			wantErr:  false,
		},
		{
			name:     "no hide section",
			spec:     "---\nname: normal-agent\ndescription: Normal agent\n---\nPrompt body\n",
			wantHide: false,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			store := NewStore()

			err := store.AddAgent(tt.spec)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Extract agent name from spec
			lines := strings.Split(tt.spec, "\n")
			var agentName string
			for _, line := range lines {
				if after, ok := strings.CutPrefix(line, "name:"); ok {
					agentName = strings.TrimSpace(after)
					break
				}
			}

			agent, err := store.Get(agentName)
			if err != nil {
				t.Fatalf("expected agent to exist: %v", err)
			}

			if agent.HideCommand != tt.wantHide {
				t.Errorf("HideCommand = %v, want %v", agent.HideCommand, tt.wantHide)
			}
		})
	}
}

func TestStore_AddAgent_HideTool(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		spec     string
		wantHide bool
		wantErr  bool
	}{
		{
			name:     "hide.tool true",
			spec:     "---\nname: hidden-tool-agent\ndescription: Hidden tool agent\nhide:\n  tool: true\n---\nPrompt body\n",
			wantHide: true,
			wantErr:  false,
		},
		{
			name:     "hide.tool false",
			spec:     "---\nname: visible-tool-agent\ndescription: Visible tool agent\nhide:\n  tool: false\n---\nPrompt body\n",
			wantHide: false,
			wantErr:  false,
		},
		{
			name:     "hide section without tool",
			spec:     "---\nname: partial-tool-agent\ndescription: Partial tool agent\nhide:\n---\nPrompt body\n",
			wantHide: false,
			wantErr:  false,
		},
		{
			name:     "no hide section",
			spec:     "---\nname: normal-tool-agent\ndescription: Normal tool agent\n---\nPrompt body\n",
			wantHide: false,
			wantErr:  false,
		},
		{
			name:     "both hide.command and hide.tool true",
			spec:     "---\nname: both-hidden-agent\ndescription: Both hidden agent\nhide:\n  command: true\n  tool: true\n---\nPrompt body\n",
			wantHide: true,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			store := NewStore()

			err := store.AddAgent(tt.spec)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Extract agent name from spec
			lines := strings.Split(tt.spec, "\n")
			var agentName string
			for _, line := range lines {
				if after, ok := strings.CutPrefix(line, "name:"); ok {
					agentName = strings.TrimSpace(after)
					break
				}
			}

			agent, err := store.Get(agentName)
			if err != nil {
				t.Fatalf("expected agent to exist: %v", err)
			}

			if agent.HideTool != tt.wantHide {
				t.Errorf("HideTool = %v, want %v", agent.HideTool, tt.wantHide)
			}
		})
	}
}
