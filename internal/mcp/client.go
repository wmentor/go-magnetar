package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/wmentor/go-magnetar/internal/version"
)

const defaultConnectTimeout = 30 * time.Second

// Client wraps an MCP client connection to a single external MCP server.
type Client struct {
	config  Config
	client  *mcp.Client
	session *mcp.ClientSession
	cmd     *exec.Cmd // For stdio transport, holds the subprocess
}

// NewClient creates a new MCP client with the given configuration.
func NewClient(cfg Config) *Client {
	return &Client{
		config: cfg,
	}
}

// Connect establishes a connection to the MCP server.
// For stdio transport, it spawns a subprocess and uses IOTransport.
// For http transport, it uses StreamableClientTransport.
func (c *Client) Connect(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()

	// Create the MCP client
	c.client = mcp.NewClient(&mcp.Implementation{
		Name:    "go-magnetar",
		Version: version.GetVersion(),
	}, nil)

	var transport mcp.Transport
	var err error

	switch c.config.Type {
	case "stdio":
		transport, err = c.createStdioTransport(ctx)
		if err != nil {
			return fmt.Errorf("mcp: failed to create stdio transport for %q: %w", c.config.Name, err)
		}
	case "http":
		transport = c.createHTTPTransport()
	default:
		return fmt.Errorf("mcp: unsupported transport type %q", c.config.Type)
	}

	// Connect to the server
	session, err := c.client.Connect(ctx, transport, nil)
	if err != nil {
		// Do not leave an orphaned subprocess behind on failed handshake
		_ = c.Close()
		return fmt.Errorf("mcp: failed to connect to %q: %w", c.config.Name, err)
	}

	c.session = session
	return nil
}

// createStdioTransport creates an IOTransport for stdio communication.
// It spawns a subprocess and connects via stdin/stdout pipes.
func (c *Client) createStdioTransport(_ context.Context) (mcp.Transport, error) {
	if len(c.config.Command) == 0 {
		return nil, errors.New("command cannot be empty")
	}

	// Create the command with context for proper cancellation
	//nolint:gosec // Command comes from user configuration (YAML files), which is intentional
	// The process must outlive the connect timeout context, so it is not bound to ctx.
	c.cmd = exec.Command(c.config.Command[0], c.config.Command[1:]...) //nolint:noctx // now it's ok. fix later.

	// Set up environment: inherit os.Environ + cfg.Env
	c.cmd.Env = os.Environ()
	for k, v := range c.config.Env {
		c.cmd.Env = append(c.cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}

	// Get pipes for stdin/stdout
	stdin, err := c.cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdin pipe: %w", err)
	}

	stdout, err := c.cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}

	// Redirect stderr based on Debug config: os.Stderr for debugging, io.Discard otherwise
	if c.config.Debug {
		c.cmd.Stderr = os.Stderr
	} else {
		c.cmd.Stderr = io.Discard
	}

	// Start the process
	if err := c.cmd.Start(); err != nil {
		return nil, fmt.Errorf("start process: %w", err)
	}

	return &mcp.IOTransport{
		Reader: stdout,
		Writer: stdin,
	}, nil
}

// bearerAuthTransport is a custom http.RoundTripper that adds Bearer token authentication.
type bearerAuthTransport struct {
	base  http.RoundTripper
	token string
}

// RoundTrip implements http.RoundTripper by adding the Authorization header.
func (t *bearerAuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Clone the request to avoid mutating the original
	reqClone := req.Clone(req.Context())
	if t.token != "" {
		reqClone.Header.Set("Authorization", "Bearer "+t.token)
	}
	return t.base.RoundTrip(reqClone)
}

// createHTTPTransport creates a StreamableClientTransport for HTTP communication.
func (c *Client) createHTTPTransport() *mcp.StreamableClientTransport {
	transport := &mcp.StreamableClientTransport{
		Endpoint: c.config.URL,
	}

	// If a token is configured, wrap the HTTP client with Bearer auth
	if c.config.Token != "" {
		transport.HTTPClient = &http.Client{
			Transport: &bearerAuthTransport{
				base:  http.DefaultTransport,
				token: c.config.Token,
			},
		}
	}

	return transport
}

// ListTools returns the list of tools available on the remote MCP server.
func (c *Client) ListTools(ctx context.Context) ([]*mcp.Tool, error) {
	if c.session == nil {
		return nil, errors.New("mcp: client not connected")
	}

	var tools []*mcp.Tool
	// Use the Tools iterator to collect all tools
	for tool, err := range c.session.Tools(ctx, &mcp.ListToolsParams{}) {
		if err != nil {
			return nil, fmt.Errorf("mcp: failed to list tools: %w", err)
		}
		tools = append(tools, tool)
	}

	return tools, nil
}

// CallTool invokes a tool on the remote MCP server with the given arguments.
func (c *Client) CallTool(ctx context.Context, toolName string, args any) (*mcp.CallToolResult, error) {
	if c.session == nil {
		return nil, errors.New("mcp: client not connected")
	}

	params := &mcp.CallToolParams{
		Name:      toolName,
		Arguments: args,
	}

	result, err := c.session.CallTool(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("mcp: failed to call tool %q: %w", toolName, err)
	}

	return result, nil
}

// Close closes the client session and terminates the subprocess (if any).
func (c *Client) Close() error {
	var errs []error

	// Close the session
	if c.session != nil {
		if err := c.session.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close session: %w", err))
		}
	}

	// Kill the subprocess if it was started
	if c.cmd != nil && c.cmd.Process != nil {
		if err := c.cmd.Process.Kill(); err != nil {
			// Ignore "process already finished" errors
			if !errors.Is(err, os.ErrProcessDone) {
				errs = append(errs, fmt.Errorf("kill process: %w", err))
			}
		}
		// Wait for the process to exit
		_ = c.cmd.Wait()
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}

// Name returns the name of the MCP server this client is connected to.
func (c *Client) Name() string {
	return c.config.Name
}

// Config returns the configuration used to create this client.
func (c *Client) Config() Config {
	return c.config
}

// IsConnected returns true if the client has an active session.
func (c *Client) IsConnected() bool {
	return c.session != nil
}
