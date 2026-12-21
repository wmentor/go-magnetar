package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// finishReasonTestDoer is a test HTTP transport returning canned responses.
type finishReasonTestDoer func(*http.Request) (*http.Response, error)

func (do finishReasonTestDoer) Do(req *http.Request) (*http.Response, error) {
	return do(req)
}

// finishReasonTestPrinter captures printed messages for assertions.
type finishReasonTestPrinter struct {
	warnings []string
	errors   []string
}

func (p *finishReasonTestPrinter) Error(msg string, _ ...any) { p.errors = append(p.errors, msg) }

func (p *finishReasonTestPrinter) Warn(msg string, _ ...any)       { p.warnings = append(p.warnings, msg) }
func (p *finishReasonTestPrinter) Debug(string, ...any)            {}
func (p *finishReasonTestPrinter) ToolCall(string, string, ...any) {}

// newFinishReasonTestConfig creates a minimal config for agent tests.
func newFinishReasonTestConfig(t *testing.T) *config.Config {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(configPath, []byte("version: \"1.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// newFinishReasonTestStore builds a tool store with a single echo tool.
func newFinishReasonTestStore(t *testing.T, calls *atomic.Int64) *ToolStoreWrapper {
	t.Helper()

	store := tools.NewStore(nil)
	store.Register("echo_tool", "test echo tool",
		func(_ context.Context, _ *struct{}) (any, error) {
			calls.Add(1)
			return "tool-result", nil
		})
	return &ToolStoreWrapper{Store: store}
}

// sseBody builds an SSE stream body from chat completion stream chunks.
func sseBody(t *testing.T, chunks []openai.ChatCompletionStreamResponse) string {
	t.Helper()

	var sb strings.Builder
	for _, chunk := range chunks {
		data, err := json.Marshal(chunk)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sb, "data: %s\n\n", data)
	}
	sb.WriteString("data: [DONE]\n\n")
	return sb.String()
}

//go:fix inline
func intPtr(v int) *int { return new(v) }

// TestAskLoopStreamingToolCallFinishReason verifies that tool calls are executed
// even when the provider reports finish_reason "stop" or sends trailing chunks
// with an empty finish_reason after "tool_calls" (GLM-style behavior).
func TestAskLoopStreamingToolCallFinishReason(t *testing.T) {
	t.Parallel()

	toolCallChunk := openai.ChatCompletionStreamResponse{
		Choices: []openai.ChatCompletionStreamChoice{{
			Index: 0,
			Delta: openai.ChatCompletionStreamChoiceDelta{
				Role: openai.ChatMessageRoleAssistant,
				ToolCalls: []openai.ToolCall{{
					Index: new(0),
					ID:    "call-1",
					Type:  openai.ToolTypeFunction,
					Function: openai.FunctionCall{
						Name:      "echo_tool",
						Arguments: `{}`,
					},
				}},
			},
		}},
	}

	finalChunk := openai.ChatCompletionStreamResponse{
		Choices: []openai.ChatCompletionStreamChoice{{
			Index:        0,
			Delta:        openai.ChatCompletionStreamChoiceDelta{Content: "final answer"},
			FinishReason: openai.FinishReasonStop,
		}},
	}

	withFinish := func(chunk openai.ChatCompletionStreamResponse, reason openai.FinishReason) openai.ChatCompletionStreamResponse {
		chunk.Choices[0].FinishReason = reason
		return chunk
	}

	tests := []struct {
		name      string
		chunks    []openai.ChatCompletionStreamResponse
		wantCalls int64
	}{
		{
			name: "tool calls with finish_reason stop",
			chunks: []openai.ChatCompletionStreamResponse{
				withFinish(toolCallChunk, openai.FinishReasonStop),
				finalChunk,
			},
			wantCalls: 1,
		},
		{
			name: "tool calls with empty finish_reason",
			chunks: []openai.ChatCompletionStreamResponse{
				toolCallChunk,
				finalChunk,
			},
			wantCalls: 1,
		},
		{
			name: "empty finish_reason chunk after tool_calls",
			chunks: []openai.ChatCompletionStreamResponse{
				withFinish(toolCallChunk, openai.FinishReasonToolCalls),
				toolCallChunkEmptyFinish(),
				finalChunk,
			},
			wantCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := newFinishReasonTestConfig(t)
			var toolCalls atomic.Int64
			var requests atomic.Int64

			clientConfig := openai.DefaultConfig("test")
			clientConfig.HTTPClient = finishReasonTestDoer(func(_ *http.Request) (*http.Response, error) {
				n := requests.Add(1)
				var body string
				if n == 1 {
					body = sseBody(t, tt.chunks)
				} else {
					body = sseBody(t, []openai.ChatCompletionStreamResponse{finalChunk})
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			})

			agent := NewBaseAgent(&AgentConfig{
				Config:    cfg,
				LLM:       openai.NewClientWithConfig(clientConfig),
				ToolStore: newFinishReasonTestStore(t, &toolCalls),
				Printer:   &finishReasonTestPrinter{},
				LogPrefix: "test",
			})

			answer, err := agent.askLoopStreaming(t.Context(), "hello", &AskLoopConfig{
				StreamHandler: &mockStreamHandler{},
			})
			if err != nil {
				t.Fatalf("askLoopStreaming error: %v", err)
			}
			if answer != "final answer" {
				t.Errorf("answer = %q, want %q", answer, "final answer")
			}
			if got := toolCalls.Load(); got != tt.wantCalls {
				t.Errorf("tool executions = %d, want %d", got, tt.wantCalls)
			}
		})
	}
}

// toolCallChunkEmptyFinish returns a trailing chunk with a choice but no
// finish_reason, mimicking providers that send usage/final chunks after the
// finish_reason chunk.
func toolCallChunkEmptyFinish() openai.ChatCompletionStreamResponse {
	return openai.ChatCompletionStreamResponse{
		Choices: []openai.ChatCompletionStreamChoice{{
			Index: 0,
			Delta: openai.ChatCompletionStreamChoiceDelta{},
		}},
	}
}

// TestAskLoopNonStreamingToolCallFinishReason verifies the non-streaming loop
// executes tool calls when finish_reason is "stop" instead of "tool_calls".
func TestAskLoopNonStreamingToolCallFinishReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		finishReason string
		wantCalls    int64
	}{
		{name: "finish_reason tool_calls", finishReason: "tool_calls", wantCalls: 1},
		{name: "finish_reason stop with tool calls", finishReason: "stop", wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := newFinishReasonTestConfig(t)
			var toolCalls atomic.Int64
			var requests atomic.Int64

			first := fmt.Sprintf(`{"choices":[{"finish_reason":%q,"message":{"role":"assistant","tool_calls":[{"id":"call-1","type":"function","function":{"name":"echo_tool","arguments":"{}"}}]}}]}`, tt.finishReason)
			second := `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"final answer"}}]}`

			clientConfig := openai.DefaultConfig("test")
			clientConfig.HTTPClient = finishReasonTestDoer(func(_ *http.Request) (*http.Response, error) {
				n := requests.Add(1)
				body := second
				if n == 1 {
					body = first
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			})

			agent := NewBaseAgent(&AgentConfig{
				Config:    cfg,
				LLM:       openai.NewClientWithConfig(clientConfig),
				ToolStore: newFinishReasonTestStore(t, &toolCalls),
				Printer:   &finishReasonTestPrinter{},
				LogPrefix: "test",
			})

			answer, err := agent.askLoopNonStreaming(t.Context(), "hello", &AskLoopConfig{})
			if err != nil {
				t.Fatalf("askLoopNonStreaming error: %v", err)
			}
			if answer != "final answer" {
				t.Errorf("answer = %q, want %q", answer, "final answer")
			}
			if got := toolCalls.Load(); got != tt.wantCalls {
				t.Errorf("tool executions = %d, want %d", got, tt.wantCalls)
			}
		})
	}
}

// TestAskLoopStreamingEmptyResponseWarning verifies that a completely empty
// final response (no content, no tool calls) produces a visible warning
// instead of a silent empty answer.
func TestAskLoopStreamingEmptyResponseWarning(t *testing.T) {
	t.Parallel()

	cfg := newFinishReasonTestConfig(t)
	var toolCalls atomic.Int64

	emptyChunk := openai.ChatCompletionStreamResponse{
		Choices: []openai.ChatCompletionStreamChoice{{
			Index:        0,
			Delta:        openai.ChatCompletionStreamChoiceDelta{},
			FinishReason: openai.FinishReasonStop,
		}},
	}

	clientConfig := openai.DefaultConfig("test")
	clientConfig.HTTPClient = finishReasonTestDoer(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(sseBody(t, []openai.ChatCompletionStreamResponse{emptyChunk}))),
		}, nil
	})

	p := &finishReasonTestPrinter{}
	agent := NewBaseAgent(&AgentConfig{
		Config:    cfg,
		LLM:       openai.NewClientWithConfig(clientConfig),
		ToolStore: newFinishReasonTestStore(t, &toolCalls),
		Printer:   p,
		LogPrefix: "test",
	})

	answer, err := agent.askLoopStreaming(t.Context(), "hello", &AskLoopConfig{
		StreamHandler: &mockStreamHandler{},
	})
	if err != nil {
		t.Fatalf("askLoopStreaming error: %v", err)
	}
	if answer != "" {
		t.Errorf("answer = %q, want empty", answer)
	}

	found := false
	for _, w := range p.warnings {
		if strings.Contains(w, "empty response") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected empty-response warning, got warnings: %v", p.warnings)
	}
}
