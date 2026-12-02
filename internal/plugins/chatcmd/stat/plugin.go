package statplugin

import (
	"context"
	"fmt"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/http/requester"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tools/file/edit"
	"github.com/wmentor/go-magnetar/internal/tools/file/write"
)

func init() {
	plugin.Register("chatcmd.stat", &Plugin{})
}

// Plugin registers the /stat chat command.
type Plugin struct{}

func (p *Plugin) Init(_ *plugin.State, hub plugin.Hub) error {
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name: "stat",
		Help: "Print context statistics (messages, tokens, bytes, models).",
		Execute: func(_ context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
			msgs := params.AgentHandler.Messages()
			cfg := params.AgentHandler.Config()
			promptTokens, completionTokens, totalTokens := params.AgentHandler.TokenUsage()
			stats := collectStats(
				msgs,
				cfg.ProfileParamString("llm.model"),
				cfg.String("rag.llm.model"),
				cfg.Int("rag.llm.vector_size"),
				cfg.ProfileParamInt("llm.context"),
				promptTokens,
				completionTokens,
				totalTokens,
			)
			return &plugin.ChatCommandResponse{Stdout: formatStatsMarkdown(stats)}, nil
		},
	})
	return nil
}

// contextStats aggregates context usage numbers for rendering.
type contextStats struct {
	messages          int
	llmModel          string
	ragModel          string
	vectorSize        int
	contextSize       int
	promptTokens      int
	completionTokens  int
	totalTokens       int
	contextPercent    int
	totalRequests     int64
	chatRequests      int64
	embeddingRequests int64
	failedRequests    int64
	fileRead          int64
	fileEdit          int64
	fileWrite         int64
}

// collectStats computes context statistics from the conversation history and
// the effective configuration. It performs no I/O.
func collectStats(msgs []openai.ChatCompletionMessage, llmModel, ragModel string, vectorSize, contextSize,
	promptTokens, completionTokens, totalTokens int,
) contextStats {
	// Calculate context usage percentage
	contextPercent := 0
	if contextSize > 0 && totalTokens > 0 {
		contextPercent = (totalTokens * 100) / contextSize
	}

	return contextStats{
		messages:          len(msgs),
		llmModel:          llmModel,
		ragModel:          ragModel,
		vectorSize:        vectorSize,
		contextSize:       contextSize,
		promptTokens:      promptTokens,
		completionTokens:  completionTokens,
		totalTokens:       totalTokens,
		contextPercent:    contextPercent,
		totalRequests:     requester.GetTotalRequests(),
		chatRequests:      requester.GetChatCompletionsRequests(),
		embeddingRequests: requester.GetEmbeddingRequests(),
		failedRequests:    requester.GetFailedRequests(),
		fileRead:          tools.GetReadStat(),
		fileEdit:          edit.GetEditStat(),
		fileWrite:         write.GetWriteStat(),
	}
}

// formatStatsMarkdown renders context statistics as a Markdown table so the
// chat agent's standard rendering pipeline displays it like other commands.
func formatStatsMarkdown(s contextStats) string {
	var sb strings.Builder
	sb.WriteString("## Context statistics\n\n")
	sb.WriteString("| Metric | Value |\n")
	sb.WriteString("|---|---|\n")
	fmt.Fprintf(&sb, "| Messages | %d |\n", s.messages)

	// Show token usage with real data if available
	if s.totalTokens > 0 {
		if s.contextSize > 0 {
			fmt.Fprintf(&sb, "| Tokens | %d / %d (%d%%) |\n", s.totalTokens, s.contextSize, s.contextPercent)
		} else {
			fmt.Fprintf(&sb, "| Tokens | %d |\n", s.totalTokens)
		}
		fmt.Fprintf(&sb, "| Prompt tokens | %d |\n", s.promptTokens)
		fmt.Fprintf(&sb, "| Completion tokens | %d |\n", s.completionTokens)
	}

	fmt.Fprintf(&sb, "| LLM model | %s |\n", s.llmModel)
	fmt.Fprintf(&sb, "| RAG model | %s |\n", s.ragModel)
	fmt.Fprintf(&sb, "| Vector size | %d |\n", s.vectorSize)
	fmt.Fprintf(&sb, "| HTTP total requests | %d |\n", s.totalRequests)
	fmt.Fprintf(&sb, "| HTTP chat completions | %d |\n", s.chatRequests)
	fmt.Fprintf(&sb, "| HTTP embeddings | %d |\n", s.embeddingRequests)
	fmt.Fprintf(&sb, "| HTTP failed requests | %d |\n", s.failedRequests)
	fmt.Fprintf(&sb, "| File read | %d |\n", s.fileRead)
	fmt.Fprintf(&sb, "| File edit | %d |\n", s.fileEdit)
	fmt.Fprintf(&sb, "| File write | %d |\n", s.fileWrite)
	return sb.String()
}
