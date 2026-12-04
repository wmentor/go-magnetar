package sessionplugin

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/response"
)

type mockAgent struct {
	messages []openai.ChatCompletionMessage
}

func (a *mockAgent) Messages() []openai.ChatCompletionMessage {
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

	out = io.Discard

	tmpDir := t.TempDir()
	sessionFile := filepath.Join(tmpDir, "session.json")

	tests := []struct {
		name     string
		messages []openai.ChatCompletionMessage
		args     string
		wantErr  bool
	}{
		{
			name:     "save session with valid filename",
			messages: []openai.ChatCompletionMessage{},
			args:     sessionFile,
			wantErr:  false,
		},
		{
			name:     "no filename provided",
			messages: []openai.ChatCompletionMessage{},
			args:     "",
			wantErr:  false,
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

			agent := &mockAgent{messages: tt.messages}
			cmdInput := &plugin.ChatCommandInput{
				AgentHandler: agent,
				Args:         tt.args,
			}
			_, err := cmd.Execute(context.Background(), cmdInput)
			if (err != nil) != tt.wantErr {
				t.Errorf("Execute() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !tt.wantErr && tt.args != "" {
				if _, err := os.Stat(sessionFile); os.IsNotExist(err) {
					t.Errorf("Session file was not created")
				}

				data, err := os.ReadFile(sessionFile)
				if err != nil {
					t.Fatalf("Failed to read session file: %v", err)
				}

				var savedMsgs []openai.ChatCompletionMessage
				if err := json.Unmarshal(data, &savedMsgs); err != nil {
					t.Errorf("Failed to parse session file: %v", err)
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
