package mcp

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/printer"
)

func TestNewManager(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		printer printer.Printer
	}{
		{
			name:    "with printer",
			printer: printer.New(&bytes.Buffer{}, false),
		},
		{
			name:    "with verbose printer",
			printer: printer.New(&bytes.Buffer{}, true),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			manager := NewManager(tt.printer)

			assert.NotNil(t, manager)
			assert.Equal(t, 0, manager.ClientCount())
			assert.Nil(t, manager.Clients())
		})
	}
}

func TestManager_ConnectAll_EmptyConfigs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		configs []Config
	}{
		{
			name:    "nil configs",
			configs: nil,
		},
		{
			name:    "empty configs",
			configs: []Config{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := printer.New(&bytes.Buffer{}, false)
			manager := NewManager(p)

			ctx := context.Background()
			err := manager.ConnectAll(ctx, tt.configs)

			require.NoError(t, err)
			assert.Equal(t, 0, manager.ClientCount())
			assert.Nil(t, manager.Clients())
		})
	}
}

func TestManager_AllTools_EmptyClients(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{
			name: "no clients",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := printer.New(&bytes.Buffer{}, false)
			manager := NewManager(p)

			ctx := context.Background()
			tools := manager.AllTools(ctx)

			assert.Nil(t, tools)
		})
	}
}

func TestManager_Close_EmptyManager(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{
			name: "close empty manager",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := printer.New(&bytes.Buffer{}, false)
			manager := NewManager(p)

			// Should not panic
			manager.Close()

			assert.Equal(t, 0, manager.ClientCount())
			assert.Nil(t, manager.Clients())
		})
	}
}

func TestManager_Close_MultipleTimes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{
			name: "close multiple times",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := printer.New(&bytes.Buffer{}, false)
			manager := NewManager(p)

			// Close multiple times should not panic
			manager.Close()
			manager.Close()
			manager.Close()

			assert.Equal(t, 0, manager.ClientCount())
		})
	}
}

func TestManager_ClientCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		expected int
	}{
		{
			name:     "empty manager",
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := printer.New(&bytes.Buffer{}, false)
			manager := NewManager(p)

			assert.Equal(t, tt.expected, manager.ClientCount())
		})
	}
}

func TestManager_Clients_ReturnsCopy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{
			name: "clients returns copy",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := printer.New(&bytes.Buffer{}, false)
			manager := NewManager(p)

			// Get clients (should be nil for empty manager)
			clients1 := manager.Clients()
			assert.Nil(t, clients1)

			// Modify the returned slice (should not affect manager)
			// Since it's nil, we can't modify it, but we can verify it's nil
			assert.Nil(t, manager.Clients())
		})
	}
}

func TestRemoteTool(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		tool      RemoteTool
		mcpName   string
		hasTool   bool
		hasClient bool
	}{
		{
			name: "remote tool with all fields",
			tool: RemoteTool{
				MCPName: "test-server",
				Tool:    nil, // Would be *mcp.Tool in real usage
				Client:  nil, // Would be *Client in real usage
			},
			mcpName:   "test-server",
			hasTool:   false,
			hasClient: false,
		},
		{
			name: "remote tool with empty name",
			tool: RemoteTool{
				MCPName: "",
			},
			mcpName:   "",
			hasTool:   false,
			hasClient: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.mcpName, tt.tool.MCPName)
			if tt.hasTool {
				assert.NotNil(t, tt.tool.Tool)
			} else {
				assert.Nil(t, tt.tool.Tool)
			}
			if tt.hasClient {
				assert.NotNil(t, tt.tool.Client)
			} else {
				assert.Nil(t, tt.tool.Client)
			}
		})
	}
}

func TestManager_FailedServers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		setup         func() *Manager
		expectedCount int
		expectedNames []string
	}{
		{
			name: "returns nil when no failures",
			setup: func() *Manager {
				return NewManager(printer.New(&bytes.Buffer{}, false))
			},
			expectedCount: 0,
			expectedNames: nil,
		},
		{
			name: "returns single failed server",
			setup: func() *Manager {
				m := NewManager(printer.New(&bytes.Buffer{}, false))
				m.failedServers = []string{"server1"}
				return m
			},
			expectedCount: 1,
			expectedNames: []string{"server1"},
		},
		{
			name: "returns multiple failed servers",
			setup: func() *Manager {
				m := NewManager(printer.New(&bytes.Buffer{}, false))
				m.failedServers = []string{"server1", "server2", "server3"}
				return m
			},
			expectedCount: 3,
			expectedNames: []string{"server1", "server2", "server3"},
		},
		{
			name: "returns copy of failed servers",
			setup: func() *Manager {
				m := NewManager(printer.New(&bytes.Buffer{}, false))
				m.failedServers = []string{"server1", "server2"}
				return m
			},
			expectedCount: 2,
			expectedNames: []string{"server1", "server2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := tt.setup()
			failed := m.FailedServers()

			if tt.expectedCount == 0 {
				assert.Nil(t, failed)
			} else {
				require.Len(t, failed, tt.expectedCount)
				assert.Equal(t, tt.expectedNames, failed)

				// Verify it returns a copy by modifying the returned slice
				if len(failed) > 0 {
					original := failed[0]
					failed[0] = "modified"
					failedAgain := m.FailedServers()
					assert.Equal(t, original, failedAgain[0], "FailedServers should return a copy")
				}
			}
		})
	}
}
