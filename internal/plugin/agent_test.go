package plugin

import (
	"slices"
	"testing"
)

func TestAgent_Copy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		agent *Agent
	}{
		{
			name:  "nil agent",
			agent: nil,
		},
		{
			name: "agent with empty fields",
			agent: &Agent{
				Name:           "",
				Description:    "",
				Prompt:         "",
				AvailableTools: nil,
				Disable:        false,
			},
		},
		{
			name: "agent with all fields set",
			agent: &Agent{
				Name:           "test-agent",
				Description:    "Test agent description",
				Prompt:         "You are a helpful assistant.",
				AvailableTools: []string{"web_search", "file_read", "cve"},
				Disable:        false,
			},
		},
		{
			name: "agent with empty slices",
			agent: &Agent{
				Name:           "test-agent",
				Description:    "Test agent description",
				Prompt:         "You are a helpful assistant.",
				AvailableTools: []string{},
				Disable:        false,
			},
		},
		{
			name: "agent with Disable flag true",
			agent: &Agent{
				Name:           "disabled-agent",
				Description:    "Disabled agent",
				Prompt:         "You are disabled.",
				AvailableTools: []string{},
				Disable:        true,
			},
		},
		{
			name: "agent with HideCommand flag true",
			agent: &Agent{
				Name:           "hidden-agent",
				Description:    "Hidden agent",
				Prompt:         "You are hidden.",
				AvailableTools: []string{},
				HideCommand:    true,
			},
		},
		{
			name: "agent with temperature",
			agent: &Agent{
				Name:        "warm-agent",
				Temperature: new(0.7),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			result := tt.agent.Copy()

			if tt.agent == nil {
				if result != nil {
					t.Errorf("Copy() = %v, want nil", result)
				}
				return
			}

			if result == nil {
				t.Fatal("Copy() returned nil, expected non-nil")
			}

			// Check that result is a different pointer
			if result == tt.agent {
				t.Errorf("Copy() returned same pointer, expected deep copy")
			}

			// Check all fields
			if result.Name != tt.agent.Name {
				t.Errorf("Copy().Name = %v, want %v", result.Name, tt.agent.Name)
			}
			if result.Description != tt.agent.Description {
				t.Errorf("Copy().Description = %v, want %v", result.Description, tt.agent.Description)
			}
			if result.Prompt != tt.agent.Prompt {
				t.Errorf("Copy().Prompt = %v, want %v", result.Prompt, tt.agent.Prompt)
			}
			if result.Disable != tt.agent.Disable {
				t.Errorf("Copy().Disable = %v, want %v", result.Disable, tt.agent.Disable)
			}

			// Verify Temperature is deep copied; nil must stay nil
			if tt.agent.Temperature == nil {
				if result.Temperature != nil {
					t.Errorf("Copy().Temperature = %v, want nil", *result.Temperature)
				}
			} else {
				if result.Temperature == nil {
					t.Fatal("Copy().Temperature = nil, want non-nil")
				}

				want := *tt.agent.Temperature
				if *result.Temperature != want {
					t.Errorf("Copy().Temperature = %v, want %v", *result.Temperature, want)
				}

				*result.Temperature++
				if *tt.agent.Temperature != want {
					t.Errorf("original Temperature = %v after mutating copy, want %v", *tt.agent.Temperature, want)
				}
			}

			// Check slices are deeply copied
			if !slices.Equal(result.AvailableTools, tt.agent.AvailableTools) {
				t.Errorf("Copy().AvailableTools = %v, want %v", result.AvailableTools, tt.agent.AvailableTools)
			}

			// Verify it's a deep copy by modifying the copy and checking original is unchanged
			result.AvailableTools = append(result.AvailableTools, "new_tool")

			if len(result.AvailableTools) == len(tt.agent.AvailableTools) {
				t.Errorf("Original AvailableTools was modified, expected deep copy")
			}
		})
	}
}
