package flowrestorecmdplugin

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

type mockHub struct {
	commands []plugin.ChatCommand
}

func (h *mockHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	h.commands = append(h.commands, cmd)
}

func (h *mockHub) RegisterPreprocessor(fn plugin.PreprocessorFunc) {}

func (h *mockHub) Go(f func(ctx context.Context)) {}

func (h *mockHub) Stop() {}

type mockFlowStore struct {
	restoreCalled bool
	restorePath   string
	restoreError  error
}

func (m *mockFlowStore) List() []plugin.FlowInfo {
	return nil
}

func (m *mockFlowStore) Exec(ctx context.Context, flowName string, input string) error {
	return nil
}

func (m *mockFlowStore) Restore(ctx context.Context, checkpointPath string) error {
	m.restoreCalled = true
	m.restorePath = checkpointPath
	return m.restoreError
}

func TestFlowRestore_NoArgs(t *testing.T) {
	t.Parallel()

	state := &plugin.State{FlowStore: &mockFlowStore{}}
	hub := &mockHub{}
	p := &Plugin{}

	require.NoError(t, p.Init(state, hub))
	require.Len(t, hub.commands, 1)

	cmd := hub.commands[0]
	assert.Equal(t, "flow-restore", cmd.Name)

	resp, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: ""})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Contains(t, resp.Stdout, "Usage: /flow-restore <checkpoint-file>")
}

func TestFlowRestore_WithArgs(t *testing.T) {
	t.Parallel()

	flowStore := &mockFlowStore{}
	state := &plugin.State{FlowStore: flowStore}
	hub := &mockHub{}
	p := &Plugin{}

	require.NoError(t, p.Init(state, hub))
	require.Len(t, hub.commands, 1)

	cmd := hub.commands[0]
	resp, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: "/path/to/checkpoint.json"})
	require.NoError(t, err)
	require.NotNil(t, resp)

	assert.True(t, flowStore.restoreCalled)
	assert.Equal(t, "/path/to/checkpoint.json", flowStore.restorePath)
	assert.Contains(t, resp.Stdout, "Flow restored and completed successfully")
}

func TestFlowRestore_NoFlowStore(t *testing.T) {
	t.Parallel()

	state := &plugin.State{FlowStore: nil}
	hub := &mockHub{}
	p := &Plugin{}

	require.NoError(t, p.Init(state, hub))
	require.Len(t, hub.commands, 1)

	cmd := hub.commands[0]
	resp, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: "/path/to/checkpoint.json"})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Contains(t, resp.Stdout, "Flow system is not initialized")
}

func TestFlowRestore_RestoreError(t *testing.T) {
	t.Parallel()

	flowStore := &mockFlowStore{restoreError: errors.New("checkpoint not found")}
	state := &plugin.State{FlowStore: flowStore}
	hub := &mockHub{}
	p := &Plugin{}

	require.NoError(t, p.Init(state, hub))
	require.Len(t, hub.commands, 1)

	cmd := hub.commands[0]
	resp, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: "/path/to/checkpoint.json"})
	require.NoError(t, err)
	require.NotNil(t, resp)

	assert.True(t, flowStore.restoreCalled)
	assert.Contains(t, resp.Stdout, "Flow restore failed: checkpoint not found")
}
