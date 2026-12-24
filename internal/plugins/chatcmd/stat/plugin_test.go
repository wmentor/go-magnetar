package statplugin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// fakeAgentHandle is a minimal plugin.AgentHandle for testing /stat.
type fakeAgentHandle struct {
	msgs []openai.ChatCompletionMessage
	cfg  *config.Config
}

func (f *fakeAgentHandle) Messages() []openai.ChatCompletionMessage     { return f.msgs }
func (f *fakeAgentHandle) FullMessages() []openai.ChatCompletionMessage { return f.msgs }
func (f *fakeAgentHandle) SetMessages(msgs []openai.ChatCompletionMessage) {
	f.msgs = msgs
}
func (f *fakeAgentHandle) Config() *config.Config                         { return f.cfg }
func (f *fakeAgentHandle) Reconfigure()                                   {}
func (f *fakeAgentHandle) Compact(ctx context.Context, _ ...string) error { return nil }
func (f *fakeAgentHandle) Reset()                                         {}
func (f *fakeAgentHandle) TokenUsage() (int, int, int) {
	return 0, 0, 0 // no real token usage in tests
}

func writeTestConfig(t *testing.T) *config.Config {
	t.Helper()
	yaml := `version: "1.0"
profile: default
profiles:
  default:
    llm:
      model: test-llm
rag:
  llm:
    model: test-embed
    vector_size: 512
`
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func sampleMessages() []openai.ChatCompletionMessage {
	return []openai.ChatCompletionMessage{
		{
			Role:    "system",
			Content: "You are a helpful assistant.",
			ToolCalls: []openai.ToolCall{
				{Function: openai.FunctionCall{Name: "search", Arguments: `{"q":"go"}`}},
			},
		},
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "world"},
	}
}

func TestCollectStatsAggregatesBytesAndTokens(t *testing.T) {
	t.Parallel()
	got := collectStats(sampleMessages(), "llm-x", "emb-y", 512, 4096, 100, 50, 150)
	if got.messages != 3 {
		t.Fatalf("messages = %d, want 3", got.messages)
	}
	if got.llmModel != "llm-x" || got.ragModel != "emb-y" || got.vectorSize != 512 {
		t.Fatalf("config fields not carried through: %+v", got)
	}
	if got.promptTokens != 100 || got.completionTokens != 50 || got.totalTokens != 150 {
		t.Fatalf("token usage = %d/%d/%d, want 100/50/150", got.promptTokens, got.completionTokens, got.totalTokens)
	}
	if got.contextSize != 4096 {
		t.Fatalf("contextSize = %d, want 4096", got.contextSize)
	}
	if got.contextPercent != 3 { // 150 * 100 / 4096 = 3
		t.Fatalf("contextPercent = %d, want 3", got.contextPercent)
	}
}

func TestFormatStatsMarkdownRendersTable(t *testing.T) {
	t.Parallel()

	// Test with actual token usage
	got := formatStatsMarkdown(contextStats{
		messages:         3,
		llmModel:         "llm-x",
		ragModel:         "emb-y",
		vectorSize:       512,
		contextSize:      4096,
		promptTokens:     100,
		completionTokens: 50,
		totalTokens:      150,
		contextPercent:   3,
	})
	for _, want := range []string{
		"## Context statistics",
		"| Metric | Value |",
		"| Messages | 3 |",
		"| Tokens | 150 / 4096 (3%) |",
		"| Prompt tokens | 100 |",
		"| Completion tokens | 50 |",
		"| LLM model | llm-x |",
		"| RAG model | emb-y |",
		"| Vector size | 512 |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown missing %q:\n%s", want, got)
		}
	}

	// Test without actual token usage (no token rows shown)
	got2 := formatStatsMarkdown(contextStats{
		messages:   3,
		llmModel:   "llm-x",
		ragModel:   "emb-y",
		vectorSize: 512,
	})
	if strings.Contains(got2, "| Tokens") {
		t.Errorf("should not show tokens when totalTokens is 0:\n%s", got2)
	}
}

func TestStatExecuteReturnsMarkdownToStdout(t *testing.T) {
	t.Parallel()
	hub := &statHub{}
	if err := (&Plugin{}).Init(nil, hub); err != nil {
		t.Fatal(err)
	}
	params := &plugin.ChatCommandInput{
		AgentHandler: &fakeAgentHandle{msgs: sampleMessages(), cfg: writeTestConfig(t)},
	}
	response, err := hub.command.Execute(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	if response == nil {
		t.Fatal("nil response")
	}
	for _, want := range []string{
		"## Context statistics",
		"| Messages | 3 |",
		"| LLM model | test-llm |",
		"| RAG model | test-embed |",
		"| Vector size | 512 |",
	} {
		if !strings.Contains(response.Stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, response.Stdout)
		}
	}
	if response.Content != "" || response.Exit {
		t.Fatalf("stat should only write to stdout: %+v", response)
	}
}

// statHub captures the registered chat command.
type statHub struct {
	plugin.Hub
	command plugin.ChatCommand
}

func (h *statHub) RegisterChatCommand(command plugin.ChatCommand) {
	h.command = command
}
