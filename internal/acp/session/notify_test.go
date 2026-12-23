package session

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/stream"
)

// recorder collects notify events in call order.
type recorder struct {
	events []acp.NotifyEvent
}

func (r *recorder) notify(ev acp.NotifyEvent) {
	r.events = append(r.events, ev)
}

func toolCallNamed(name string) openai.ToolCall {
	return openai.ToolCall{
		ID:       "call-1",
		Type:     openai.ToolTypeFunction,
		Function: openai.FunctionCall{Name: name, Arguments: "{}"},
	}
}

func toolCallWithID(id, name, args string) openai.ToolCall {
	return openai.ToolCall{
		ID:       id,
		Type:     openai.ToolTypeFunction,
		Function: openai.FunctionCall{Name: name, Arguments: args},
	}
}

// lifecycle casts the handler to the optional per-tool extension.
func lifecycle(t *testing.T, h stream.Handler) stream.ToolLifecycleHandler {
	t.Helper()

	lh, ok := h.(stream.ToolLifecycleHandler)
	if !ok {
		t.Fatal("notifyHandler must implement stream.ToolLifecycleHandler")
	}

	return lh
}

func TestNotifyHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		invoke func(t *testing.T, h stream.Handler)
		want   []acp.NotifyEvent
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
			want: []acp.NotifyEvent{
				{Kind: "agent_message_chunk", Text: "Hello"},
				{Kind: "agent_message_chunk", Text: " world"},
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
			want: []acp.NotifyEvent{
				{Kind: "agent_thought_chunk", Text: "thinking..."},
			},
		},
		{
			name: "tool call carries id, kind and raw input",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnToolCall(t.Context(), toolCallNamed("web_search")); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{
					Kind: "tool_call", ToolCallID: "call-1", Title: "web_search",
					ToolKind: "search", Status: "pending", RawInput: []byte("{}"),
				},
			},
		},
		{
			name: "file tool call carries locations",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnToolCall(t.Context(), toolCallWithID("c1", "file_read", `{"filename":"docs/a.md"}`)); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{
					Kind: "tool_call", ToolCallID: "c1", Title: "file_read",
					ToolKind: "read", Status: "pending",
					RawInput: []byte(`{"filename":"docs/a.md"}`), Locations: []string{"docs/a.md"},
				},
			},
		},
		{
			name: "lifecycle emits in_progress then completed per call",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				lh := lifecycle(t, h)
				a := toolCallWithID("c1", "web_search", "{}")
				b := toolCallWithID("c2", "file_read", "{}")

				if err := h.OnToolCall(t.Context(), a); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				if err := h.OnToolCall(t.Context(), b); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				lh.OnToolStart(t.Context(), a, stream.ToolStartExecute)
				lh.OnToolStart(t.Context(), b, stream.ToolStartExecute)
				lh.OnToolFinish(t.Context(), b, `{"status":"OK","result":"file body"}`, nil)
				lh.OnToolFinish(t.Context(), a, `{"status":"OK","result":"search hits"}`, nil)
				if err := h.OnComplete(t.Context()); err != nil {
					t.Errorf("OnComplete error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{Kind: "tool_call", ToolCallID: "c1", Title: "web_search", ToolKind: "search", Status: "pending", RawInput: []byte("{}")},
				{Kind: "tool_call", ToolCallID: "c2", Title: "file_read", ToolKind: "read", Status: "pending", RawInput: []byte("{}")},
				{Kind: "tool_call_update", ToolCallID: "c1", Status: "in_progress"},
				{Kind: "tool_call_update", ToolCallID: "c2", Status: "in_progress"},
				{Kind: "tool_call_update", ToolCallID: "c2", Status: "completed", Content: "file body"},
				{Kind: "tool_call_update", ToolCallID: "c1", Status: "completed", Content: "search hits"},
			},
		},
		{
			name: "skipped tool call is failed and not flushed on complete",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				lh := lifecycle(t, h)
				tc := toolCallWithID("c1", "web_search", "{}")

				if err := h.OnToolCall(t.Context(), tc); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				lh.OnToolStart(t.Context(), tc, stream.ToolStartRateLimited)
				if err := h.OnComplete(t.Context()); err != nil {
					t.Errorf("OnComplete error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{Kind: "tool_call", ToolCallID: "c1", Title: "web_search", ToolKind: "search", Status: "pending", RawInput: []byte("{}")},
				{Kind: "tool_call_update", ToolCallID: "c1", Status: "failed", Content: "tool call skipped: rate_limited"},
			},
		},
		{
			name: "execution error is failed",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				lh := lifecycle(t, h)
				tc := toolCallWithID("c1", "agent_helper", "{}")

				if err := h.OnToolCall(t.Context(), tc); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				lh.OnToolStart(t.Context(), tc, stream.ToolStartExecute)
				lh.OnToolFinish(t.Context(), tc, "run agent error", errors.New("boom"))
			},
			want: []acp.NotifyEvent{
				{Kind: "tool_call", ToolCallID: "c1", Title: "agent_helper", ToolKind: "think", Status: "pending", RawInput: []byte("{}")},
				{Kind: "tool_call_update", ToolCallID: "c1", Status: "in_progress"},
				{Kind: "tool_call_update", ToolCallID: "c1", Status: "failed", Content: "boom"},
			},
		},
		{
			name: "complete flushes unfinished calls defensively",
			invoke: func(t *testing.T, h stream.Handler) {
				t.Helper()
				if err := h.OnToolCall(t.Context(), toolCallNamed("web_search")); err != nil {
					t.Errorf("OnToolCall error: %v", err)
				}
				if err := h.OnComplete(t.Context()); err != nil {
					t.Errorf("OnComplete error: %v", err)
				}
			},
			want: []acp.NotifyEvent{
				{Kind: "tool_call", ToolCallID: "call-1", Title: "web_search", ToolKind: "search", Status: "pending", RawInput: []byte("{}")},
				{Kind: "tool_call_update", ToolCallID: "call-1", Status: "completed"},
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

			if len(rec.events) != len(tt.want) {
				t.Fatalf("notify events = %+v, want %+v", rec.events, tt.want)
			}

			for i, got := range rec.events {
				want := tt.want[i]
				if got.Kind != want.Kind || got.Text != want.Text || got.ToolCallID != want.ToolCallID ||
					got.Title != want.Title || got.ToolKind != want.ToolKind || got.Status != want.Status ||
					string(got.RawInput) != string(want.RawInput) || got.Content != want.Content ||
					!slices.Equal(got.Locations, want.Locations) {
					t.Errorf("event %d = %+v, want %+v", i, got, want)
				}
			}
		})
	}
}

func TestNotifyHandlerNilCallback(t *testing.T) {
	t.Parallel()

	h := newNotifyHandler(nil)
	lh := lifecycle(t, h)

	if err := h.OnContent(t.Context(), "text"); err != nil {
		t.Errorf("OnContent error: %v", err)
	}
	if err := h.OnReasoning(t.Context(), "thought"); err != nil {
		t.Errorf("OnReasoning error: %v", err)
	}
	if err := h.OnToolCall(t.Context(), openai.ToolCall{}); err != nil {
		t.Errorf("OnToolCall error: %v", err)
	}
	lh.OnToolStart(t.Context(), openai.ToolCall{}, stream.ToolStartExecute)
	lh.OnToolFinish(t.Context(), openai.ToolCall{}, "", nil)
	if err := h.OnComplete(t.Context()); err != nil {
		t.Errorf("OnComplete error: %v", err)
	}
	h.OnError(t.Context(), errors.New("boom"))
}

func TestToolKind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tool string
		want string
	}{
		{name: "file read", tool: "file_read", want: "read"},
		{name: "file write", tool: "file_write", want: "edit"},
		{name: "edit", tool: "edit", want: "edit"},
		{name: "exec", tool: "exec", want: "execute"},
		{name: "grep", tool: "system_grep", want: "search"},
		{name: "gopls search", tool: "gopls_go_search", want: "search"},
		{name: "web search", tool: "web_search", want: "search"},
		{name: "web fetch", tool: "web_fetch", want: "fetch"},
		{name: "github repo", tool: "github_repo", want: "fetch"},
		{name: "jira get", tool: "jira_task_get", want: "fetch"},
		{name: "cve", tool: "cve", want: "fetch"},
		{name: "sub agent", tool: "agent_review", want: "think"},
		{name: "flow", tool: "flow_go_dev_feature", want: "think"},
		{name: "unknown", tool: "my_custom_tool", want: "other"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := toolKind(tt.tool); got != tt.want {
				t.Errorf("toolKind(%q) = %q, want %q", tt.tool, got, tt.want)
			}
		})
	}
}

func TestToolLocations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args string
		want []string
	}{
		{name: "empty args", args: "", want: nil},
		{name: "invalid json", args: "{oops", want: nil},
		{name: "no path fields", args: `{"query":"x"}`, want: nil},
		{name: "filename", args: `{"filename":"a.md"}`, want: []string{"a.md"}},
		{name: "path", args: `{"path":"/tmp/x"}`, want: []string{"/tmp/x"}},
		{name: "file", args: `{"file":"main.go"}`, want: []string{"main.go"}},
		{name: "non-string path ignored", args: `{"path":42}`, want: nil},
		{name: "empty path ignored", args: `{"path":""}`, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := toolLocations(tt.args); !slices.Equal(got, tt.want) {
				t.Errorf("toolLocations(%q) = %v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

func TestToolOutputText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		output string
		err    error
		want   string
	}{
		{name: "ok response extracts result", output: `{"status":"OK","result":"body"}`, want: "body"},
		{name: "error response reports status", output: `{"status":"validation_failed","errors":{"id":"required"}}`, want: "error (validation_failed): id: required"},
		{name: "plain text forwarded", output: "agent answer", want: "agent answer"},
		{name: "execution error wins", output: `{"status":"OK","result":"body"}`, err: errors.New("boom"), want: "boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := toolOutputText(tt.output, tt.err); got != tt.want {
				t.Errorf("toolOutputText = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTruncateOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		size      int
		truncated bool
	}{
		{name: "small output untouched", size: 100, truncated: false},
		{name: "huge output truncated", size: maxToolOutputBytes + 1, truncated: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := truncateOutput(strings.Repeat("x", tt.size))
			if tt.truncated {
				if !strings.HasSuffix(got, "... (output truncated)") {
					t.Error("expected truncation marker")
				}
			} else if len(got) != tt.size {
				t.Errorf("output length = %d, want %d", len(got), tt.size)
			}
		})
	}
}
