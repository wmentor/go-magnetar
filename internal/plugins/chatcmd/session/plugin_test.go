package sessionplugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/response"
)

type mockAgent struct {
	messages []openai.ChatCompletionMessage
	// full, when non-nil, is the archival full log returned by FullMessages
	// (simulates a compacted working context diverging from the archive).
	full []openai.ChatCompletionMessage
}

func (a *mockAgent) Messages() []openai.ChatCompletionMessage {
	return a.messages
}

func (a *mockAgent) FullMessages() []openai.ChatCompletionMessage {
	if a.full != nil {
		return a.full
	}
	return a.messages
}

func (a *mockAgent) SetMessages(msgs []openai.ChatCompletionMessage) {
	a.messages = msgs
}

func (a *mockAgent) Config() *config.Config {
	return nil
}

func (a *mockAgent) Compact(ctx context.Context, _ ...string) error {
	return nil
}

func (a *mockAgent) Reset() {
}

func (a *mockAgent) Reconfigure() {
}

func (a *mockAgent) TokenUsage() (int, int, int) {
	return 0, 0, 0
}

func TestSaveSessionCommand(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sessionFile := filepath.Join(tmpDir, "session.json")
	missingDirFile := filepath.Join(tmpDir, "missing", "session.json")

	tests := []struct {
		name             string
		messages         []openai.ChatCompletionMessage
		full             []openai.ChatCompletionMessage
		args             string
		wantStdout       string
		wantStdoutPrefix string
		wantFile         string
		wantErr          bool
		wantSave         []openai.ChatCompletionMessage // expected persisted messages; nil = just check the file exists
	}{
		{
			name:       "save session with valid filename",
			messages:   []openai.ChatCompletionMessage{},
			args:       sessionFile,
			wantStdout: "Session saved to " + sessionFile + "\n",
			wantFile:   sessionFile,
		},
		{
			name:       "no filename provided",
			messages:   []openai.ChatCompletionMessage{},
			args:       "",
			wantStdout: "Usage: /session.save <filename>\n",
		},
		{
			name:             "write error returned in response",
			messages:         []openai.ChatCompletionMessage{},
			args:             missingDirFile,
			wantStdoutPrefix: "Error saving file: ",
		},
		{
			name: "saves full log after compaction, not the summarized working context",
			messages: []openai.ChatCompletionMessage{
				{Role: "system", Content: "sys"},
				{Role: "assistant", Content: "condensed summary"},
			},
			full: []openai.ChatCompletionMessage{
				{Role: "system", Content: "sys"},
				{Role: "user", Content: "original question"},
				{Role: "assistant", Content: "original answer"},
			},
			args:    sessionFile,
			wantErr: false,
			wantSave: []openai.ChatCompletionMessage{
				{Role: "system", Content: "sys"},
				{Role: "user", Content: "original question"},
				{Role: "assistant", Content: "original answer"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Plugin{}

			responseStore := response.New(plugin.DefaultResponseStoreSize)
			hub := &mockHub{}
			if err := p.Init(&plugin.State{ResponseStore: responseStore}, hub); err != nil {
				t.Fatalf("Init failed: %v", err)
			}

			cmd := hub.lastCommand
			if cmd == nil {
				t.Fatal("no command registered")
			}

			agent := &mockAgent{messages: tt.messages, full: tt.full}
			cmdInput := &plugin.ChatCommandInput{
				AgentHandler: agent,
				Args:         tt.args,
			}
			resp, err := cmd.Execute(context.Background(), cmdInput)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if resp == nil {
				t.Fatal("Execute() returned nil response")
			}
			if tt.wantStdout != "" && resp.Stdout != tt.wantStdout {
				t.Errorf("Stdout = %q, want %q", resp.Stdout, tt.wantStdout)
			}
			if tt.wantStdoutPrefix != "" && !strings.HasPrefix(resp.Stdout, tt.wantStdoutPrefix) {
				t.Errorf("Stdout = %q, want prefix %q", resp.Stdout, tt.wantStdoutPrefix)
			}

			if tt.wantFile != "" {
				if _, err := os.Stat(tt.wantFile); os.IsNotExist(err) {
					t.Errorf("Session file was not created")
				}

				data, err := os.ReadFile(tt.wantFile)
				if err != nil {
					t.Fatalf("Failed to read session file: %v", err)
				}

				var savedMsgs []openai.ChatCompletionMessage
				if err := json.Unmarshal(data, &savedMsgs); err != nil {
					t.Errorf("Failed to parse session file: %v", err)
				}

				if tt.wantSave != nil {
					if len(savedMsgs) != len(tt.wantSave) {
						t.Fatalf("saved messages length = %d, want %d", len(savedMsgs), len(tt.wantSave))
					}
					for i, want := range tt.wantSave {
						if savedMsgs[i].Role != want.Role || savedMsgs[i].Content != want.Content {
							t.Errorf("saved message %d = %+v, want %+v", i, savedMsgs[i], want)
						}
					}
				}
			}
		})
	}
}

type mockHub struct {
	lastCommand *plugin.ChatCommand
}

func (h *mockHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	h.lastCommand = &cmd
}

func (h *mockHub) RegisterCLICommand(cmd any) {}
func (h *mockHub) RegisterPreprocessor(fn plugin.PreprocessorFunc) {
}
func (h *mockHub) Go(f func(context.Context)) {}
func (h *mockHub) Stop()                      {}
