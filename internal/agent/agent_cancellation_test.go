package agent

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/tools"
)

type cancellationTestDoer func(*http.Request) (*http.Response, error)

func (do cancellationTestDoer) Do(req *http.Request) (*http.Response, error) {
	return do(req)
}

func TestAskLoopNonStreamingCancellation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		cancelBeforeLoop bool
		wantRequests     int
	}{
		{name: "before loop", cancelBeforeLoop: true, wantRequests: 0},
		{name: "between requests", wantRequests: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			configPath := filepath.Join(t.TempDir(), "config.yml")
			if err := os.WriteFile(configPath, []byte("version: \"1.0\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(configPath)
			if err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			var requests int
			clientConfig := openai.DefaultConfig("test")
			clientConfig.HTTPClient = cancellationTestDoer(func(req *http.Request) (*http.Response, error) {
				requests++
				if err := req.Context().Err(); err != nil {
					return nil, err
				}

				cancel()
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[]}}]}`)),
				}, nil
			})
			agent := NewBaseAgent(&AgentConfig{
				Config:    cfg,
				LLM:       openai.NewClientWithConfig(clientConfig),
				ToolStore: &ToolStoreWrapper{Store: tools.NewStore(nil)},
				LogPrefix: "test",
			})

			if tt.cancelBeforeLoop {
				cancel()
			}
			if _, err := agent.askLoopNonStreaming(ctx, "hello", &AskLoopConfig{}); !errors.Is(err, context.Canceled) {
				t.Errorf("askLoopNonStreaming error = %v, want context.Canceled", err)
			}
			if requests != tt.wantRequests {
				t.Errorf("model requests = %d, want %d", requests, tt.wantRequests)
			}
			if tt.cancelBeforeLoop && len(agent.Messages()) != 0 {
				t.Errorf("message count = %d after cancellation before loop, want 0", len(agent.Messages()))
			}
		})
	}
}
