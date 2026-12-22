package session

import (
	"errors"
	"slices"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/stream"
)

// notifyEvent is a single recorded notify callback invocation.
type notifyEvent struct {
	kind string
	text string
}

// recorder collects notify events in call order.
type recorder struct {
	events []notifyEvent
}

func (r *recorder) notify(kind, text string) {
	r.events = append(r.events, notifyEvent{kind: kind, text: text})
}

func toolCallNamed(name string) openai.ToolCall {
	return openai.ToolCall{
		ID:       "call-1",
		Type:     openai.ToolTypeFunction,
		Function: openai.FunctionCall{Name: name, Arguments: "{}"},
	}
}

func TestNotifyHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		invoke func(t *testing.T, h stream.Handler)
		want   []notifyEvent
	}{
		{
			name: "content maps to agent_message_chunk",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnContent(t.Context(), "Hello"); err != nil {
					t.Errorf("OnContent error: %v", err)
				}
				if err := h.OnContent(t.Context(), " world"); err != nil {
					t.Errorf("OnContent error: %v", err)
				}
			},
			want: []notifyEvent{
				{kind: "agent_message_chunk", text: "Hello"},
				{kind: "agent_message_chunk", text: " world"},
			},
		},
		{
			name: "reasoning maps to agent_thought_chunk",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnReasoning(t.Context(), "thinking..."); err != nil {
					t.Errorf("OnReasoning error: %v", err)
				}
			},
			want: []notifyEvent{
				{kind: "agent_thought_chunk", text: "thinking..."},
			},
		},
		{
			name: "tool call maps to tool_call with tool name",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnToolCall(t.Context(), toolCallNamed("web_search")); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
			},
			want: []notifyEvent{
				{kind: "tool_call", text: "web_search"},
			},
		},
		{
			name: "complete emits tool_call_update per pending tool call",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnToolCall(t.Context(), toolCallNamed("web_search")); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				if err := h.OnToolCall(t.Context(), toolCallNamed("file_read")); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				if err := h.OnComplete(t.Context()); err != nil {
					t.Errorf("OnComplete error: %v", err)
				}
			},
			want: []notifyEvent{
				{kind: "tool_call", text: "web_search"},
				{kind: "tool_call", text: "file_read"},
				{kind: "tool_call_update", text: "completed"},
				{kind: "tool_call_update", text: "completed"},
			},
		},
		{
			name: "complete without tool calls emits nothing",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnComplete(t.Context()); err != nil {
					t.Errorf("OnComplete error: %v", err)
				}
			},
			want: nil,
		},
		{
			name: "error emits nothing",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				h.OnError(t.Context(), errors.New("boom"))
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := &recorder{}
			h := newNotifyHandler(rec.notify)
			tt.invoke(t, h)

			if !slices.Equal(rec.events, tt.want) {
				t.Errorf("notify events = %v, want %v", rec.events, tt.want)
			}
		})
	}
}

func TestNotifyHandlerNilCallback(t *testing.T) {
	t.Parallel()

	h := newNotifyHandler(nil)

	if err := h.OnContent(t.Context(), "text"); err != nil {
		t.Errorf("OnContent error: %v", err)
	}
	if err := h.OnReasoning(t.Context(), "thought"); err != nil {
		t.Errorf("OnReasoning error: %v", err)
	}
	if err := h.OnToolCall(t.Context(), openai.ToolCall{}); err != nil {
		t.Errorf("OnToolCall error: %v", err)
	}
	if err := h.OnComplete(t.Context()); err != nil {
		t.Errorf("OnComplete error: %v", err)
	}
	h.OnError(t.Context(), errors.New("boom"))
}
