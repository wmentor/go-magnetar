package tui

import (
	"strings"
	"testing"
)

// TestMiddleOfMessageCompletion tests tab completion when cursor is in the middle of text.
func TestMiddleOfMessageCompletion(t *testing.T) {
	t.Parallel()

	profiles := []string{"default", "development", "production", "staging"}

	tests := []struct {
		name              string
		text              string
		cursorPos         int
		expectProfileComp bool
		expectedTarget    string
		description       string
	}{
		{
			name:              "profile name with text after - cursor at end of profile name",
			text:              "/profile def text2",
			cursorPos:         12, // cursor after "def"
			expectProfileComp: true,
			expectedTarget:    "def",
			description:       "Should complete 'def' to 'default' even with 'text2' after",
		},
		{
			name:              "profile name with text after - cursor in middle of profile name",
			text:              "/profile def text2",
			cursorPos:         10, // cursor in middle of "def"
			expectProfileComp: true,
			expectedTarget:    "def",
			description:       "Should complete 'def' to 'default' when cursor is in middle",
		},
		{
			name:              "profile name at end - cursor at end",
			text:              "/profile def",
			cursorPos:         12,
			expectProfileComp: true,
			expectedTarget:    "def",
			description:       "Should complete 'def' to 'default' at end of line",
		},
		{
			name:              "cursor on text after profile name - should do file completion",
			text:              "/profile default somefile",
			cursorPos:         23, // cursor on "somefile"
			expectProfileComp: false,
			expectedTarget:    "somefile",
			description:       "Should do file path completion when cursor is on text after profile name",
		},
		{
			name:              "cursor on profile name with multiple words after",
			text:              "/profile prod word1 word2 word3",
			cursorPos:         13, // cursor after "prod"
			expectProfileComp: true,
			expectedTarget:    "prod",
			description:       "Should complete 'prod' to 'production' with multiple words after",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			// Simulate the logic from handleTabCompletion
			wordStart, wordEnd := findWordAtCursor(tt.text, tt.cursorPos)
			targetWord := tt.text[wordStart:wordEnd]

			words := strings.Fields(tt.text)
			if len(words) == 0 {
				t.Skip("empty input")
			}

			wordIdx := wordIndexAtPosition(tt.text, tt.cursorPos)
			isProfileCmd := strings.EqualFold(words[0], "/profile")

			// Determine if this should be profile completion
			isProfileCompletion := isProfileCmd && wordIdx == 1

			// Verify expectations
			if tt.expectProfileComp {
				if !isProfileCompletion {
					t.Errorf("expected profile completion but isProfileCompletion=false\n%s", tt.description)
				}
				if targetWord != tt.expectedTarget {
					t.Errorf("targetWord = %q, want %q\n%s", targetWord, tt.expectedTarget, tt.description)
				}

				// Verify completion works
				completions := completeProfileName(targetWord, profiles)
				if len(completions) == 0 {
					t.Errorf("expected completions but got none\n%s", tt.description)
				}
			} else {
				if isProfileCompletion {
					t.Errorf("did not expect profile completion but isProfileCompletion=true\n%s", tt.description)
				}
				if targetWord != tt.expectedTarget {
					t.Errorf("targetWord = %q, want %q\n%s", targetWord, tt.expectedTarget, tt.description)
				}
			}
		})
	}
}

// TestMiddleCompletionIntegration tests the full completion flow for middle-of-message completion.
func TestMiddleCompletionIntegration(t *testing.T) {
	t.Parallel()

	profiles := []string{"default", "development", "production", "staging"}

	tests := []struct {
		name             string
		text             string
		cursorPos        int
		expectedComplete string
		description      string
	}{
		{
			name:             "complete 'def' in middle to 'default'",
			text:             "/profile def text2",
			cursorPos:        12,
			expectedComplete: "default",
			description:      "Should complete 'def' to 'default' in middle of message",
		},
		{
			name:             "complete 'prod' in middle to 'production'",
			text:             "/profile prod word1 word2",
			cursorPos:        13,
			expectedComplete: "production",
			description:      "Should complete 'prod' to 'production' in middle of message",
		},
		{
			name:             "complete 'stag' in middle to 'staging'",
			text:             "/profile stag text",
			cursorPos:        13,
			expectedComplete: "staging",
			description:      "Should complete 'stag' to 'staging' in middle of message",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			// Simulate the completion logic
			wordStart, wordEnd := findWordAtCursor(tt.text, tt.cursorPos)
			targetWord := tt.text[wordStart:wordEnd]

			words := strings.Fields(tt.text)
			wordIdx := wordIndexAtPosition(tt.text, tt.cursorPos)
			isProfileCmd := strings.EqualFold(words[0], "/profile")

			if isProfileCmd && wordIdx == 1 {
				completions := completeProfileName(targetWord, profiles)
				if len(completions) != 1 {
					t.Fatalf("expected 1 completion, got %d: %v\n%s", len(completions), completions, tt.description)
				}

				if completions[0] != tt.expectedComplete {
					t.Errorf("completion = %q, want %q\n%s", completions[0], tt.expectedComplete, tt.description)
				}

				// Simulate applying the completion
				newText := replaceWordAt(tt.text, wordStart, wordEnd, completions[0])

				// Verify the word was replaced correctly
				if !strings.Contains(newText, tt.expectedComplete) {
					t.Errorf("newText %q does not contain expected completion %q\n%s", newText, tt.expectedComplete, tt.description)
				}

				// Verify text after the completion is preserved
				if tt.cursorPos < len(tt.text) {
					// There should be text after the completed word
					remainingText := tt.text[wordEnd:]
					if !strings.Contains(newText, remainingText) {
						t.Errorf("newText %q does not preserve remaining text %q\n%s", newText, remainingText, tt.description)
					}
				}
			} else {
				t.Errorf("expected profile completion but conditions not met\n%s", tt.description)
			}
		})
	}
}
