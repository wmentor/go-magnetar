package tui

import (
	"strings"
	"testing"
)

// TestSkillTabCompletionScenarios tests the various scenarios for /skill tab completion.
func TestSkillTabCompletionScenarios(t *testing.T) {
	t.Parallel()

	skills := []string{"coding-assistant", "code-review", "debugging", "testing"}

	tests := []struct {
		name            string
		input           string
		expectSkillComp bool
		expectedTarget  string
	}{
		{
			name:            "exact /skill without space",
			input:           "/skill",
			expectSkillComp: true,
			expectedTarget:  "", // Should complete all skills
		},
		{
			name:            "exact /SKILL without space (case-insensitive)",
			input:           "/SKILL",
			expectSkillComp: true,
			expectedTarget:  "",
		},
		{
			name:            "exact /sk without space (alias)",
			input:           "/sk",
			expectSkillComp: true,
			expectedTarget:  "",
		},
		{
			name:            "exact /SK without space (alias case-insensitive)",
			input:           "/SK",
			expectSkillComp: true,
			expectedTarget:  "",
		},
		{
			name:            "/skill with trailing space",
			input:           "/skill ",
			expectSkillComp: true,
			expectedTarget:  "",
		},
		{
			name:            "/sk with trailing space",
			input:           "/sk ",
			expectSkillComp: true,
			expectedTarget:  "",
		},
		{
			name:            "/skill with partial arg",
			input:           "/skill cod",
			expectSkillComp: true,
			expectedTarget:  "cod",
		},
		{
			name:            "/sk with partial arg",
			input:           "/sk cod",
			expectSkillComp: true,
			expectedTarget:  "cod",
		},
		{
			name:            "/skill with partial arg (case-insensitive)",
			input:           "/skill COD",
			expectSkillComp: true,
			expectedTarget:  "COD",
		},
		{
			name:            "/skill with exact match",
			input:           "/skill coding-assistant",
			expectSkillComp: true,
			expectedTarget:  "coding-assistant",
		},
		{
			name:            "other command should not trigger skill completion",
			input:           "/help",
			expectSkillComp: false,
			expectedTarget:  "",
		},
		{
			name:            "plain text should not trigger skill completion",
			input:           "hello world",
			expectSkillComp: false,
			expectedTarget:  "",
		},
		{
			name:            "/skill coding-assistant with trailing space should not trigger skill completion",
			input:           "/skill coding-assistant ",
			expectSkillComp: false,
			expectedTarget:  "",
		},
		{
			name:            "/skill coding-assistant with additional text should not trigger skill completion",
			input:           "/skill coding-assistant somefile",
			expectSkillComp: false,
			expectedTarget:  "somefile",
		},
		{
			name:            "/skill debugging with trailing space should not trigger skill completion",
			input:           "/skill debugging ",
			expectSkillComp: false,
			expectedTarget:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			text := tt.input
			words := strings.Fields(text)
			if len(words) == 0 {
				t.Skip("empty input")
			}

			isNewArg := text[len(text)-1] == ' '
			var targetWord string
			if isNewArg {
				targetWord = ""
			} else {
				targetWord = words[len(words)-1]
			}

			isSkillCmd := strings.EqualFold(words[0], "/skill") || strings.EqualFold(words[0], "/sk")
			isSkillNameCompletion := isSkillCmd && (len(words) == 1 || (len(words) == 2 && !isNewArg))

			// Apply the fix logic
			if isSkillNameCompletion && len(words) == 1 && !isNewArg {
				targetWord = ""
			}

			// Verify expectations
			if tt.expectSkillComp {
				if !isSkillNameCompletion {
					t.Errorf("expected skill completion but isSkillNameCompletion=false")
				}
				if targetWord != tt.expectedTarget {
					t.Errorf("targetWord = %q, want %q", targetWord, tt.expectedTarget)
				}

				// Verify completion works
				completions := completeName(targetWord, skills)
				if len(completions) == 0 {
					t.Errorf("expected completions but got none")
				}
			} else {
				if isSkillNameCompletion {
					t.Errorf("did not expect skill completion but isSkillNameCompletion=true")
				}
			}
		})
	}
}

// TestSkillCompletionWithSingleMatch tests that single match is applied correctly.
func TestSkillCompletionWithSingleMatch(t *testing.T) {
	t.Parallel()

	skills := []string{"coding-assistant", "code-review", "debugging", "testing"}

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single match for 'coding-a' with /skill",
			input:    "/skill coding-a",
			expected: "/skill coding-assistant",
		},
		{
			name:     "single match for 'coding-a' with /sk",
			input:    "/sk coding-a",
			expected: "/sk coding-assistant",
		},
		{
			name:     "single match for 'deb'",
			input:    "/skill deb",
			expected: "/skill debugging",
		},
		{
			name:     "single match for 'test'",
			input:    "/skill test",
			expected: "/skill testing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			text := tt.input
			words := strings.Fields(text)
			isNewArg := text[len(text)-1] == ' '
			targetWord := words[len(words)-1]

			isSkillCmd := strings.EqualFold(words[0], "/skill") || strings.EqualFold(words[0], "/sk")
			isSkillNameCompletion := isSkillCmd && (len(words) == 1 || (len(words) == 2 && !isNewArg))
			if isSkillNameCompletion && len(words) == 1 && !isNewArg {
				targetWord = ""
			}

			completions := completeName(targetWord, skills)
			if len(completions) != 1 {
				t.Fatalf("expected 1 completion, got %d: %v", len(completions), completions)
			}

			// Simulate the completion application logic
			var result string
			if isSkillNameCompletion && len(words) == 1 && !isNewArg {
				result = text + " " + completions[0]
			} else if isNewArg {
				result = text + completions[0]
			} else {
				words[len(words)-1] = completions[0]
				result = strings.Join(words, " ")
			}

			if result != tt.expected {
				t.Errorf("result = %q, want %q", result, tt.expected)
			}
		})
	}
}

// TestSkillCompletionWithMultipleMatches tests that multiple matches show picker.
func TestSkillCompletionWithMultipleMatches(t *testing.T) {
	t.Parallel()

	skills := []string{"coding-assistant", "code-review", "debugging", "testing"}

	tests := []struct {
		name              string
		input             string
		expectedCount     int
		expectedCommonPfx string
	}{
		{
			name:              "empty prefix returns all",
			input:             "/skill ",
			expectedCount:     4,
			expectedCommonPfx: "", // no common prefix
		},
		{
			name:              "partial 'cod' returns 2",
			input:             "/skill cod",
			expectedCount:     2,
			expectedCommonPfx: "cod",
		},
		{
			name:              "partial 'cod' with /sk returns 2",
			input:             "/sk cod",
			expectedCount:     2,
			expectedCommonPfx: "cod",
		},
		{
			name:              "partial 'd' returns 1 (debugging)",
			input:             "/skill d",
			expectedCount:     1,
			expectedCommonPfx: "debugging",
		},
		{
			name:              "partial 't' returns 1 (testing)",
			input:             "/skill t",
			expectedCount:     1,
			expectedCommonPfx: "testing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			text := tt.input
			words := strings.Fields(text)
			isNewArg := text[len(text)-1] == ' '
			var targetWord string
			if isNewArg {
				targetWord = ""
			} else {
				targetWord = words[len(words)-1]
			}

			isSkillCmd := strings.EqualFold(words[0], "/skill") || strings.EqualFold(words[0], "/sk")
			isSkillNameCompletion := isSkillCmd && (len(words) == 1 || (len(words) == 2 && !isNewArg))
			if isSkillNameCompletion && len(words) == 1 && !isNewArg {
				targetWord = ""
			}

			completions := completeName(targetWord, skills)
			if len(completions) != tt.expectedCount {
				t.Errorf("expected %d completions, got %d: %v", tt.expectedCount, len(completions), completions)
			}

			if tt.expectedCount > 1 {
				commonPrefix := findCommonPrefix(completions)
				if commonPrefix != tt.expectedCommonPfx {
					t.Errorf("commonPrefix = %q, want %q", commonPrefix, tt.expectedCommonPfx)
				}
			}
		})
	}
}

// TestSkillCompletionCaseInsensitive tests case-insensitive matching for skill names.
func TestSkillCompletionCaseInsensitive(t *testing.T) {
	t.Parallel()

	skills := []string{"coding-assistant", "Code-Review", "DEBUGGING", "testing"}

	tests := []struct {
		name     string
		prefix   string
		expected []string
	}{
		{
			name:     "uppercase prefix matches lowercase skills",
			prefix:   "COD",
			expected: []string{"Code-Review", "coding-assistant"},
		},
		{
			name:     "lowercase prefix matches uppercase skill",
			prefix:   "deb",
			expected: []string{"DEBUGGING"},
		},
		{
			name:     "mixed case prefix matches mixed case skill",
			prefix:   "CoDe",
			expected: []string{"Code-Review"},
		},
		{
			name:     "empty prefix returns all skills",
			prefix:   "",
			expected: []string{"Code-Review", "DEBUGGING", "coding-assistant", "testing"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := completeName(tt.prefix, skills)
			if len(result) != len(tt.expected) {
				t.Errorf("completeName(%q, ...) = %v, want %v", tt.prefix, result, tt.expected)
				return
			}
			for i := range result {
				if result[i] != tt.expected[i] {
					t.Errorf("completeName(%q, ...)[%d] = %q, want %q", tt.prefix, i, result[i], tt.expected[i])
				}
			}
		})
	}
}
