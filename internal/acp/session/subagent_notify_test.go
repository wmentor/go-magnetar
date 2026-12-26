package session

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/stream"
)

func TestSubagentHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		invoke func(t *testing.T, h stream.Handler)
		want   []acp.NotifyEvent
	}{
		{
			name: "content is demoted to thought chunk",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnContent(t.Context(), "subagent answer"); err != nil {
					t.Errorf("OnContent error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{Kind: "agent_thought_chunk", Text: "subagent answer"},
			},
		},
		{
			name: "reasoning stays a thought chunk",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnReasoning(t.Context(), "thinking..."); err != nil {
					t.Errorf("OnReasoning error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{Kind: "agent_thought_chunk", Text: "thinking..."},
			},
		},
		{
			name: "tool call forwarded unchanged",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnToolCall(t.Context(), toolCallWithID("sub-1", "file_read", `{"filename":"a.go"}`)); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{
					Kind: "tool_call", ToolCallID: "sub-1", Title: "file_read",
					ToolKind: "read", Status: "pending",
					RawInput:  []byte(`{"filename":"a.go"}`),
					Locations: []string{"a.go"},
				},
			},
		},
		{
			name: "tool lifecycle forwarded unchanged",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				lh := lifecycle(t, h)
				tc := toolCallWithID("sub-2", "exec", "{}")
				lh.OnToolStart(t.Context(), tc, stream.ToolStartExecute)
				lh.OnToolFinish(t.Context(), tc, "ok", nil)
			},
			want: []acp.NotifyEvent{
				{Kind: "tool_call_update", ToolCallID: "sub-2", Status: "in_progress"},
				{Kind: "tool_call_update", ToolCallID: "sub-2", Status: "completed", Content: "ok"},
			},
		},
		{
			name: "complete flushes pending calls",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnToolCall(t.Context(), toolCallWithID("sub-3", "exec", "{}")); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				if err := h.OnComplete(t.Context()); err != nil {
					t.Errorf("OnComplete error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{
					Kind: "tool_call", ToolCallID: "sub-3", Title: "exec",
					ToolKind: "execute", Status: "pending", RawInput: []byte("{}"),
				},
				{Kind: "tool_call_update", ToolCallID: "sub-3", Status: "completed"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			rec := &recorder{}
			inner := newNotifyHandler(rec.notify).(*notifyHandler)
			h := &subagentHandler{inner: inner}

			tt.invoke(t, h)

			if len(rec.events) != len(tt.want) {
				t.Fatalf("got %d events, want %d: %+v", len(rec.events), len(tt.want), rec.events)
			}

			for i, want := range tt.want {
				got := rec.events[i]
				if got.Kind != want.Kind || got.Text != want.Text ||
					got.ToolCallID != want.ToolCallID || got.Title != want.Title ||
					got.ToolKind != want.ToolKind || got.Status != want.Status ||
					got.Content != want.Content ||
					string(got.RawInput) != string(want.RawInput) ||
					!slices.Equal(got.Locations, want.Locations) {
					t.Errorf("event %d = %+v, want %+v", i, got, want)
				}
			}
		})
	}
}

func TestSubagentHandlerSharesPendingWithParent(t *testing.T) {
	t.Parallel()

	// The wrapper shares the inner handler's pending map: a tool call
	// announced by the subagent and finished by the parent (or vice versa)
	// is attributed to the same ToolCallID.
	rec := &recorder{}
	inner := newNotifyHandler(rec.notify).(*notifyHandler)
	sub := &subagentHandler{inner: inner}

	tc := toolCallWithID("shared-1", "exec", "{}")

	if err := sub.OnToolCall(t.Context(), tc); err != nil {
		t.Fatalf("OnToolCall error: %v", err)
	}
	lifecycle(t, inner).OnToolFinish(t.Context(), tc, "done", nil)

	if len(rec.events) != 2 {
		t.Fatalf("got %d events, want 2", len(rec.events))
	}
	if rec.events[1].Kind != "tool_call_update" || rec.events[1].Status != "completed" {
		t.Errorf("finish event = %+v, want completed tool_call_update", rec.events[1])
	}
	if len(inner.pending) != 0 {
		t.Errorf("pending map not drained: %d entries", len(inner.pending))
	}
}

func TestPromptInstallsSubagentHandlerInContext(t *testing.T) {
	t.Parallel()

	// Manager.Prompt must install a stream handler into the prompt context
	// so nested agents (agent_* tools) stream into the same session. A
	// registered tool observes the context the agent loop passes to tools.
	m, _ := newTestManager(t)

	// The agent must be allowed to use the probe tool.
	m.state.AgentStore = &fakeAgentStore{agents: map[string]*plugin.Agent{
		"test-agent": {Name: "test-agent", AvailableTools: []string{"probe_tool"}},
	}}

	var ctxHandler stream.Handler
	m.state.ToolStore.Register("probe_tool", "observes the prompt context",
		func(ctx context.Context, _ *struct{}) (any, error) {
			ctxHandler = stream.HandlerFromContext(ctx)
			return "probe done", nil
		})

	// The streaming loop consumes SSE chunks: the first LLM response
	// requests the probe tool, the second finishes with a final answer.
	toolCallSSE := "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"id\":\"probe-1\",\"type\":\"function\",\"function\":{\"name\":\"probe_tool\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n"
	finalSSE := "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"final answer\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"

	var calls int
	client := &fakeClient{}
	client.resp = func(_ *http.Request) (*http.Response, error) {
		calls++
		body := finalSSE
		if calls == 1 {
			body = toolCallSSE
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	}
	m.state.RequesterFactory = &fakeFactory{client: client}

	id, err := m.NewSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	if _, err := m.Prompt(t.Context(), id, "hello", nil); err != nil {
		t.Fatalf("Prompt error: %v", err)
	}

	if ctxHandler == nil {
		t.Fatal("no stream handler installed in prompt context")
	}
	if _, ok := ctxHandler.(*subagentHandler); !ok {
		t.Fatalf("context handler is %T, want *subagentHandler", ctxHandler)
	}
	if _, ok := ctxHandler.(stream.ToolLifecycleHandler); !ok {
		t.Fatal("context handler must keep the tool lifecycle extension")
	}
}
