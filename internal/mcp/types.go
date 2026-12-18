package mcp

import "github.com/modelcontextprotocol/go-sdk/mcp"

// Config represents a single MCP server configuration.
type Config struct {
	// Name is a unique identifier for this MCP server.
	Name string `yaml:"name"`
	// Enable controls whether this server is active.
	Enable bool `yaml:"enable"`
	// Type specifies the connection type: "stdio" or "http".
	Type string `yaml:"type"`
	// URL is the server endpoint for http connections.
	URL string `yaml:"url"`
	// Command is the executable and arguments for stdio connections.
	Command []string `yaml:"command"`
	// Env contains environment variables passed to the stdio subprocess.
	Env map[string]string `yaml:"env"`
	// Debug enables stderr passthrough for the stdio subprocess.
	// When false (default), stderr is discarded. When true, stderr goes to os.Stderr.
	Debug bool `yaml:"debug"`
	// Token is an optional Bearer token for HTTP authentication.
	Token string `yaml:"token"`
}

// FileConfig represents the YAML file structure for an MCP server config.
type FileConfig struct {
	MCP Config `yaml:"mcp"`
}

// RemoteTool represents a tool available on a remote MCP server.
type RemoteTool struct {
	// MCPName is the name of the MCP server that provides this tool.
	MCPName string
	// Tool is the original tool definition from the MCP server.
	Tool *mcp.Tool
	// Client is the client connection to the MCP server for invoking the tool.
	Client *Client
}
