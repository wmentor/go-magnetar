package agent

import (
	"testing"

	"github.com/sashabaranov/go-openai"
)

// TestTrimMessagesEmptyHistory verifies TrimMessages does not panic when the
// message history is empty and a context limit is configured.
func TestTrimMessagesEmptyHistory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		messages []openai.ChatCompletionMessage
	}{
		{name: "nil history", messages: nil},
		{name: "empty history", messages: []openai.ChatCompletionMessage{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b := &Agent{cfg: loadTrimTestConfig(t, 100), messages: tc.messages}

			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("TrimMessages panicked on empty history: %v", r)
				}
			}()

			got := b.TrimMessages(10)
			if len(got) != 0 {
				t.Errorf("got %d messages, want 0", len(got))
			}
		})
	}
}
