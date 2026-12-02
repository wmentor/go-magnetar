package stream

import (
	"context"
	"testing"

	"github.com/sashabaranov/go-openai"
)

// mockHandler is a test implementation of Handler.
type mockHandler struct {
	contentChunks []string
	toolCalls     []openai.ToolCall
	completed     bool
	lastError     error
}

func (m *mockHandler) OnContent(ctx context.Context, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.contentChunks = append(m.contentChunks, content)
	return nil
}

func (m *mockHandler) OnReasoning(ctx context.Context, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// No-op for testing
	return nil
}

func (m *mockHandler) OnToolCall(ctx context.Context, toolCall openai.ToolCall) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.toolCalls = append(m.toolCalls, toolCall)
	return nil
}

func (m *mockHandler) OnComplete(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.completed = true
	return nil
}

func (m *mockHandler) OnError(ctx context.Context, err error) {
	m.lastError = err
}

func TestHandler_Interface(t *testing.T) {
	t.Parallel()

	handler := &mockHandler{}

	// Test OnContent
	err := handler.OnContent(context.Background(), "Hello")
	if err != nil {
		t.Errorf("OnContent failed: %v", err)
	}
	if len(handler.contentChunks) != 1 || handler.contentChunks[0] != "Hello" {
		t.Errorf("Expected content chunk 'Hello', got %v", handler.contentChunks)
	}

	// Test OnToolCall
	toolCall := openai.ToolCall{
		ID: "test-tool-1",
		Function: openai.FunctionCall{
			Name:      "test_tool",
			Arguments: `{"arg": "value"}`,
		},
	}
	err = handler.OnToolCall(context.Background(), toolCall)
	if err != nil {
		t.Errorf("OnToolCall failed: %v", err)
	}
	if len(handler.toolCalls) != 1 || handler.toolCalls[0].ID != "test-tool-1" {
		t.Errorf("Expected tool call with ID 'test-tool-1', got %v", handler.toolCalls)
	}

	// Test OnComplete
	err = handler.OnComplete(context.Background())
	if err != nil {
		t.Errorf("OnComplete failed: %v", err)
	}
	if !handler.completed {
		t.Error("Expected completed to be true")
	}
}

func TestHandler_ContextCancellation(t *testing.T) {
	t.Parallel()

	handler := &mockHandler{}
	ctx, cancel := context.WithCancel(context.Background())

	// Cancel context
	cancel()

	// Test that handlers respect context cancellation
	err := handler.OnContent(ctx, "test")
	if err == nil {
		t.Error("Expected error from OnContent with cancelled context")
	}

	err = handler.OnToolCall(ctx, openai.ToolCall{})
	if err == nil {
		t.Error("Expected error from OnToolCall with cancelled context")
	}

	err = handler.OnComplete(ctx)
	if err == nil {
		t.Error("Expected error from OnComplete with cancelled context")
	}
}

// Ensure mockHandler implements Handler
var _ Handler = (*mockHandler)(nil)
