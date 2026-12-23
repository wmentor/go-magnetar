package agent

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/stream"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// lifecycleEvent is a single recorded per-tool lifecycle callback.
type lifecycleEvent struct {
	kind   string // "start" or "finish"
	id     string
	result stream.ToolStartResult
	output string
	err    error
}

// lifecycleRecorder is a stream.Handler that also records per-tool lifecycle
// events. Safe for concurrent use (tools run in parallel goroutines).
type lifecycleRecorder struct {
	mockStreamHandler

	mu     sync.Mutex
	events []lifecycleEvent
}

func (r *lifecycleRecorder) OnToolStart(_ context.Context, tc openai.ToolCall, result stream.ToolStartResult) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.events = append(r.events, lifecycleEvent{kind: "start", id: tc.ID, result: result})
}

func (r *lifecycleRecorder) OnToolFinish(_ context.Context, tc openai.ToolCall, output string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.events = append(r.events, lifecycleEvent{kind: "finish", id: tc.ID, output: output, err: err})
}

// eventsByKind returns recorded events of the given kind keyed by tool call id.
func (r *lifecycleRecorder) eventsByKind(kind string) map[string]lifecycleEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make(map[string]lifecycleEvent)

	for _, ev := range r.events {
		if ev.kind == kind {
			result[ev.id] = ev
		}
	}

	return result
}

var (
	_ stream.Handler              = (*lifecycleRecorder)(nil)
	_ stream.ToolLifecycleHandler = (*lifecycleRecorder)(nil)
)

// TestAskLoopStreamingToolLifecycle verifies that the streaming loop emits
// per-tool start/finish events with correct attribution, including skipped
// (duplicate) tool calls.
func TestAskLoopStreamingToolLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		secondCalls []openai.ToolCall // tool calls requested in the second LLM response
		wantStarts  map[string]stream.ToolStartResult
		wantFinish  []string // ids that must receive a finish event
	}{
		{
			name: "two parallel tools get individual events",
			secondCalls: []openai.ToolCall{
				{Index: new(1), ID: "call-2", Type: openai.ToolTypeFunction, Function: openai.FunctionCall{Name: "echo_tool", Arguments: `{"n":2}`}},
			},
			wantStarts: map[string]stream.ToolStartResult{
				"call-1": stream.ToolStartExecute,
				"call-2": stream.ToolStartExecute,
			},
			wantFinish: []string{"call-1", "call-2"},
		},
		{
			name: "duplicate tool call is reported as skipped",
			secondCalls: []openai.ToolCall{
				{Index: new(0), ID: "call-dup", Type: openai.ToolTypeFunction, Function: openai.FunctionCall{Name: "echo_tool", Arguments: `{}`}},
			},
			wantStarts: map[string]stream.ToolStartResult{
				"call-1":   stream.ToolStartExecute,
				"call-dup": stream.ToolStartDuplicate,
			},
			wantFinish: []string{"call-1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := newFinishReasonTestConfig(t)
			var toolCalls atomic.Int64
			var requests atomic.Int64

			firstChunk := openai.ChatCompletionStreamResponse{
				Choices: []openai.ChatCompletionStreamChoice{{
					Index: 0,
					Delta: openai.ChatCompletionStreamChoiceDelta{
						Role: openai.ChatMessageRoleAssistant,
						ToolCalls: []openai.ToolCall{{
							Index:    new(0),
							ID:       "call-1",
							Type:     openai.ToolTypeFunction,
							Function: openai.FunctionCall{Name: "echo_tool", Arguments: `{}`},
						}},
					},
					FinishReason: openai.FinishReasonToolCalls,
				}},
			}

			secondChunk := openai.ChatCompletionStreamResponse{
				Choices: []openai.ChatCompletionStreamChoice{{
					Index: 0,
					Delta: openai.ChatCompletionStreamChoiceDelta{
						Role:      openai.ChatMessageRoleAssistant,
						ToolCalls: tt.secondCalls,
					},
					FinishReason: openai.FinishReasonToolCalls,
				}},
			}

			finalChunk := openai.ChatCompletionStreamResponse{
				Choices: []openai.ChatCompletionStreamChoice{{
					Index:        0,
					Delta:        openai.ChatCompletionStreamChoiceDelta{Content: "final answer"},
					FinishReason: openai.FinishReasonStop,
				}},
			}

			clientConfig := openai.DefaultConfig("test")
			clientConfig.HTTPClient = finishReasonTestDoer(func(_ *http.Request) (*http.Response, error) {
				var chunks []openai.ChatCompletionStreamResponse

				switch requests.Add(1) {
				case 1:
					chunks = []openai.ChatCompletionStreamResponse{firstChunk}
				case 2:
					chunks = []openai.ChatCompletionStreamResponse{secondChunk}
				default:
					chunks = []openai.ChatCompletionStreamResponse{finalChunk}
				}

				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       io.NopCloser(strings.NewReader(sseBody(t, chunks))),
				}, nil
			})

			store := tools.NewStore(nil)
			store.Register("echo_tool", "test echo tool",
				func(_ context.Context, _ *struct{}) (any, error) {
					toolCalls.Add(1)
					return "tool-result", nil
				})

			agent := NewBaseAgent(&AgentConfig{
				Config:    cfg,
				LLM:       openai.NewClientWithConfig(clientConfig),
				ToolStore: &ToolStoreWrapper{Store: store},
				Printer:   &finishReasonTestPrinter{},
				LogPrefix: "test",
			})

			rec := &lifecycleRecorder{}

			answer, err := agent.askLoopStreaming(t.Context(), "hello", &AskLoopConfig{StreamHandler: rec})
			if err != nil {
				t.Fatalf("askLoopStreaming error: %v", err)
			}
			if answer != "final answer" {
				t.Errorf("answer = %q, want %q", answer, "final answer")
			}

			starts := rec.eventsByKind("start")
			if len(starts) != len(tt.wantStarts) {
				t.Fatalf("start events = %v, want %v", starts, tt.wantStarts)
			}
			for id, want := range tt.wantStarts {
				got, ok := starts[id]
				if !ok {
					t.Errorf("missing start event for %q", id)
					continue
				}
				if got.result != want {
					t.Errorf("start result for %q = %q, want %q", id, got.result, want)
				}
			}

			finishes := rec.eventsByKind("finish")
			if len(finishes) != len(tt.wantFinish) {
				t.Fatalf("finish events = %v, want ids %v", finishes, tt.wantFinish)
			}
			for _, id := range tt.wantFinish {
				ev, ok := finishes[id]
				if !ok {
					t.Errorf("missing finish event for %q", id)
					continue
				}
				if ev.err != nil {
					t.Errorf("finish error for %q: %v", id, ev.err)
				}
				if ev.output == "" {
					t.Errorf("finish output for %q is empty", id)
				}
			}
		})
	}
}
