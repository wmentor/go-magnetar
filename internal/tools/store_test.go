package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/assert"
)

// mockMaskService is a mock implementation of MaskService for testing
type mockMaskService struct{}

func (m *mockMaskService) Process(_ context.Context, input string) string {
	return input
}

func TestNewStore(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)
	assert.NotNil(t, store)
	assert.NotNil(t, store.tools)
	assert.Len(t, store.Tools(), 0)
}

func TestStore_Register_Success(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	type TestRequest struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}

	store.Register(
		"test_tool",
		"Test tool description",
		func(ctx context.Context, req *TestRequest) (any, error) {
			return map[string]any{
				"message": "Hello " + req.Name,
				"age":     req.Age,
			}, nil
		},
	)

	assert.Len(t, store.Tools(), 1)

	tool, err := store.GetTool("test_tool")
	assert.NoError(t, err)
	assert.Equal(t, "test_tool", tool.Name)
	assert.NotEmpty(t, tool.Definition)
	assert.NotNil(t, tool.Execute)
}

func TestStore_Register_DuplicateToolName(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	store.Register(
		"test_tool",
		"First description",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "first", nil
		},
	)

	// Second registration with the same name should overwrite
	store.Register(
		"test_tool",
		"Second description",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "second", nil
		},
	)

	assert.Len(t, store.Tools(), 1)

	tool, err := store.GetTool("test_tool")
	assert.NoError(t, err)
	assert.Equal(t, "test_tool", tool.Name)
	assert.NotNil(t, tool.Definition)
}

func TestStore_GetTool_Success(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	store.Register(
		"existing_tool",
		"Description",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return nil, nil
		},
	)

	tool, err := store.GetTool("existing_tool")
	assert.NoError(t, err)
	assert.Equal(t, "existing_tool", tool.Name)
	assert.NotEmpty(t, tool.Definition)
}

func TestStore_GetTool_NotFound(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	tool, err := store.GetTool("nonexistent_tool")
	assert.ErrorIs(t, err, ErrToolNotFound)
	assert.Equal(t, Tool{}, tool)
}

func TestStore_CloneWith_Success(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	store.Register(
		"tool1",
		"Tool 1",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool1", nil
		},
	)

	store.Register(
		"tool2",
		"Tool 2",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool2", nil
		},
	)

	store.Register(
		"tool3",
		"Tool 3",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool3", nil
		},
	)

	// Clone with specific tools
	cloned, err := store.CloneWith("tool1", "tool2")
	assert.NoError(t, err)
	assert.NotNil(t, cloned)

	// Check cloned store has only the specified tools
	clonedTools := cloned.Tools()
	assert.Len(t, clonedTools, 2)
	for _, tool := range clonedTools {
		assert.NotEmpty(t, tool.Name)
	}

	// Verify original store is unchanged
	originalTools := store.Tools()
	assert.Len(t, originalTools, 3)
}

func TestStore_CloneWith_NotFound(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	store.Register(
		"tool1",
		"Tool 1",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool1", nil
		},
	)

	// Try to clone with non-existent tool
	cloned, err := store.CloneWith("tool1", "nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "tools not found")
	assert.Nil(t, cloned)

	// Try with all non-existent tools
	cloned, err = store.CloneWith("nonexistent1", "nonexistent2")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "tools not found")
	assert.Nil(t, cloned)
}

func TestStore_CloneWith_EmptyList(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	store.Register(
		"tool1",
		"Tool 1",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool1", nil
		},
	)

	// Clone with empty list should return empty store
	cloned, err := store.CloneWith()
	assert.NoError(t, err)
	assert.NotNil(t, cloned)

	clonedTools := cloned.Tools()
	assert.Len(t, clonedTools, 0)
}

func TestTool_GetName(t *testing.T) {
	t.Parallel()

	tool := Tool{
		Name: "test_tool",
		Definition: func() openai.Tool {
			return openai.Tool{}
		},
		Execute: func(ctx context.Context, rawJSON []byte) string {
			return "{}"
		},
	}

	assert.Equal(t, "test_tool", tool.GetName())
}

func TestStore_CloneWith_Isolation(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	store.Register(
		"tool1",
		"Tool 1",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool1", nil
		},
	)

	cloned, err := store.CloneWith("tool1")
	assert.NoError(t, err)

	// Register a tool in cloned store
	cloned.Register(
		"cloned_tool",
		"Cloned tool",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "cloned", nil
		},
	)

	// Original store should not have the cloned tool
	_, err = store.GetTool("cloned_tool")
	assert.ErrorIs(t, err, ErrToolNotFound)

	// Clone should not have original-only tools
	cloned2, err := cloned.CloneWith("tool1")
	assert.NoError(t, err)
	cloned2Tools := cloned2.Tools()
	assert.Len(t, cloned2Tools, 1)
}

func TestStore_Tools(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	store.Register(
		"tool1",
		"Tool 1",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool1", nil
		},
	)

	store.Register(
		"tool2",
		"Tool 2",
		func(ctx context.Context, req *map[string]any) (any, error) {
			return "tool2", nil
		},
	)

	allTools := store.Tools()
	assert.Len(t, allTools, 2)
}

func TestStore_Tools_Concurrent(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	// Register some tools
	for i := range 10 {
		store.Register(
			"tool"+string(rune('0'+i)),
			"Tool",
			func(ctx context.Context, req *map[string]any) (any, error) {
				return i, nil
			},
		)
	}

	// Concurrent reads
	done := make(chan bool)
	for range 10 {
		go func() {
			tools := store.Tools()
			assert.Len(t, tools, 10)
			done <- true
		}()
	}

	for range 10 {
		<-done
	}
}

func TestStore_ConcurrentAccess(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	// Concurrent register and read
	done := make(chan bool, 100)

	for i := range 50 {
		go func() {
			store.Register(
				"tool"+string(rune('0'+i)),
				"Tool",
				func(ctx context.Context, req *map[string]any) (any, error) {
					return i, nil
				},
			)
			done <- true
		}()
	}

	for range 50 {
		go func() {
			_ = store.Tools()
			done <- true
		}()
	}

	for range 100 {
		<-done
	}

	assert.Len(t, store.Tools(), 50)
}

func TestStore_RegisterWithSchema_ValidSchema(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	// Define a JSON schema for the tool
	schema := json.RawMessage(`{
		"type": "object",
		"properties": {
			"query": {
				"type": "string",
				"description": "Search query"
			},
			"limit": {
				"type": "integer",
				"description": "Maximum results"
			}
		},
		"required": ["query"]
	}`)

	store.RegisterWithSchema(
		"search_tool",
		"Search for information",
		schema,
		func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
			return map[string]any{
				"status": "success",
				"args":   string(rawArgs),
			}, nil
		},
	)

	// Verify tool is registered
	assert.Len(t, store.Tools(), 1)

	tool, err := store.GetTool("search_tool")
	assert.NoError(t, err)
	assert.Equal(t, "search_tool", tool.Name)
	assert.NotEmpty(t, tool.Definition)
	assert.NotNil(t, tool.Execute)

	// Verify the tool definition contains the schema
	toolDef := tool.Definition()
	assert.Equal(t, "search_tool", toolDef.Function.Name)
	assert.Equal(t, "Search for information", toolDef.Function.Description)
	assert.NotNil(t, toolDef.Function.Parameters)
}

func TestStore_RegisterWithSchema_ExecuteWithRawArgs(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	schema := json.RawMessage(`{
		"type": "object",
		"properties": {
			"message": {"type": "string"}
		}
	}`)

	var receivedArgs json.RawMessage

	store.RegisterWithSchema(
		"echo_tool",
		"Echo tool",
		schema,
		func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
			receivedArgs = rawArgs
			return map[string]any{
				"echo": string(rawArgs),
			}, nil
		},
	)

	tool, err := store.GetTool("echo_tool")
	assert.NoError(t, err)

	// Execute the tool with raw JSON arguments
	inputJSON := `{"message":"hello world"}`
	result := tool.Execute(context.Background(), []byte(inputJSON))

	// Verify the raw args were passed correctly
	assert.Equal(t, inputJSON, string(receivedArgs))

	// Verify the result contains the echoed args
	assert.Contains(t, result, "hello world")
}

func TestStore_RegisterWithSchema_ErrorHandling(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	schema := json.RawMessage(`{"type": "object"}`)

	store.RegisterWithSchema(
		"error_tool",
		"Tool that returns errors",
		schema,
		func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
			return nil, fmt.Errorf("something went wrong")
		},
	)

	tool, err := store.GetTool("error_tool")
	assert.NoError(t, err)

	// Execute the tool
	result := tool.Execute(context.Background(), []byte(`{}`))

	// Verify error is formatted correctly
	assert.Contains(t, result, "something went wrong")
	assert.Contains(t, result, "internal_error")
}

func TestStore_RegisterWithSchema_AppearsInToolsNotMCP(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	schema := json.RawMessage(`{"type": "object"}`)

	store.RegisterWithSchema(
		"llm_only_tool",
		"Tool for LLM only",
		schema,
		func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
			return "result", nil
		},
	)

	// Verify tool appears in Tools() (LLM tools)
	tools := store.Tools()
	assert.Len(t, tools, 1)
	assert.Equal(t, "llm_only_tool", tools[0].Name)

	// Verify tool does NOT appear in OutToolsMCP() (MCP tools)
	mcpTools := store.OutToolsMCP()
	assert.Len(t, mcpTools, 0)
}

func TestStore_RegisterWithSchema_WithToolOptions(t *testing.T) {
	t.Parallel()

	maskService := &mockMaskService{}
	store := NewStore(maskService)

	schema := json.RawMessage(`{"type": "object"}`)

	store.RegisterWithSchema(
		"limited_tool",
		"Tool with rate limit",
		schema,
		func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
			return "ok", nil
		},
		OptionRateLimit(5),
		OptionSequential(),
	)

	tool, err := store.GetTool("limited_tool")
	assert.NoError(t, err)
	assert.Equal(t, 5, tool.RateLimit)
	assert.True(t, tool.Sequential)
}

func TestStore_RegisterWithSchema_WithResponseMasking(t *testing.T) {
	t.Parallel()

	// Create a mask service that replaces "secret" with "***"
	maskService := &testMaskService{
		maskFunc: func(ctx context.Context, input string) string {
			return strings.ReplaceAll(input, "secret", "***")
		},
	}
	store := NewStore(maskService)

	schema := json.RawMessage(`{"type": "object"}`)

	store.RegisterWithSchema(
		"mask_tool",
		"Tool with masking",
		schema,
		func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
			return &Response{
				Status: StatusOK,
				Result: "This contains a secret value",
			}, nil
		},
	)

	tool, err := store.GetTool("mask_tool")
	assert.NoError(t, err)

	result := tool.Execute(context.Background(), []byte(`{}`))

	// Verify the secret was masked
	assert.Contains(t, result, "***")
	assert.NotContains(t, result, "secret")
}

// testMaskService is a configurable mock for MaskService
type testMaskService struct {
	maskFunc func(ctx context.Context, input string) string
}

func (m *testMaskService) Process(ctx context.Context, input string) string {
	if m.maskFunc != nil {
		return m.maskFunc(ctx, input)
	}
	return input
}
