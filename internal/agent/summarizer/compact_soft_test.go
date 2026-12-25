package summarizer

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/sashabaranov/go-openai"
)

// softTestMsg builds a plain text chat message for boundary tests.
func softTestMsg(role, content string) openai.ChatCompletionMessage {
	return openai.ChatCompletionMessage{Role: role, Content: content}
}

// softTestAssistantCalls builds an assistant message carrying tool calls.
func softTestAssistantCalls(ids ...string) openai.ChatCompletionMessage {
	m := openai.ChatCompletionMessage{Role: openai.ChatMessageRoleAssistant, Content: "calling tools"}
	for _, id := range ids {
		m.ToolCalls = append(m.ToolCalls, openai.ToolCall{
			ID:       id,
			Type:     openai.ToolTypeFunction,
			Function: openai.FunctionCall{Name: "test_tool", Arguments: `{}`},
		})
	}
	return m
}

// softTestToolMsg builds a tool response message for the given call ID.
func softTestToolMsg(id, content string) openai.ChatCompletionMessage {
	return openai.ChatCompletionMessage{Role: openai.ChatMessageRoleTool, Content: content, ToolCallID: id}
}

// assertNoOrphanToolMessages verifies that every role=tool message in the
// result has a preceding assistant message containing its ToolCallID.
func assertNoOrphanToolMessages(t *testing.T, messages []openai.ChatCompletionMessage) {
	t.Helper()

	seen := make(map[string]bool)
	for i, m := range messages {
		switch m.Role {
		case openai.ChatMessageRoleAssistant:
			for _, tc := range m.ToolCalls {
				seen[tc.ID] = true
			}
		case openai.ChatMessageRoleTool:
			if !seen[m.ToolCallID] {
				t.Errorf("orphan tool message at index %d: ToolCallID %q has no preceding assistant tool_calls message", i, m.ToolCallID)
			}
		}
	}
}

// TestCompactSoftBoundaryAlignment verifies that the soft-mode cut point is
// aligned left so an assistant tool_calls message is never separated from its
// tool responses by the head/tail boundary.
func TestCompactSoftBoundaryAlignment(t *testing.T) {
	t.Parallel()

	sys := softTestMsg(openai.ChatMessageRoleSystem, "sys")
	summary := softTestMsg(openai.ChatMessageRoleAssistant, "condensed summary")

	tests := []struct {
		name     string
		saveTail int
		messages []openai.ChatCompletionMessage
		want     []openai.ChatCompletionMessage
		wantCall bool // whether an LLM summarization call is expected
	}{
		{
			name:     "cut lands on a tool response moves boundary left",
			saveTail: 2,
			// rest: [u1, a-calls, t1, u2] — initial cut=2 lands on t1.
			messages: []openai.ChatCompletionMessage{
				sys,
				softTestMsg(openai.ChatMessageRoleUser, "u1"),
				softTestAssistantCalls("call-1"),
				softTestToolMsg("call-1", "t1"),
				softTestMsg(openai.ChatMessageRoleUser, "u2"),
			},
			want: []openai.ChatCompletionMessage{
				sys, summary,
				softTestAssistantCalls("call-1"),
				softTestToolMsg("call-1", "t1"),
				softTestMsg(openai.ChatMessageRoleUser, "u2"),
			},
			wantCall: true,
		},
		{
			name:     "cut right after assistant with tool calls moves assistant into tail",
			saveTail: 1,
			// rest: [u1, a-calls, t1] — initial cut=2 lands right after a-calls.
			messages: []openai.ChatCompletionMessage{
				sys,
				softTestMsg(openai.ChatMessageRoleUser, "u1"),
				softTestAssistantCalls("call-1"),
				softTestToolMsg("call-1", "t1"),
			},
			want: []openai.ChatCompletionMessage{
				sys, summary,
				softTestAssistantCalls("call-1"),
				softTestToolMsg("call-1", "t1"),
			},
			wantCall: true,
		},
		{
			name:     "chain longer than save tail is preserved whole",
			saveTail: 1,
			// rest: [u1, u2, a-calls(2), t1, t2] — initial cut=4 lands on t2;
			// alignment walks left over t2, t1 and the assistant message.
			messages: []openai.ChatCompletionMessage{
				sys,
				softTestMsg(openai.ChatMessageRoleUser, "u1"),
				softTestMsg(openai.ChatMessageRoleUser, "u2"),
				softTestAssistantCalls("call-1", "call-2"),
				softTestToolMsg("call-1", "t1"),
				softTestToolMsg("call-2", "t2"),
			},
			want: []openai.ChatCompletionMessage{
				sys, summary,
				softTestAssistantCalls("call-1", "call-2"),
				softTestToolMsg("call-1", "t1"),
				softTestToolMsg("call-2", "t2"),
			},
			wantCall: true,
		},
		{
			name:     "alignment consumes entire history is a no-op",
			saveTail: 1,
			// rest: [a-calls, t1, t2] — alignment reaches cut=0, nothing to summarize.
			messages: []openai.ChatCompletionMessage{
				sys,
				softTestAssistantCalls("call-1", "call-2"),
				softTestToolMsg("call-1", "t1"),
				softTestToolMsg("call-2", "t2"),
			},
			want: []openai.ChatCompletionMessage{
				sys,
				softTestAssistantCalls("call-1", "call-2"),
				softTestToolMsg("call-1", "t1"),
				softTestToolMsg("call-2", "t2"),
			},
			wantCall: false,
		},
		{
			name:     "plain text history unaffected",
			saveTail: 2,
			messages: []openai.ChatCompletionMessage{
				sys,
				softTestMsg(openai.ChatMessageRoleUser, "u1"),
				softTestMsg(openai.ChatMessageRoleAssistant, "a1"),
				softTestMsg(openai.ChatMessageRoleUser, "u2"),
				softTestMsg(openai.ChatMessageRoleAssistant, "a2"),
			},
			want: []openai.ChatCompletionMessage{
				sys, summary,
				softTestMsg(openai.ChatMessageRoleUser, "u2"),
				softTestMsg(openai.ChatMessageRoleAssistant, "a2"),
			},
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Each subtest gets its own server and call counter: a shared
			// counter races with parallel subtests (a call from another
			// subtest could land between the before/after snapshots).
			var calls atomic.Int64

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"condensed summary"}}]}`)
			}))
			t.Cleanup(srv.Close)

			yaml := fmt.Sprintf("profile: default\nprofiles:\n  default:\n    llm:\n      base_url: %q\n      api_key: test\n      model: gpt-test\ncompact:\n  mode: soft\n  save_tail: %d\n", srv.URL, tt.saveTail)
			cfg := loadTestConfig(t, yaml)
			s := New(cfg, nil, nil)

			got, err := s.Compact(context.Background(), tt.messages)
			if err != nil {
				t.Fatalf("Compact() error = %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Compact() layout mismatch\n got: %+v\nwant: %+v", got, tt.want)
			}
			assertNoOrphanToolMessages(t, got)

			if called := calls.Load() > 0; called != tt.wantCall {
				t.Errorf("LLM call made = %v, want %v", called, tt.wantCall)
			}
		})
	}
}
