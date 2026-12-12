package mcp

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// Manager manages connections to multiple MCP servers.
type Manager struct {
	clients []*Client
	printer printer.Printer
	mu      sync.RWMutex
}

// NewManager creates a new Manager with the given printer for logging.
func NewManager(p printer.Printer) *Manager {
	return &Manager{
		printer: p,
	}
}

// ConnectAll creates a Client for each config and attempts to connect.
// Errors during connection are logged but do not prevent other clients from connecting.
func (m *Manager) ConnectAll(ctx context.Context, configs []Config) error {
	if len(configs) == 0 {
		return nil
	}

	var connectErrors []error
	var wg sync.WaitGroup

	for _, cfg := range configs {
		wg.Go(func() {
			client := NewClient(cfg)

			if err := client.Connect(ctx); err != nil {
				m.printer.Error("mcp: failed to connect", "name", cfg.Name, "err", err)
				m.mu.Lock()
				connectErrors = append(connectErrors, fmt.Errorf("connect to %q: %w", cfg.Name, err))
				m.mu.Unlock()
				return
			}

			m.mu.Lock()
			m.clients = append(m.clients, client)
			m.mu.Unlock()
		})
	}

	wg.Wait()

	if len(connectErrors) > 0 {
		return fmt.Errorf("mcp: %d connection(s) failed: %w", len(connectErrors), errors.Join(connectErrors...))
	}

	return nil
}

// AllTools collects tools from all connected clients.
// Each RemoteTool contains the MCP server name, the tool definition, and a reference
// to the client for invoking the tool.
func (m *Manager) AllTools(ctx context.Context) []RemoteTool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(m.clients) == 0 {
		return nil
	}

	var tools []RemoteTool

	for _, client := range m.clients {
		if !client.IsConnected() {
			continue
		}

		clientTools, err := client.ListTools(ctx)
		if err != nil {
			m.printer.Error("mcp: failed to list tools", "server", client.Name(), "err", err)
			continue
		}

		for _, tool := range clientTools {
			tools = append(tools, RemoteTool{
				MCPName: client.Name(),
				Tool:    tool,
				Client:  client,
			})
		}
	}

	return tools
}

// Close closes all client connections.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, client := range m.clients {
		if err := client.Close(); err != nil {
			m.printer.Error("mcp: failed to close client", "name", client.Name(), "err", err)
		}
	}

	m.clients = nil
}

// ClientCount returns the number of connected clients.
func (m *Manager) ClientCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.clients)
}

// Clients returns a copy of the connected clients slice.
func (m *Manager) Clients() []*Client {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(m.clients) == 0 {
		return nil
	}

	result := make([]*Client, len(m.clients))
	copy(result, m.clients)
	return result
}
