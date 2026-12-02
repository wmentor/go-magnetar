package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/stream"
)

// mockStreamHandler is a test implementation of stream.Handler.
type mockStreamHandler struct {
	contentChunks []string
	toolCalls     []openai.ToolCall
	completed     bool
	lastError     error
}

func (m *mockStreamHandler) OnContent(ctx context.Context, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.contentChunks = append(m.contentChunks, content)
	return nil
}

func (m *mockStreamHandler) OnReasoning(ctx context.Context, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (m *mockStreamHandler) OnToolCall(ctx context.Context, toolCall openai.ToolCall) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.toolCalls = append(m.toolCalls, toolCall)
	return nil
}

func (m *mockStreamHandler) OnComplete(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.completed = true
	return nil
}

func (m *mockStreamHandler) OnError(ctx context.Context, err error) {
	m.lastError = err
}

func TestStreamHandler_Interface(t *testing.T) {
	t.Parallel()

	handler := &mockStreamHandler{}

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

	// Test OnError
	testErr := errors.New("test error")
	handler.OnError(context.Background(), testErr)
	if handler.lastError != testErr {
		t.Errorf("Expected error %v, got %v", testErr, handler.lastError)
	}
}

func TestStreamHandler_ContextCancellation(t *testing.T) {
	t.Parallel()

	handler := &mockStreamHandler{}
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

// Ensure mockStreamHandler implements stream.Handler
var _ stream.Handler = (*mockStreamHandler)(nil)
