package mcpclient

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalmcp "github.com/wmentor/go-magnetar/internal/mcp"
)

func TestFormatResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		result   *mcp.CallToolResult
		expected string
	}{
		{
			name:     "nil result",
			result:   nil,
			expected: "",
		},
		{
			name: "successful text result",
			result: &mcp.CallToolResult{
				IsError: false,
				Content: []mcp.Content{
					&mcp.TextContent{Text: "Hello, world!"},
				},
			},
			expected: "Hello, world!",
		},
		{
			name: "multiple text contents",
			result: &mcp.CallToolResult{
				IsError: false,
				Content: []mcp.Content{
					&mcp.TextContent{Text: "Line 1"},
					&mcp.TextContent{Text: "Line 2"},
					&mcp.TextContent{Text: "Line 3"},
				},
			},
			expected: "Line 1\nLine 2\nLine 3",
		},
		{
			name: "error result with text",
			result: &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{
					&mcp.TextContent{Text: "Something went wrong"},
				},
			},
			expected: "error: Something went wrong",
		},
		{
			name: "error result without text",
			result: &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{},
			},
			expected: "error: unknown error",
		},
		{
			name: "empty content",
			result: &mcp.CallToolResult{
				IsError: false,
				Content: []mcp.Content{},
			},
			expected: "", // Will marshal the entire result
		},
		{
			name: "mixed content types",
			result: &mcp.CallToolResult{
				IsError: false,
				Content: []mcp.Content{
					&mcp.TextContent{Text: "Text content"},
					&mcp.ImageContent{Data: []byte("base64data"), MIMEType: "image/png"},
				},
			},
			expected: "Text content", // Only text content is extracted
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := formatResult(tt.result)
			if tt.expected == "" && tt.result != nil && len(tt.result.Content) == 0 {
				// For empty content, we expect a JSON marshaled result
				assert.NotEmpty(t, result)
			} else {
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestExtractTextFromContent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		contents []mcp.Content
		expected string
	}{
		{
			name:     "nil contents",
			contents: nil,
			expected: "",
		},
		{
			name:     "empty contents",
			contents: []mcp.Content{},
			expected: "",
		},
		{
			name: "single text content",
			contents: []mcp.Content{
				&mcp.TextContent{Text: "Hello"},
			},
			expected: "Hello",
		},
		{
			name: "multiple text contents",
			contents: []mcp.Content{
				&mcp.TextContent{Text: "First"},
				&mcp.TextContent{Text: "Second"},
			},
			expected: "First\nSecond",
		},
		{
			name: "text content with empty string",
			contents: []mcp.Content{
				&mcp.TextContent{Text: ""},
			},
			expected: "",
		},
		{
			name: "mixed content types",
			contents: []mcp.Content{
				&mcp.TextContent{Text: "Text"},
				&mcp.ImageContent{Data: []byte("data"), MIMEType: "image/png"},
				&mcp.TextContent{Text: "More text"},
			},
			expected: "Text\nMore text",
		},
		{
			name: "only non-text content",
			contents: []mcp.Content{
				&mcp.ImageContent{Data: []byte("data"), MIMEType: "image/png"},
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := extractTextFromContent(tt.contents)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestConvertInputSchema(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		schema      any
		expectError bool
		validate    func(t *testing.T, result json.RawMessage)
	}{
		{
			name:        "nil schema",
			schema:      nil,
			expectError: false,
			validate: func(t *testing.T, result json.RawMessage) {
				assert.Equal(t, json.RawMessage(`{"type":"object"}`), result)
			},
		},
		{
			name: "map schema",
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "User name",
					},
				},
			},
			expectError: false,
			validate: func(t *testing.T, result json.RawMessage) {
				var parsed map[string]any
				err := json.Unmarshal(result, &parsed)
				require.NoError(t, err)
				assert.Equal(t, "object", parsed["type"])
			},
		},
		{
			name: "json.RawMessage schema",
			schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"id": {"type": "integer"}
				}
			}`),
			expectError: false,
			validate: func(t *testing.T, result json.RawMessage) {
				var parsed map[string]any
				err := json.Unmarshal(result, &parsed)
				require.NoError(t, err)
				assert.Equal(t, "object", parsed["type"])
			},
		},
		{
			name:        "invalid schema type",
			schema:      make(chan int), // Channels cannot be marshaled to JSON
			expectError: true,
			validate:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := convertInputSchema(tt.schema)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}
		})
	}
}

func TestCreateExecFunc(t *testing.T) {
	t.Parallel()

	// This test verifies that createExecFunc properly creates an execution function
	// We can't test the actual MCP client call without a real server, but we can
	// verify the function is created correctly

	p := &Plugin{}

	// Create a mock RemoteTool
	rt := internalmcp.RemoteTool{
		MCPName: "test-server",
		Tool: &mcp.Tool{
			Name:        "test-tool",
			Description: "Test tool",
		},
		// Client is nil, so we won't actually call it
	}

	execFunc := p.createExecFunc(rt)
	assert.NotNil(t, execFunc)

	// We can't call execFunc with a nil client, but we verified it was created
	// Integration tests with real MCP servers would test the actual execution
}

func TestTruncateValue(t *testing.T) {
	t.Parallel()

	// Build a string of exactly 48 runes for boundary testing.
	exactly48 := "123456789012345678901234567890123456789012345678"
	require.Equal(t, 48, len([]rune(exactly48)))

	// 49 runes: exactly48 + one more character.
	rune49 := exactly48 + "3"

	tests := []struct {
		name     string
		input    any
		expected string
	}{
		{
			name:     "short string unchanged",
			input:    "hello",
			expected: "hello",
		},
		{
			name:     "exactly 48 chars unchanged",
			input:    exactly48,
			expected: exactly48,
		},
		{
			name:     "49 chars truncated with ellipsis",
			input:    rune49,
			expected: exactly48 + "…",
		},
		{
			name:     "long string truncated",
			input:    "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOP",
			expected: "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKL…",
		},
		{
			name:     "unicode chinese truncated by runes",
			input:    "你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你",
			expected: "你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界你好世界…",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "nil value",
			input:    nil,
			expected: "<nil>",
		},
		{
			name:     "integer value",
			input:    42,
			expected: "42",
		},
		{
			name:     "mixed unicode and ascii truncated",
			input:    "hello世界world世界hello世界world世界hello世界world世界hello世界",
			expected: "hello世界world世界hello世界world世界hello世界world世界hello世…",
		},
		{
			name:     "boolean value",
			input:    true,
			expected: "true",
		},
		{
			name:     "float value",
			input:    3.14,
			expected: "3.14",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := truncateValue(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
