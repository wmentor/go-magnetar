package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
)

// trimTestPrinter is a no-op printer for TrimMessages tests.
type trimTestPrinter struct{}

func (trimTestPrinter) Error(string, ...any)            {}
func (trimTestPrinter) Warn(string, ...any)             {}
func (trimTestPrinter) Debug(string, ...any)            {}
func (trimTestPrinter) ToolCall(string, string, ...any) {}

// loadTrimTestConfig loads a config with the given profiles.default.llm.context value.
// A context value of 0 means the key is omitted (no context limit configured).
func loadTrimTestConfig(t *testing.T, contextTokens int) *config.Config {
	t.Helper()

	var sb strings.Builder
	sb.WriteString("version: \"1.0\"\nprofile: default\nprofiles:\n  default:\n    llm:\n")
	if contextTokens > 0 {
		fmt.Fprintf(&sb, "      context: %d\n", contextTokens)
	} else {
		sb.WriteString("      model: gpt-test\n")
	}

	cfgPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(cfgPath, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// trimTestText builds a plain text chat message.
func trimTestText(role, content string) openai.ChatCompletionMessage {
	return openai.ChatCompletionMessage{Role: role, Content: content}
}

// trimTestAssistantCalls builds an assistant message carrying tool calls.
func trimTestAssistantCalls(ids ...string) openai.ChatCompletionMessage {
	m := openai.ChatCompletionMessage{Role: openai.ChatMessageRoleAssistant, Content: "call"}
	for _, id := range ids {
		m.ToolCalls = append(m.ToolCalls, openai.ToolCall{
			ID:       id,
			Type:     openai.ToolTypeFunction,
			Function: openai.FunctionCall{Name: "test_tool", Arguments: `{}`},
		})
	}
	return m
}

// trimTestToolMsg builds a tool response message for the given call ID.
func trimTestToolMsg(id, content string) openai.ChatCompletionMessage {
	return openai.ChatCompletionMessage{Role: openai.ChatMessageRoleTool, Content: content, ToolCallID: id}
}

// assertNoOrphanTools verifies every role=tool message has a preceding
// assistant message containing its ToolCallID.
func assertNoOrphanTools(t *testing.T, messages []openai.ChatCompletionMessage) {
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

// TestDropDanglingToolCalls verifies that trailing incomplete tool-call
// chains (cancelled turns) are dropped while complete chains are preserved.
func TestDropDanglingToolCalls(t *testing.T) {
	t.Parallel()

	u := trimTestText(openai.ChatMessageRoleUser, "u")
	a := trimTestText(openai.ChatMessageRoleAssistant, "a")

	tests := []struct {
		name string
		in   []openai.ChatCompletionMessage
		want []openai.ChatCompletionMessage
	}{
		{
			name: "empty",
			in:   nil,
			want: nil,
		},
		{
			name: "plain history unchanged",
			in:   []openai.ChatCompletionMessage{u, a},
			want: []openai.ChatCompletionMessage{u, a},
		},
		{
			name: "complete chain preserved",
			in: []openai.ChatCompletionMessage{
				u, trimTestAssistantCalls("c1"), trimTestToolMsg("c1", "t1"), a,
			},
			want: []openai.ChatCompletionMessage{
				u, trimTestAssistantCalls("c1"), trimTestToolMsg("c1", "t1"), a,
			},
		},
		{
			name: "trailing assistant with calls and no responses dropped",
			in: []openai.ChatCompletionMessage{
				u, a, trimTestAssistantCalls("c1"),
			},
			want: []openai.ChatCompletionMessage{u, a},
		},
		{
			name: "trailing partially answered chain dropped whole",
			in: []openai.ChatCompletionMessage{
				u, trimTestAssistantCalls("c1", "c2"), trimTestToolMsg("c1", "t1"),
			},
			want: []openai.ChatCompletionMessage{u},
		},
		{
			name: "complete chain kept while later incomplete dropped",
			in: []openai.ChatCompletionMessage{
				u,
				trimTestAssistantCalls("c1"), trimTestToolMsg("c1", "t1"),
				trimTestAssistantCalls("c2"),
			},
			want: []openai.ChatCompletionMessage{
				u, trimTestAssistantCalls("c1"), trimTestToolMsg("c1", "t1"),
			},
		},
		{
			name: "incomplete chain behind a complete one is preserved",
			// Real agent loops always answer every call (even skipped ones),
			// so an unanswered assistant followed by another complete chain
			// cannot occur; only trailing incomplete chains are dropped.
			in: []openai.ChatCompletionMessage{
				u,
				trimTestAssistantCalls("c1"),
				trimTestAssistantCalls("c2"), trimTestToolMsg("c2", "t2"),
			},
			want: []openai.ChatCompletionMessage{
				u,
				trimTestAssistantCalls("c1"),
				trimTestAssistantCalls("c2"), trimTestToolMsg("c2", "t2"),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := dropDanglingToolCalls(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("dropDanglingToolCalls() mismatch\n got: %+v\nwant: %+v", got, tt.want)
			}
		})
	}
}

// TestTrimMessagesToolChainBoundary verifies that context trimming never
// leaves orphan role=tool messages whose assistant tool_calls message was
// dropped by the token budget.
func TestTrimMessagesToolChainBoundary(t *testing.T) {
	t.Parallel()

	sys := trimTestText(openai.ChatMessageRoleSystem, "sys")
	// bigUser costs ~251 tokens, small messages ~2 tokens each.
	bigUser := trimTestText(openai.ChatMessageRoleUser, strings.Repeat("x", 1000))

	tests := []struct {
		name          string
		contextTokens int
		messages      []openai.ChatCompletionMessage
		want          []openai.ChatCompletionMessage
	}{
		{
			name:          "orphan leading tool responses dropped",
			contextTokens: 8,
			// Budget (8 - 1 for sys = 7) keeps [t1(3), u2(2)] but drops
			// a-calls (~8) → t1 is an orphan and must be stripped.
			messages: []openai.ChatCompletionMessage{
				sys, bigUser,
				trimTestAssistantCalls("call-1"),
				trimTestToolMsg("call-1", "t1"),
				trimTestText(openai.ChatMessageRoleUser, "u2"),
			},
			want: []openai.ChatCompletionMessage{
				sys,
				trimTestText(openai.ChatMessageRoleUser, "u2"),
			},
		},
		{
			name:          "assistant with tool calls and responses kept together",
			contextTokens: 20,
			messages: []openai.ChatCompletionMessage{
				sys, bigUser,
				trimTestAssistantCalls("call-1"),
				trimTestToolMsg("call-1", "t1"),
				trimTestText(openai.ChatMessageRoleUser, "u2"),
			},
			want: []openai.ChatCompletionMessage{
				sys,
				trimTestAssistantCalls("call-1"),
				trimTestToolMsg("call-1", "t1"),
				trimTestText(openai.ChatMessageRoleUser, "u2"),
			},
		},
		{
			name:          "multiple orphan tool responses stripped",
			contextTokens: 9,
			messages: []openai.ChatCompletionMessage{
				sys, bigUser,
				trimTestAssistantCalls("call-1", "call-2"),
				trimTestToolMsg("call-1", "t1"),
				trimTestToolMsg("call-2", "t2"),
				trimTestText(openai.ChatMessageRoleUser, "u2"),
			},
			want: []openai.ChatCompletionMessage{
				sys,
				trimTestText(openai.ChatMessageRoleUser, "u2"),
			},
		},
		{
			name:          "no llm context leaves messages unchanged",
			contextTokens: 0,
			messages: []openai.ChatCompletionMessage{
				sys, bigUser,
				trimTestAssistantCalls("call-1"),
				trimTestToolMsg("call-1", "t1"),
			},
			want: []openai.ChatCompletionMessage{
				sys, bigUser,
				trimTestAssistantCalls("call-1"),
				trimTestToolMsg("call-1", "t1"),
			},
		},
		{
			name:          "system message always preserved",
			contextTokens: 2,
			messages: []openai.ChatCompletionMessage{
				sys, bigUser,
				trimTestText(openai.ChatMessageRoleUser, "u2"),
			},
			want: []openai.ChatCompletionMessage{sys},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := loadTrimTestConfig(t, tt.contextTokens)
			a := NewBaseAgent(&AgentConfig{
				Config:    cfg,
				Messages:  tt.messages,
				Printer:   trimTestPrinter{},
				LogPrefix: "agent",
			})

			got := a.TrimMessages(0)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("TrimMessages() mismatch\n got: %+v\nwant: %+v", got, tt.want)
			}
			assertNoOrphanTools(t, got)
		})
	}
}
