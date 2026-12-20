package tui

import (
	"strings"
	"testing"
)

// TestProfileTabCompletionScenarios tests the various scenarios for /profile tab completion.
func TestProfileTabCompletionScenarios(t *testing.T) {
	t.Parallel()

	profiles := []string{"default", "development", "production", "staging"}

	tests := []struct {
		name              string
		input             string
		expectProfileComp bool
		expectedTarget    string
	}{
		{
			name:              "exact /profile without space",
			input:             "/profile",
			expectProfileComp: true,
			expectedTarget:    "", // Should complete all profiles
		},
		{
			name:              "exact /PROFILE without space (case-insensitive)",
			input:             "/PROFILE",
			expectProfileComp: true,
			expectedTarget:    "",
		},
		{
			name:              "/profile with trailing space",
			input:             "/profile ",
			expectProfileComp: true,
			expectedTarget:    "",
		},
		{
			name:              "/profile with partial arg",
			input:             "/profile d",
			expectProfileComp: true,
			expectedTarget:    "d",
		},
		{
			name:              "/profile with partial arg (case-insensitive)",
			input:             "/profile DE",
			expectProfileComp: true,
			expectedTarget:    "DE",
		},
		{
			name:              "/profile with exact match",
			input:             "/profile default",
			expectProfileComp: true,
			expectedTarget:    "default",
		},
		{
			name:              "other command should not trigger profile completion",
			input:             "/help",
			expectProfileComp: false,
			expectedTarget:    "",
		},
		{
			name:              "plain text should not trigger profile completion",
			input:             "hello world",
			expectProfileComp: false,
			expectedTarget:    "",
		},
		{
			name:              "/profile default with trailing space should not trigger profile completion",
			input:             "/profile default ",
			expectProfileComp: false,
			expectedTarget:    "",
		},
		{
			name:              "/profile default with additional text should not trigger profile completion",
			input:             "/profile default somefile",
			expectProfileComp: false,
			expectedTarget:    "somefile",
		},
		{
			name:              "/profile production with trailing space should not trigger profile completion",
			input:             "/profile production ",
			expectProfileComp: false,
			expectedTarget:    "",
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

			isProfileCmd := strings.EqualFold(words[0], "/profile")
			isProfileNameCompletion := isProfileCmd && (len(words) == 1 || (len(words) == 2 && !isNewArg))

			// Apply the fix logic
			if isProfileNameCompletion && len(words) == 1 && !isNewArg {
				targetWord = ""
			}

			// Verify expectations
			if tt.expectProfileComp {
				if !isProfileNameCompletion {
					t.Errorf("expected profile completion but isProfileNameCompletion=false")
				}
				if targetWord != tt.expectedTarget {
					t.Errorf("targetWord = %q, want %q", targetWord, tt.expectedTarget)
				}

				// Verify completion works
				completions := completeProfileName(targetWord, profiles)
				if len(completions) == 0 {
					t.Errorf("expected completions but got none")
				}
			} else {
				if isProfileNameCompletion {
					t.Errorf("did not expect profile completion but isProfileNameCompletion=true")
				}
			}
		})
	}
}

// TestProfileCompletionWithSingleMatch tests that single match is applied correctly.
func TestProfileCompletionWithSingleMatch(t *testing.T) {
	t.Parallel()

	profiles := []string{"default", "development", "production", "staging"}

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single match for 'def'",
			input:    "/profile def",
			expected: "/profile default",
		},
		{
			name:     "single match for 'prod'",
			input:    "/profile prod",
			expected: "/profile production",
		},
		{
			name:     "single match for 'stag'",
			input:    "/profile stag",
			expected: "/profile staging",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			text := tt.input
			words := strings.Fields(text)
			isNewArg := text[len(text)-1] == ' '
			targetWord := words[len(words)-1]

			isProfileCmd := strings.EqualFold(words[0], "/profile")
			isProfileNameCompletion := isProfileCmd && (len(words) == 1 || (len(words) == 2 && !isNewArg))
			if isProfileNameCompletion && len(words) == 1 && !isNewArg {
				targetWord = ""
			}

			completions := completeProfileName(targetWord, profiles)
			if len(completions) != 1 {
				t.Fatalf("expected 1 completion, got %d: %v", len(completions), completions)
			}

			// Simulate the completion application logic
			var result string
			if isProfileNameCompletion && len(words) == 1 && !isNewArg {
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

// TestProfileCompletionWithMultipleMatches tests that multiple matches show picker.
func TestProfileCompletionWithMultipleMatches(t *testing.T) {
	t.Parallel()

	profiles := []string{"default", "development", "production", "staging"}

	tests := []struct {
		name              string
		input             string
		expectedCount     int
		expectedCommonPfx string
	}{
		{
			name:              "empty prefix returns all",
			input:             "/profile ",
			expectedCount:     4,
			expectedCommonPfx: "", // no common prefix
		},
		{
			name:              "partial 'de' returns 2",
			input:             "/profile de",
			expectedCount:     2,
			expectedCommonPfx: "de",
		},
		{
			name:              "partial 'p' returns 1 (production)",
			input:             "/profile p",
			expectedCount:     1,
			expectedCommonPfx: "production",
		},
		{
			name:              "partial 's' returns 1 (staging)",
			input:             "/profile s",
			expectedCount:     1,
			expectedCommonPfx: "staging",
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

			isProfileCmd := strings.EqualFold(words[0], "/profile")
			isProfileNameCompletion := isProfileCmd && (len(words) == 1 || (len(words) == 2 && !isNewArg))
			if isProfileNameCompletion && len(words) == 1 && !isNewArg {
				targetWord = ""
			}

			completions := completeProfileName(targetWord, profiles)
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
