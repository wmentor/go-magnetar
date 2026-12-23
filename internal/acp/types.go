package acp

import "encoding/json"

// JSON-RPC 2.0 error codes used by the server.
const (
	codeParseError     = -32700
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

// protocolVersion is the only ACP protocol version supported by this server.
const protocolVersion = 1

// rpcRequest is an incoming JSON-RPC 2.0 request or notification.
// A message without ID is a notification; a message without Method is a
// response to an agent-initiated request (Result/Error are then populated).
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcResponse is an outgoing JSON-RPC 2.0 response.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is a JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcNotification is an outgoing JSON-RPC 2.0 notification.
type rpcNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// rpcOutRequest is an outgoing agent-to-client JSON-RPC 2.0 request
// (e.g. "session/request_permission"). The client answers with a response
// carrying the same ID.
type rpcOutRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      uint64 `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// rpcInResponse is an incoming JSON-RPC 2.0 response to an agent-initiated
// request, correlated by ID.
type rpcInResponse struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

// initializeParams are the params of the "initialize" request.
type initializeParams struct {
	ProtocolVersion int `json:"protocolVersion"`
}

// initializeResult is the result of the "initialize" request.
type initializeResult struct {
	ProtocolVersion   int               `json:"protocolVersion"`
	AgentCapabilities agentCapabilities `json:"agentCapabilities"`
	AuthMethods       []any             `json:"authMethods"`
	AgentInfo         implementation    `json:"agentInfo"`
}

// implementation identifies the agent implementation.
type implementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// agentCapabilities describes the capabilities advertised by the agent.
type agentCapabilities struct {
	LoadSession        bool               `json:"loadSession"`
	PromptCapabilities promptCapabilities `json:"promptCapabilities"`
}

// promptCapabilities describes supported prompt content types.
type promptCapabilities struct {
	Image           bool `json:"image"`
	Audio           bool `json:"audio"`
	EmbeddedContext bool `json:"embeddedContext"`
}

// sessionNewParams are the params of the "session/new" request.
type sessionNewParams struct {
	Cwd        string          `json:"cwd"`
	McpServers json.RawMessage `json:"mcpServers,omitempty"`
}

// sessionNewResult is the result of the "session/new" request.
type sessionNewResult struct {
	SessionID string `json:"sessionId"`
}

// sessionLoadParams are the params of the "session/load" request.
// McpServers is accepted and ignored: go-magnetar manages its MCP
// connections itself.
type sessionLoadParams struct {
	SessionID  string          `json:"sessionId"`
	Cwd        string          `json:"cwd"`
	McpServers json.RawMessage `json:"mcpServers,omitempty"`
}

// contentBlock is a single ACP prompt content block.
type contentBlock struct {
	Type     string         `json:"type"`
	Text     string         `json:"text,omitempty"`
	Resource *resourceBlock `json:"resource,omitempty"`
}

// resourceBlock is an embedded resource inside a prompt content block.
type resourceBlock struct {
	Text string `json:"text,omitempty"`
}

// sessionPromptParams are the params of the "session/prompt" request.
type sessionPromptParams struct {
	SessionID string         `json:"sessionId"`
	Prompt    []contentBlock `json:"prompt"`
}

// sessionPromptResult is the result of the "session/prompt" request.
type sessionPromptResult struct {
	StopReason string `json:"stopReason"`
}

// sessionCancelParams are the params of the "session/cancel" notification.
type sessionCancelParams struct {
	SessionID string `json:"sessionId"`
}

// sessionUpdateParams are the params of the outgoing "session/update" notification.
type sessionUpdateParams struct {
	SessionID string `json:"sessionId"`
	Update    any    `json:"update"`
}

// textContent is an ACP text content object.
type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// chunkUpdate is a session update carrying a text chunk
// ("agent_message_chunk" or "agent_thought_chunk").
type chunkUpdate struct {
	SessionUpdate string      `json:"sessionUpdate"`
	Content       textContent `json:"content"`
}

// toolCallUpdate is a session update describing a tool call or its status change.
// Kind maps the tool to an ACP tool kind (read/edit/delete/move/search/execute/
// think/fetch/other); RawInput carries the raw JSON arguments; Content carries
// tool output blocks; Locations lists file paths touched by the call.
type toolCallUpdate struct {
	SessionUpdate string             `json:"sessionUpdate"`
	ToolCallID    string             `json:"toolCallId"`
	Title         string             `json:"title,omitempty"`
	Kind          string             `json:"kind,omitempty"`
	Status        string             `json:"status,omitempty"`
	RawInput      json.RawMessage    `json:"rawInput,omitempty"`
	Content       []toolCallContent  `json:"content,omitempty"`
	Locations     []toolCallLocation `json:"locations,omitempty"`
}

// toolCallContent is a content block attached to a tool call update.
// Type is "content" (Content holds the text) or "diff" (Path/OldText/NewText
// describe a file change).
type toolCallContent struct {
	Type    string      `json:"type"`
	Content textContent `json:"content"`
	Path    string      `json:"path,omitempty"`
	OldText string      `json:"oldText,omitempty"`
	NewText string      `json:"newText,omitempty"`
}

// toolCallLocation references a file path touched by a tool call.
type toolCallLocation struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

// fsReadParams are the params of the "fs/read_text_file" request.
type fsReadParams struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
}

// fsReadResult is the result of the "fs/read_text_file" request.
type fsReadResult struct {
	Content string `json:"content"`
}

// fsWriteParams are the params of the "fs/write_text_file" request.
type fsWriteParams struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
	Content   string `json:"content"`
}

// permissionOption is a single option offered in a permission request.
type permissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// permissionParams are the params of the outgoing "session/request_permission"
// agent-to-client request.
type permissionParams struct {
	SessionID string             `json:"sessionId"`
	ToolCall  permissionToolCall `json:"toolCall"`
	Options   []permissionOption `json:"options"`
}

// permissionToolCall describes the tool call awaiting permission.
type permissionToolCall struct {
	ToolCallID string `json:"toolCallId"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
}

// permissionOutcome is the outcome of a permission request.
type permissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

// permissionResult is the result of the "session/request_permission" request.
type permissionResult struct {
	Outcome permissionOutcome `json:"outcome"`
}
