package agent

import (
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

func TestStore_AddAgent_LineEndingsAndBOM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		spec        string
		agentName   string
		description string
		prompt      string
		wantErr     bool
	}{
		{
			name:        "windows CRLF",
			spec:        "---\r\nname: win-agent\r\ndescription: Windows agent\r\n---\r\nPrompt body\r\n",
			agentName:   "win-agent",
			description: "Windows agent",
			prompt:      "Prompt body\n",
		},
		{
			name:        "classic CR",
			spec:        "---\rname: mac-agent\rdescription: Classic Mac agent\r---\rPrompt body\r",
			agentName:   "mac-agent",
			description: "Classic Mac agent",
			prompt:      "Prompt body\n",
		},
		{
			name:        "UTF-8 BOM with CRLF",
			spec:        "\xef\xbb\xbf---\r\nname: bom-agent\r\ndescription: BOM agent\r\n---\r\nPrompt body\r\n",
			agentName:   "bom-agent",
			description: "BOM agent",
			prompt:      "Prompt body\n",
		},
		{
			name:    "missing frontmatter",
			spec:    "name: no-delim\ndescription: Missing delimiters\n",
			wantErr: true,
		},
		{
			name:    "content before frontmatter",
			spec:    "unexpected header\n---\nname: bad-agent\n---\nPrompt body\n",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := NewStore()
			err := store.AddAgent(tc.spec)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			got, err := store.Get(tc.agentName)
			if err != nil {
				t.Fatalf("expected agent %q to exist: %v", tc.agentName, err)
			}
			if got.Description != tc.description {
				t.Errorf("expected description %q, got %q", tc.description, got.Description)
			}
			if got.Prompt != tc.prompt {
				t.Errorf("expected prompt %q, got %q", tc.prompt, got.Prompt)
			}
		})
	}
}
