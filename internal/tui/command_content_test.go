package tui

import (
	"testing"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func TestHandleCommandWithContent(t *testing.T) {
	t.Parallel()

	// Test that sendResultMsg can carry content
	msg := sendResultMsg{
		answer:  "stdout output",
		content: "content for agent",
		clear:   false,
	}

	if msg.answer != "stdout output" {
		t.Errorf("Expected answer to be 'stdout output', got '%s'", msg.answer)
	}

	if msg.content != "content for agent" {
		t.Errorf("Expected content to be 'content for agent', got '%s'", msg.content)
	}
}

func TestChatCommandResponseContent(t *testing.T) {
	t.Parallel()

	// Test that ChatCommandResponse can have both Stdout and Content
	resp := &plugin.ChatCommandResponse{
		Stdout:  "User visible output",
		Content: "Content for agent processing",
	}

	if resp.Stdout != "User visible output" {
		t.Errorf("Expected Stdout to be 'User visible output', got '%s'", resp.Stdout)
	}

	if resp.Content != "Content for agent processing" {
		t.Errorf("Expected Content to be 'Content for agent processing', got '%s'", resp.Content)
	}
}
