package promptplugin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// fakeAgentHandle is a minimal plugin.AgentHandle for testing /prompt.
type fakeAgentHandle struct {
	msgs []openai.ChatCompletionMessage
}

func (f *fakeAgentHandle) Messages() []openai.ChatCompletionMessage     { return f.msgs }
func (f *fakeAgentHandle) FullMessages() []openai.ChatCompletionMessage { return f.msgs }
func (f *fakeAgentHandle) SetMessages(msgs []openai.ChatCompletionMessage) {
	f.msgs = msgs
}
func (f *fakeAgentHandle) Config() *config.Config                       { return nil }
func (f *fakeAgentHandle) Reconfigure()                                 {}
func (f *fakeAgentHandle) Compact(_ context.Context, _ ...string) error { return nil }
func (f *fakeAgentHandle) Reset()                                       {}
func (f *fakeAgentHandle) TokenUsage() (int, int, int)                  { return 0, 0, 0 }

func TestExecute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		args            string
		msgs            []openai.ChatCompletionMessage
		wantStdout      string
		wantErr         bool
		wantFileExists  bool
		wantFileContent string
	}{
		{
			name: "show system prompt",
			args: "",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: "You are a helpful assistant."},
			},
			wantStdout:     "You are a helpful assistant.\n",
			wantErr:        false,
			wantFileExists: false,
		},
		{
			name: "save to file",
			args: "prompt.txt",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: "System prompt content"},
			},
			wantStdout:      "", // Will be set dynamically with full path
			wantErr:         false,
			wantFileExists:  true,
			wantFileContent: "System prompt content\n",
		},
		{
			name:           "no messages",
			args:           "",
			msgs:           []openai.ChatCompletionMessage{},
			wantStdout:     "No messages in context.\n",
			wantErr:        false,
			wantFileExists: false,
		},
		{
			name: "save multiline prompt",
			args: "multiline.txt",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: "Line 1\nLine 2\nLine 3"},
			},
			wantStdout:      "", // Will be set dynamically with full path
			wantErr:         false,
			wantFileExists:  true,
			wantFileContent: "Line 1\nLine 2\nLine 3\n",
		},
		{
			name: "error writing to invalid path",
			args: "/nonexistent/directory/prompt.txt",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: "Test"},
			},
			wantStdout:     "",
			wantErr:        true,
			wantFileExists: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create temp directory for file operations
			tmpDir := t.TempDir()

			// Adjust file paths to use temp directory
			var testArgs string
			var testFile string
			if tt.args != "" && tt.wantFileExists {
				testFile = filepath.Join(tmpDir, tt.args)
				testArgs = testFile
			} else {
				testArgs = tt.args
			}

			cmd := &Plugin{
				state: &plugin.State{},
			}

			params := &plugin.ChatCommandInput{
				Args:         testArgs,
				AgentHandler: &fakeAgentHandle{msgs: tt.msgs},
			}

			resp, err := cmd.execute(context.Background(), params)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("Expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if resp == nil {
				t.Fatalf("Expected response, got nil")
			}

			// For file save tests, wantStdout is empty and we check dynamically
			if tt.wantFileExists {
				expectedStdout := "System prompt saved to " + testFile + "\n"
				if resp.Stdout != expectedStdout {
					t.Errorf("Stdout mismatch:\nwant: %q\ngot:  %q", expectedStdout, resp.Stdout)
				}
			} else if resp.Stdout != tt.wantStdout {
				t.Errorf("Stdout mismatch:\nwant: %q\ngot:  %q", tt.wantStdout, resp.Stdout)
			}

			if tt.wantFileExists {
				content, err := os.ReadFile(testFile)
				if err != nil {
					t.Fatalf("Failed to read created file: %v", err)
				}
				if string(content) != tt.wantFileContent {
					t.Errorf("File content mismatch:\nwant: %q\ngot:  %q", tt.wantFileContent, string(content))
				}
			}
		})
	}
}
