package session

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
	"github.com/wmentor/go-magnetar/internal/stream"
)

// Notify kinds emitted to the ACP client. The strings are part of the public
// contract shared with the protocol core.
const (
	// KindMessageChunk carries an incremental LLM text delta.
	KindMessageChunk = "agent_message_chunk"
	// KindThoughtChunk carries an incremental reasoning delta.
	KindThoughtChunk = "agent_thought_chunk"
	// KindToolCall carries the tool call announcement (name, arguments, kind).
	KindToolCall = "tool_call"
	// KindToolCallUpdate carries a per-tool status update
	// ("in_progress", "completed" or "failed").
	KindToolCallUpdate = "tool_call_update"
)

// maxToolOutputBytes caps the tool output text forwarded to the client so a
// huge tool result does not flood the protocol stream.
const maxToolOutputBytes = 64 * 1024

// notifyHandler adapts stream.Handler and stream.ToolLifecycleHandler events
// to the structured notify callback used by the ACP backend contract.
//
// Tool calls are tracked per LLM tool call ID: OnToolCall announces the call
// ("pending"), OnToolStart marks it "in_progress" (or "failed" when the call
// was skipped), and OnToolFinish reports "completed"/"failed" with the tool
// output. OnComplete flushes any calls that never received a finish event
// (defensive: keeps the client from showing eternal spinners).
//
// Lifecycle callbacks may run concurrently from parallel tool execution
// goroutines; mu guards the pending map and serializes notify invocations.
type notifyHandler struct {
	notify acp.NotifyFunc

	mu      sync.Mutex
	pending map[string]openai.ToolCall // toolCallID -> announced call awaiting finish
	seq     int                        // fallback id counter for calls without an LLM id
}

// newNotifyHandler creates a stream.Handler that forwards events to notify.
// A nil notify callback is tolerated: events are still tracked but not sent.
func newNotifyHandler(notify acp.NotifyFunc) stream.Handler {
	return &notifyHandler{
		notify:  notify,
		pending: make(map[string]openai.ToolCall),
	}
}

// subagentHandler adapts a parent notifyHandler for a nested agent (agent_*
// tools, flow steps): tool lifecycle events are forwarded unchanged (each
// call keeps its own ToolCallID, so the client attributes them correctly),
// while text and reasoning deltas are demoted to thought chunks so the
// client does not mix the nested agent's answer into the main agent's reply.
type subagentHandler struct {
	inner *notifyHandler
}

// compile-time checks: the wrapper keeps the tool lifecycle extension.
var (
	_ stream.Handler              = (*subagentHandler)(nil)
	_ stream.ToolLifecycleHandler = (*subagentHandler)(nil)
)

// OnContent forwards a nested agent text delta as a thought chunk.
func (h *subagentHandler) OnContent(ctx context.Context, content string) error {
	return h.inner.OnReasoning(ctx, content)
}

// OnReasoning forwards a nested agent reasoning delta as a thought chunk.
func (h *subagentHandler) OnReasoning(ctx context.Context, content string) error {
	return h.inner.OnReasoning(ctx, content)
}

// OnToolCall forwards the nested agent tool call announcement unchanged.
func (h *subagentHandler) OnToolCall(ctx context.Context, toolCall openai.ToolCall) error {
	return h.inner.OnToolCall(ctx, toolCall)
}

// OnToolStart forwards the nested agent per-tool start event unchanged.
func (h *subagentHandler) OnToolStart(ctx context.Context, toolCall openai.ToolCall, result stream.ToolStartResult) {
	h.inner.OnToolStart(ctx, toolCall, result)
}

// OnToolFinish forwards the nested agent per-tool finish event unchanged.
func (h *subagentHandler) OnToolFinish(ctx context.Context, toolCall openai.ToolCall, output string, err error) {
	h.inner.OnToolFinish(ctx, toolCall, output, err)
}

// OnComplete flushes the nested agent's pending tool calls.
func (h *subagentHandler) OnComplete(ctx context.Context) error {
	return h.inner.OnComplete(ctx)
}

// OnError is a no-op, mirroring notifyHandler: failures are reported via the
// Prompt return value, not streaming notifications.
func (h *subagentHandler) OnError(ctx context.Context, err error) {
	h.inner.OnError(ctx, err)
}

func (h *notifyHandler) emit(ev acp.NotifyEvent) {
	if h.notify != nil {
		h.notify(ev)
	}
}

// OnContent forwards an incremental text delta as an agent message chunk.
func (h *notifyHandler) OnContent(_ context.Context, content string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.emit(acp.NotifyEvent{Kind: KindMessageChunk, Text: content})

	return nil
}

// OnReasoning forwards an incremental reasoning delta as an agent thought chunk.
func (h *notifyHandler) OnReasoning(_ context.Context, content string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.emit(acp.NotifyEvent{Kind: KindThoughtChunk, Text: content})

	return nil
}

// OnToolCall announces a tool call with its id, name, kind, raw arguments and
// file locations, in "pending" status.
func (h *notifyHandler) OnToolCall(_ context.Context, toolCall openai.ToolCall) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	id := h.callID(toolCall)
	h.pending[id] = toolCall

	h.emit(acp.NotifyEvent{
		Kind:       KindToolCall,
		ToolCallID: id,
		Title:      toolCall.Function.Name,
		ToolKind:   toolKind(toolCall.Function.Name),
		Status:     "pending",
		RawInput:   rawInput(toolCall.Function.Arguments),
		Locations:  toolLocations(toolCall.Function.Arguments),
	})

	return nil
}

// OnToolStart marks the call "in_progress" when it is about to execute, or
// "failed" when it was skipped (unknown tool, duplicate, rate limit).
func (h *notifyHandler) OnToolStart(_ context.Context, toolCall openai.ToolCall, result stream.ToolStartResult) {
	h.mu.Lock()
	defer h.mu.Unlock()

	id := h.callID(toolCall)

	if result != stream.ToolStartExecute {
		delete(h.pending, id)
		h.emit(acp.NotifyEvent{
			Kind:       KindToolCallUpdate,
			ToolCallID: id,
			Status:     "failed",
			Content:    "tool call skipped: " + string(result),
		})

		return
	}

	h.emit(acp.NotifyEvent{
		Kind:       KindToolCallUpdate,
		ToolCallID: id,
		Status:     "in_progress",
	})
}

// OnToolFinish reports the final per-tool status with the tool output text.
func (h *notifyHandler) OnToolFinish(_ context.Context, toolCall openai.ToolCall, output string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	id := h.callID(toolCall)
	delete(h.pending, id)

	status := "completed"
	if err != nil {
		status = "failed"
	}

	h.emit(acp.NotifyEvent{
		Kind:       KindToolCallUpdate,
		ToolCallID: id,
		Status:     status,
		Content:    toolOutputText(output, err),
	})
}

// OnComplete flushes tool calls that never received a finish event so the
// client does not keep them pending forever. With per-tool lifecycle events
// this is normally a no-op.
func (h *notifyHandler) OnComplete(_ context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	for id := range h.pending {
		h.emit(acp.NotifyEvent{
			Kind:       KindToolCallUpdate,
			ToolCallID: id,
			Status:     "completed",
		})
	}

	clear(h.pending)

	return nil
}

// OnError is a no-op: prompt failures are reported via the Prompt return value
// (stop reason "refusal" plus the error), not via streaming notifications.
func (h *notifyHandler) OnError(_ context.Context, _ error) {}

// callID returns the tool call id, synthesizing a stable fallback for calls
// that arrive without an LLM-provided id. Must be called with mu held.
func (h *notifyHandler) callID(toolCall openai.ToolCall) string {
	if toolCall.ID != "" {
		return toolCall.ID
	}

	h.seq++

	return "call-" + strconv.Itoa(h.seq)
}

// toolKind maps a go-magnetar tool name to an ACP tool kind.
func toolKind(name string) string {
	switch {
	case name == "file_read" || name == "archive_read":
		return "read"
	case name == "file_write" || name == "edit" || name == "gopls_go_rename_symbol":
		return "edit"
	case name == "exec":
		return "execute"
	case name == "file_list" || name == "system_grep" ||
		strings.HasPrefix(name, "gopls_go_") || strings.HasSuffix(name, "_search") ||
		name == "search" || name == "rag_search" || name == "web_search":
		return "search"
	case strings.HasPrefix(name, "web_fetch") || strings.HasPrefix(name, "github_") ||
		strings.HasPrefix(name, "gitlab_") || strings.HasPrefix(name, "confluence_") ||
		strings.HasPrefix(name, "jira_") || name == "cve" || name == "last_response":
		return "fetch"
	case strings.HasPrefix(name, "agent_") || strings.HasPrefix(name, "flow_"):
		return "think"
	default:
		return "other"
	}
}

// rawInput converts the raw JSON arguments string to json.RawMessage,
// returning nil for empty or invalid JSON.
func rawInput(args string) json.RawMessage {
	if args == "" || !json.Valid([]byte(args)) {
		return nil
	}

	return json.RawMessage(args)
}

// toolLocations extracts file paths from well-known string argument fields.
func toolLocations(args string) []string {
	if args == "" {
		return nil
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(args), &fields); err != nil {
		return nil
	}

	var locations []string

	for _, key := range []string{"path", "filename", "file", "archive_path"} {
		raw, ok := fields[key]
		if !ok {
			continue
		}

		var path string
		if err := json.Unmarshal(raw, &path); err == nil && path != "" {
			locations = append(locations, path)
		}
	}

	return locations
}

// toolOutputText extracts a human-readable output text from the raw tool
// result. Tool results are JSON objects with "status"/"result"/"errors"
// fields; plain strings (e.g. sub-agent answers) are forwarded as-is.
func toolOutputText(output string, err error) string {
	if err != nil {
		return err.Error()
	}

	var resp struct {
		Status string            `json:"status"`
		Result string            `json:"result"`
		Errors map[string]string `json:"errors"`
	}

	if json.Unmarshal([]byte(output), &resp) == nil && resp.Status != "" {
		if resp.Status != "OK" {
			var sb strings.Builder

			sb.WriteString("error (")
			sb.WriteString(resp.Status)
			sb.WriteString(")")

			for k, v := range resp.Errors {
				sb.WriteString(": ")
				sb.WriteString(k)
				sb.WriteString(": ")
				sb.WriteString(v)
			}

			return truncateOutput(sb.String())
		}

		return truncateOutput(resp.Result)
	}

	return truncateOutput(output)
}

// truncateOutput caps the forwarded output text at maxToolOutputBytes.
func truncateOutput(text string) string {
	if len(text) <= maxToolOutputBytes {
		return text
	}

	return text[:maxToolOutputBytes] + "\n... (output truncated)"
}
