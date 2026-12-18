package mcpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/wmentor/go-magnetar/internal/mcp"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

func init() {
	plugin.Register("mcpclient", &Plugin{})
}

// Plugin manages connections to external MCP servers and registers their tools.
type Plugin struct {
	state   *plugin.State
	manager *mcp.Manager
}

// Init loads MCP server configurations, connects to enabled servers,
// and registers their tools in the ToolStore.
func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	// Get MCP storage from state
	if s.MCPStorage == nil {
		return nil // No MCP storage available, skip initialization
	}

	// Get enabled configs
	mcpConfigs := s.MCPStorage.Enabled()
	if len(mcpConfigs) == 0 {
		return nil // No active MCP servers
	}

	// Convert plugin.MCP to mcp.Config for the manager
	configs := make([]mcp.Config, len(mcpConfigs))
	for i, mc := range mcpConfigs {
		configs[i] = mcp.Config{
			Name:    mc.Name,
			Enable:  mc.Enable,
			Type:    mc.Type,
			URL:     mc.URL,
			Command: mc.Command,
			Env:     mc.Env,
			Debug:   mc.Debug,
			Token:   mc.Token,
		}
	}

	// Create manager and connect to all servers
	p.manager = mcp.NewManager(s.Printer)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := p.manager.ConnectAll(ctx, configs); err != nil {
		// Log the error but continue - some servers may have connected successfully
		s.Printer.Error("mcpclient: some connections failed", "err", err)
	}

	// Expose manager as status tracker for TUI
	s.MCPStatus = p.manager

	// Get all tools from connected servers
	tools := p.manager.AllTools(ctx)
	if len(tools) == 0 {
		return nil
	}

	// Register each tool in the ToolStore
	for _, rt := range tools {
		// Tool name: {mcpName}_{origToolName}
		toolName := makeToolName(rt)

		// Convert InputSchema to json.RawMessage
		inputSchema, err := convertInputSchema(rt.Tool.InputSchema)
		if err != nil {
			s.Printer.Error("mcpclient: failed to convert schema", "tool", toolName, "err", err)
			continue
		}

		// Create exec function that calls the remote tool
		execFunc := p.createExecFunc(rt)

		// Register the tool with the pre-built schema
		s.ToolStore.RegisterWithSchema(
			toolName,
			rt.Tool.Description,
			inputSchema,
			execFunc,
		)
	}

	// Register cleanup function to close connections on shutdown
	hub.Go(func(ctx context.Context) {
		<-ctx.Done()
		if p.manager != nil {
			p.manager.Close()
		}
	})

	return nil
}

func makeToolName(rt mcp.RemoteTool) string {
	return fmt.Sprintf("%s_%s", rt.MCPName, rt.Tool.Name)
}

// maxParamValueLength is the maximum number of runes displayed for a parameter
// value in log output before truncation with an ellipsis.
const maxParamValueLength = 48

// truncateValue converts a value to its string representation and truncates it
// if it exceeds maxParamValueLength runes, appending an ellipsis character.
func truncateValue(v any) string {
	s := fmt.Sprintf("%v", v)
	runes := []rune(s)
	if len(runes) > maxParamValueLength {
		return string(runes[:maxParamValueLength]) + "…"
	}
	return s
}

// createExecFunc creates an execution function for a remote MCP tool.
func (p *Plugin) createExecFunc(rt mcp.RemoteTool) func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
	return func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
		// Check if client is connected
		if !rt.Client.IsConnected() {
			return nil, fmt.Errorf("mcpclient: client %s is not connected", rt.MCPName)
		}

		// Parse rawArgs into a map for CallTool and logging
		var args any
		var params []any
		if len(rawArgs) > 0 {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return nil, fmt.Errorf("mcpclient: failed to parse args: %w", err)
			}

			// Build params for logging
			if argsMap, ok := args.(map[string]any); ok {
				// Sort keys for deterministic output
				keys := make([]string, 0, len(argsMap))
				for k := range argsMap {
					keys = append(keys, k)
				}
				sort.Strings(keys)

				// Build key-value pairs
				params = make([]any, 0, len(argsMap)*2)
				for _, k := range keys {
					params = append(params, k, truncateValue(argsMap[k]))
				}
			} else {
				// Fallback for non-map args (arrays, scalars)
				params = []any{"args", truncateValue(args)}
			}
		}

		p.state.Printer.ToolCall(printer.IconTool, makeToolName(rt), params...)

		// Call the remote tool
		result, err := rt.Client.CallTool(ctx, rt.Tool.Name, args)
		if err != nil {
			return nil, fmt.Errorf("mcpclient: tool %s failed: %w", rt.Tool.Name, err)
		}

		// Format the result
		return formatResult(result), nil
	}
}

// convertInputSchema converts the MCP tool's InputSchema (which is any type)
// to json.RawMessage for registration with ToolStore.
func convertInputSchema(schema any) (json.RawMessage, error) {
	if schema == nil {
		// Return empty object schema
		return json.RawMessage(`{"type":"object"}`), nil
	}

	// Marshal the schema to JSON
	data, err := json.Marshal(schema)
	if err != nil {
		return nil, fmt.Errorf("marshal schema: %w", err)
	}

	return json.RawMessage(data), nil
}

// formatResult extracts text content from an MCP CallToolResult.
// If the result is an error, it returns an error string.
func formatResult(result *sdkmcp.CallToolResult) string {
	if result == nil {
		return ""
	}

	// Check if the result is an error
	if result.IsError {
		// Extract error text from content
		errorText := extractTextFromContent(result.Content)
		if errorText != "" {
			return fmt.Sprintf("error: %s", errorText)
		}
		return "error: unknown error"
	}

	// Extract text from content
	text := extractTextFromContent(result.Content)
	if text != "" {
		return text
	}

	// If no text but there is content, describe it
	if len(result.Content) > 0 {
		return fmt.Sprintf("[non-text content: %d item(s)]", len(result.Content))
	}

	// If no content at all, try to marshal the entire result
	data, err := json.Marshal(result)
	if err != nil {
		return ""
	}

	return string(data)
}

// extractTextFromContent extracts text from MCP Content array.
func extractTextFromContent(contents []sdkmcp.Content) string {
	if len(contents) == 0 {
		return ""
	}

	var texts []string
	for _, content := range contents {
		// Try to cast to TextContent
		if textContent, ok := content.(*sdkmcp.TextContent); ok {
			if textContent.Text != "" {
				texts = append(texts, textContent.Text)
			}
		}
	}

	return strings.Join(texts, "\n")
}
