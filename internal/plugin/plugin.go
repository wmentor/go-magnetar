package plugin

import (
	"context"
	"errors"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/stream"
	"github.com/wmentor/go-magnetar/internal/tools"
)

var (
	// ErrNoCommand indicates that there was no command in the line.
	ErrNoCommand = errors.New("no command")

	NopChatCommandResponse = &ChatCommandResponse{}
)

// DefaultResponseStoreSize is the default size of the ResponseStore circular buffer.
const DefaultResponseStoreSize = 32

// ResponseStore interface for storing responses in a circular buffer.
type ResponseStore interface {
	// Push adds a new response to the store.
	// If the store is full, it overwrites the oldest element.
	Push(response string)
	// Last returns the response at the given index.
	// index 0 = most recent, index 1 = second most recent, etc.
	// Returns error if index is out of bounds.
	Last(idx int) (string, error)
}

// Plugin is the only interface a plugin package must implement.
type Plugin interface {
	// Init is called once after the config is loaded.
	// The plugin registers its contributions through hub and initialises
	// any internal state from s.
	Init(s *State, hub Hub) error
}

// Store interface defines RAG operations.
type VectorStore interface {
	Name() string
	RagSearch(query string) string
	RagSave(content string, prepend string, part int) bool
}

// MCP represents a single MCP server configuration.
// It mirrors mcp.Config to avoid importing internal/mcp in the plugin package.
type MCP struct {
	// Name is a unique identifier for this MCP server.
	Name string
	// Enable controls whether this server is active.
	Enable bool
	// Type specifies the connection type: "stdio" or "http".
	Type string
	// URL is the server endpoint for http connections.
	URL string
	// Command is the executable and arguments for stdio connections.
	Command []string
	// Env contains environment variables passed to the stdio subprocess.
	Env map[string]string
	// Debug enables stderr passthrough for the stdio subprocess.
	Debug bool
	// Token is an optional Bearer token for HTTP authentication.
	Token string
}

// MCPStorage abstracts MCP server configuration loading and retrieval.
type MCPStorage interface {
	// Load scans the given directory for MCP server YAML configs.
	Load(mcpDir string) error
	// Enabled returns only configs with Enable=true.
	Enabled() []MCP
}

// MCPStatusTracker provides information about MCP server connection status.
// It is populated during Manager.ConnectAll and is safe to call after initialization.
// FailedServers returns a snapshot of servers that failed to connect.
type MCPStatusTracker interface {
	FailedServers() []string
}

// State carries shared infrastructure injected into every plugin at Init time.
// Named State (not Context) to avoid confusion with context.Context.
type State struct {
	Config           Config
	Root             FileGuard         // sandboxed filesystem; nil in the indexer context.
	Printer          printer.Printer   // output printer.
	ReadOnly         bool              // if true, disable file write operations.
	ModeServer       bool              // work in MCP mode or HTTP server mode.
	Stream           bool              // if true, enable streaming for agent responses.
	StreamHandler    stream.Handler    // handler for streaming responses; used when Stream is true.
	SkillStore       SkillStore        // skill storage interface.
	ResponseStore    ResponseStore     // response storage interface (circular buffer with capacity DefaultResponseStoreSize).
	ToolStore        *tools.Store      // universal tool store.
	AgentStore       AgentStore        // agent storage interface.
	RequesterFactory ClientFactory     // HTTP client factory.
	VectorStore      VectorStore       // RAG vector store if RAG enabled.
	MaskService      MaskService       // Mask service.
	WebProcStore     WebProcessorStore // Web processor storage.
	MCPStorage       MCPStorage        // MCP server configuration storage; nil if not initialized.
	MCPStatus        MCPStatusTracker  // MCP connection status tracker; nil if not initialized.
	FlowStore        FlowStore         // flow storage and execution; nil if not initialized.
	AskService       AskService        // human approval service for guarded actions; nil if not initialized.
}

// ConcreteConfig returns the underlying *config.Config if s.Config is of that type.
func (s *State) ConcreteConfig() *config.Config {
	if s == nil || s.Config == nil {
		return nil
	}
	if cfg, ok := s.Config.(*config.Config); ok {
		return cfg
	}
	return nil
}

// Clone returns a shallow copy of State.
func (s *State) Clone() *State {
	if s == nil {
		return nil
	}
	return &State{
		Config:           s.Config,
		Root:             s.Root,
		Printer:          s.Printer,
		ReadOnly:         s.ReadOnly,
		ModeServer:       s.ModeServer,
		Stream:           s.Stream,
		StreamHandler:    s.StreamHandler,
		SkillStore:       s.SkillStore,
		ResponseStore:    s.ResponseStore,
		ToolStore:        s.ToolStore,
		AgentStore:       s.AgentStore,
		RequesterFactory: s.RequesterFactory,
		VectorStore:      s.VectorStore,
		MaskService:      s.MaskService,
		WebProcStore:     s.WebProcStore,
		MCPStorage:       s.MCPStorage,
		MCPStatus:        s.MCPStatus,
		FlowStore:        s.FlowStore,
		AskService:       s.AskService,
	}
}

// PreprocessorFunc is a function that preprocesses text.
// It is called with the raw text and should return the processed text.
type PreprocessorFunc func(ctx context.Context, text string) (string, error)

// Hub is the registration and lifecycle interface passed to Plugin.Init.
// A plugin calls the Register* methods to contribute functionality,
// and Go to enqueue managed background goroutines.
type Hub interface {
	// RegisterChatCommand adds a slash command to the chat REPL.
	RegisterChatCommand(cmd ChatCommand)

	// RegisterPreprocessor adds a text preprocessor that will be applied
	// to text content before it is displayed or processed further.
	// Preprocessors are applied in the order they are registered.
	RegisterPreprocessor(fn PreprocessorFunc)

	// Go enqueues a background goroutine to be started after all plugins
	// have finished Init (i.e. after InitAll returns).
	// Each goroutine receives a context.Context that is cancelled when
	// Hub.Stop() is called. Hub.Stop() blocks until all goroutines return.
	Go(f func(ctx context.Context))

	// Stop cancels all goroutine contexts and waits for them to finish.
	// Called once by main when the program is shutting down.
	Stop()
}

// ChatCommandInput encapsulates all parameters for ChatCommand execution.
// Using a pointer allows optional parameters in the future without breaking API changes.
type ChatCommandInput struct {
	AgentHandler  AgentHandle
	Args          string
	Printer       printer.Printer
	StreamHandler stream.Handler // Optional: commands can stream output via this handler
	// future fields can be added here without breaking changes
}

// ChatCommandResponse is returned by ChatCommand.Execute.
type ChatCommandResponse struct {
	Content  string                         // If not an empty string, it will be passed to the LLM.
	Stdout   string                         // If not an empty string, it will be printed to stdout.
	Exit     bool                           // Exit flag.
	Clear    bool                           // Clear the terminal screen.
	NoLog    bool                           // Don't save response to store.
	Streamed bool                           // Response was already streamed via StreamHandler, don't display again.
	Raw      bool                           // If true, Stdout is rendered as raw text (no markdown processing).
	Language string                         // Programming language for syntax highlighting (e.g., "go", "python").
	Messages []openai.ChatCompletionMessage // Pre-built messages to inject into agent history.
}

// ChatCommand is a slash command available in the chat REPL.
type ChatCommand struct {
	// Name is the primary command name without "/", e.g. "stat".
	// Matching is case-insensitive.
	Name    string
	Aliases []string
	// Help is a one-line description shown in /help output.
	Help string
	// Execute is called when the command is matched.
	Execute func(ctx context.Context, params *ChatCommandInput) (*ChatCommandResponse, error)
}

// AgentHandle is passed to ChatCommand.Execute.
// It exposes the minimal API that slash commands need without giving
// plugins direct access to ChatAgent internals.
type AgentHandle interface {
	// Messages returns a read-only snapshot of conversation history.
	Messages() []openai.ChatCompletionMessage
	// FullMessages returns a read-only snapshot of the archival full log:
	// the complete history that is never compacted or trimmed (unlike
	// Messages, which may return a summarized working context).
	FullMessages() []openai.ChatCompletionMessage
	// SetMessages replaces conversation history.
	SetMessages([]openai.ChatCompletionMessage)
	// Config returns the agent's effective configuration.
	Config() *config.Config
	// Reconfigure OpenAI client
	Reconfigure()
	// Compact runs history compression via the summarizer and replaces
	// the history with the compacted version. An optional mode ("soft" or "full")
	// overrides the configured compact.mode for this invocation.
	Compact(ctx context.Context, mode ...string) error
	// Reset clears conversation history, keeping only the system prompt.
	Reset()
	// TokenUsage returns the actual token usage from the last LLM request:
	// promptTokens, completionTokens, totalTokens.
	TokenUsage() (int, int, int)
}
