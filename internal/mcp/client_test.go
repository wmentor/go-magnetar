package mcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config Config
	}{
		{
			name: "stdio config",
			config: Config{
				Name:    "test-stdio",
				Enable:  true,
				Type:    "stdio",
				Command: []string{"node", "server.js"},
				Env:     map[string]string{"NODE_ENV": "test"},
			},
		},
		{
			name: "http config",
			config: Config{
				Name:   "test-http",
				Enable: true,
				Type:   "http",
				URL:    "https://api.example.com/mcp",
			},
		},
		{
			name: "minimal config",
			config: Config{
				Name: "minimal",
				Type: "stdio",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(tt.config)

			assert.NotNil(t, client)
			assert.Equal(t, tt.config.Name, client.Name())
			assert.Equal(t, tt.config, client.Config())
			assert.False(t, client.IsConnected(), "new client should not be connected")
		})
	}
}

func TestClient_Name(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		config   Config
		expected string
	}{
		{
			name:     "simple name",
			config:   Config{Name: "my-server"},
			expected: "my-server",
		},
		{
			name:     "empty name",
			config:   Config{Name: ""},
			expected: "",
		},
		{
			name:     "name with spaces",
			config:   Config{Name: "my server name"},
			expected: "my server name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(tt.config)
			assert.Equal(t, tt.expected, client.Name())
		})
	}
}

func TestClient_IsConnected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		config   Config
		expected bool
	}{
		{
			name: "new client is not connected",
			config: Config{
				Name: "test",
				Type: "stdio",
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(tt.config)
			assert.Equal(t, tt.expected, client.IsConnected())
		})
	}
}

func TestClient_Config(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config Config
	}{
		{
			name: "stdio config with env",
			config: Config{
				Name:    "stdio-server",
				Enable:  true,
				Type:    "stdio",
				Command: []string{"python", "server.py"},
				Env: map[string]string{
					"DEBUG": "true",
					"PORT":  "8080",
				},
			},
		},
		{
			name: "http config",
			config: Config{
				Name:   "http-server",
				Enable: false,
				Type:   "http",
				URL:    "https://example.com/mcp",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(tt.config)
			returnedConfig := client.Config()

			assert.Equal(t, tt.config, returnedConfig)
			assert.Equal(t, tt.config.Name, returnedConfig.Name)
			assert.Equal(t, tt.config.Enable, returnedConfig.Enable)
			assert.Equal(t, tt.config.Type, returnedConfig.Type)
			assert.Equal(t, tt.config.URL, returnedConfig.URL)
			assert.Equal(t, tt.config.Command, returnedConfig.Command)
			assert.Equal(t, tt.config.Env, returnedConfig.Env)
		})
	}
}

func TestClient_createHTTPTransport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		config       Config
		expectClient bool
	}{
		{
			name: "http config without token",
			config: Config{
				Name:  "test-http",
				Type:  "http",
				URL:   "https://example.com/mcp",
				Token: "",
			},
			expectClient: false,
		},
		{
			name: "http config with token",
			config: Config{
				Name:  "test-http-auth",
				Type:  "http",
				URL:   "https://example.com/mcp",
				Token: "my-secret-token",
			},
			expectClient: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(tt.config)
			transport := client.createHTTPTransport()

			require.NotNil(t, transport)
			assert.Equal(t, tt.config.URL, transport.Endpoint)

			if tt.expectClient {
				require.NotNil(t, transport.HTTPClient)
				// Verify it's a bearerAuthTransport
				_, ok := transport.HTTPClient.Transport.(*bearerAuthTransport)
				assert.True(t, ok, "HTTPClient.Transport should be *bearerAuthTransport")
			} else {
				assert.Nil(t, transport.HTTPClient)
			}
		})
	}
}
