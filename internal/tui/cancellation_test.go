package tui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// mockAgent is a mock agent for testing cancellation.
type mockAgent struct {
	mu                sync.Mutex
	askCalled         bool
	handleCmdCalled   bool
	cancelBeforeReply bool
}

func (m *mockAgent) Ask(ctx context.Context, state *plugin.State, input string) (string, error) {
	m.mu.Lock()
	m.askCalled = true
	m.mu.Unlock()

	// Simulate a long-running operation that checks for cancellation
	select {
	case <-ctx.Done():
		m.mu.Lock()
		m.cancelBeforeReply = true
		m.mu.Unlock()
		return "", ctx.Err()
	case <-time.After(5 * time.Second):
		return "response", nil
	}
}

func (m *mockAgent) AskWithMessages(ctx context.Context, state *plugin.State, messages []openai.ChatCompletionMessage) (string, error) {
	m.mu.Lock()
	m.askCalled = true
	m.mu.Unlock()

	// Simulate a long-running operation that checks for cancellation
	select {
	case <-ctx.Done():
		m.mu.Lock()
		m.cancelBeforeReply = true
		m.mu.Unlock()
		return "", ctx.Err()
	case <-time.After(5 * time.Second):
		return "response", nil
	}
}

func (m *mockAgent) HandleCommand(ctx context.Context, line string, commands []plugin.ChatCommand, state *plugin.State) (*plugin.ChatCommandResponse, error) {
	m.mu.Lock()
	m.handleCmdCalled = true
	m.mu.Unlock()

	// Simulate a long-running operation that checks for cancellation
	select {
	case <-ctx.Done():
		m.mu.Lock()
		m.cancelBeforeReply = true
		m.mu.Unlock()
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return &plugin.ChatCommandResponse{Stdout: "command output"}, nil
	}
}

func (m *mockAgent) FormatTokenUsage() string {
	return ""
}

func (m *mockAgent) FormatTotalGeneratedTokens() string {
	return ""
}

func (m *mockAgent) wasAskCalled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.askCalled
}

func (m *mockAgent) wasHandleCmdCalled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.handleCmdCalled
}

func (m *mockAgent) wasCancelledBeforeReply() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cancelBeforeReply
}

func TestCancellationViaEsc(t *testing.T) {
	t.Parallel()

	// Create a model with mock agent
	agent := &mockAgent{}
	m := &model{
		agent:  agent,
		state:  &plugin.State{},
		blocks: make([]block, 0),
		width:  80,
	}

	// Start a send operation
	cmd := m.startSend("test input")

	// Run the command in a goroutine
	done := make(chan bool)
	go func() {
		cmd()
		done <- true
	}()

	// Wait a bit for the operation to start
	time.Sleep(50 * time.Millisecond)

	// Verify that cancelFunc is set
	m.cancelMu.Lock()
	cancelFuncSet := m.cancelFunc != nil
	m.cancelMu.Unlock()

	if !cancelFuncSet {
		t.Error("cancelFunc should be set after startSend")
	}

	// Cancel the operation (simulating Esc press)
	m.cancelMu.Lock()
	if m.cancelFunc != nil {
		m.cancelFunc()
	}
	m.cancelMu.Unlock()

	// Wait for the operation to complete
	select {
	case <-done:
		// Good, operation completed
	case <-time.After(2 * time.Second):
		t.Error("Operation should have been cancelled within 2 seconds")
	}

	// Verify that the agent detected cancellation
	if !agent.wasAskCalled() {
		t.Error("Ask should have been called")
	}
	if !agent.wasCancelledBeforeReply() {
		t.Error("Agent should have detected cancellation before replying")
	}

	// Verify that cancelFunc is cleared
	m.cancelMu.Lock()
	cancelFuncCleared := m.cancelFunc == nil
	m.cancelMu.Unlock()

	if !cancelFuncCleared {
		t.Error("cancelFunc should be cleared after operation completes")
	}
}

func TestHandleCommandCancellation(t *testing.T) {
	t.Parallel()

	// Create a model with mock agent
	agent := &mockAgent{}
	m := &model{
		agent:  agent,
		state:  &plugin.State{},
		blocks: make([]block, 0),
		width:  80,
	}

	// Start a handleCommand operation
	cmd := m.handleCommand("/test")

	// Run the command in a goroutine
	done := make(chan bool)
	go func() {
		cmd()
		done <- true
	}()

	// Wait a bit for the operation to start
	time.Sleep(50 * time.Millisecond)

	// Verify that cancelFunc is set
	m.cancelMu.Lock()
	cancelFuncSet := m.cancelFunc != nil
	m.cancelMu.Unlock()

	if !cancelFuncSet {
		t.Error("cancelFunc should be set after handleCommand")
	}

	// Cancel the operation (simulating Esc press)
	m.cancelMu.Lock()
	if m.cancelFunc != nil {
		m.cancelFunc()
	}
	m.cancelMu.Unlock()

	// Wait for the operation to complete
	select {
	case <-done:
		// Good, operation completed
	case <-time.After(2 * time.Second):
		t.Error("Operation should have been cancelled within 2 seconds")
	}

	// Verify that the agent detected cancellation
	if !agent.wasHandleCmdCalled() {
		t.Error("HandleCommand should have been called")
	}
	if !agent.wasCancelledBeforeReply() {
		t.Error("Agent should have detected cancellation before replying")
	}

	// Verify that cancelFunc is cleared
	m.cancelMu.Lock()
	cancelFuncCleared := m.cancelFunc == nil
	m.cancelMu.Unlock()

	if !cancelFuncCleared {
		t.Error("cancelFunc should be cleared after operation completes")
	}
}

func TestShellCommandCancellation(t *testing.T) {
	t.Parallel()

	// Create a minimal model for testing
	m := &model{
		state:  &plugin.State{},
		blocks: make([]block, 0),
		width:  80,
	}

	// Start a long-running shell command (sleep 10)
	cmd := m.handleShellCommand("sleep 10")

	// Run the command in a goroutine
	done := make(chan bool)
	go func() {
		cmd()
		done <- true
	}()

	// Wait a bit for the command to start
	time.Sleep(100 * time.Millisecond)

	// Verify that cancelFunc is set
	m.cancelMu.Lock()
	cancelFuncSet := m.cancelFunc != nil
	m.cancelMu.Unlock()

	if !cancelFuncSet {
		t.Error("cancelFunc should be set after handleShellCommand")
	}

	// Cancel the operation (simulating Esc press)
	m.cancelMu.Lock()
	if m.cancelFunc != nil {
		m.cancelFunc()
	}
	m.cancelMu.Unlock()

	// Wait for the operation to complete
	select {
	case <-done:
		// Good, operation completed
	case <-time.After(2 * time.Second):
		t.Error("Shell command should have been cancelled within 2 seconds")
	}

	// Verify that cancelFunc is cleared
	m.cancelMu.Lock()
	cancelFuncCleared := m.cancelFunc == nil
	m.cancelMu.Unlock()

	if !cancelFuncCleared {
		t.Error("cancelFunc should be cleared after shell command completes")
	}
}

func TestShellCommandCancellationWithChildProcesses(t *testing.T) {
	t.Parallel()

	// Create a minimal model for testing
	m := &model{
		state:  &plugin.State{},
		blocks: make([]block, 0),
		width:  80,
	}

	// Start a command that spawns child processes
	cmd := m.handleShellCommand("sh -c 'sleep 10 & sleep 10 & wait'")

	// Run the command in a goroutine
	done := make(chan bool)
	go func() {
		cmd()
		done <- true
	}()

	// Wait a bit for the command to start
	time.Sleep(200 * time.Millisecond)

	// Cancel the operation (simulating Esc press)
	m.cancelMu.Lock()
	if m.cancelFunc != nil {
		m.cancelFunc()
	}
	m.cancelMu.Unlock()

	// Wait for the operation to complete
	select {
	case <-done:
		// Good, operation completed
	case <-time.After(2 * time.Second):
		t.Error("Shell command with child processes should have been cancelled within 2 seconds")
	}
}
