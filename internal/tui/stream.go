package tui

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/stream"
)

// tuiStreamHandler implements stream.Handler for TUI streaming.
// It sends Bubble Tea messages to update the UI in real-time.
type tuiStreamHandler struct {
	program *tea.Program
}

// newTUIStreamHandler creates a new TUI stream handler.
func newTUIStreamHandler(program *tea.Program) stream.Handler {
	return &tuiStreamHandler{program: program}
}

// OnContent is called when a new text chunk is received from the LLM.
func (h *tuiStreamHandler) OnContent(ctx context.Context, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	h.program.Send(streamContentMsg{content: content})
	return nil
}

// OnReasoning is called when reasoning/thinking content is received.
func (h *tuiStreamHandler) OnReasoning(ctx context.Context, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(content) != "" {
		h.program.Send(streamReasoningMsg{content: content})
	}
	return nil
}

// OnToolCall is called when a tool call is fully received.
// Tool calls are logged by the tool itself via printer.ToolCall,
// so we don't need to display them here to avoid duplication.
// We send a message to finalize any active reasoning block.
func (h *tuiStreamHandler) OnToolCall(ctx context.Context, toolCall openai.ToolCall) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	h.program.Send(streamToolCallMsg{})
	return nil
}

// OnComplete is called when streaming completes successfully.
func (h *tuiStreamHandler) OnComplete(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	h.program.Send(streamCompleteMsg{})
	return nil
}

// OnError is called when an error occurs during streaming.
func (h *tuiStreamHandler) OnError(ctx context.Context, err error) {
	h.program.Send(streamErrorMsg{err: err})
}

// streamContentMsg is sent when new text content is received.
type streamContentMsg struct {
	content string
}

// streamReasoningMsg is sent when reasoning/thinking content is received.
type streamReasoningMsg struct {
	content string
}

// streamToolCallMsg is sent when a tool call is received (used to finalize reasoning blocks).
type streamToolCallMsg struct{}

// streamCompleteMsg is sent when streaming completes.
type streamCompleteMsg struct{}

// streamErrorMsg is sent when an error occurs during streaming.
type streamErrorMsg struct {
	err error
}
