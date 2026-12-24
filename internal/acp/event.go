package acp

import "encoding/json"

// KindSessionInfoUpdate is the notify kind announcing changed session
// metadata (currently the auto-generated Title after the first prompt),
// forwarded as the ACP session_info_update session update.
const KindSessionInfoUpdate = "session_info_update"

// KindCompaction is the notify kind announcing that the agent compacted its
// working context (history summarization). Text carries a human-readable
// notice; Meta carries "before"/"after" working-context message counts.
// The persisted full history is NOT affected by compaction.
const KindCompaction = "compaction"

// NotifyEvent is a single streaming update emitted by a SessionBackend during
// a prompt. It uses only plain types so the protocol core stays decoupled from
// agent internals.
//
// Kind is one of "agent_message_chunk", "agent_thought_chunk", "tool_call",
// "tool_call_update", "session_info_update".
//
// For "session_info_update", Title carries the new session title.
//
// For chunk kinds, Text carries the incremental text delta.
//
// For tool kinds, ToolCallID identifies the tool call end-to-end (the LLM tool
// call ID); Title is the tool name, Kind maps the tool to an ACP tool kind
// (read/edit/execute/...), Status is the ACP tool call status
// (pending/in_progress/completed/failed), RawInput carries the raw JSON
// arguments, Locations lists file paths touched by the call and Content
// carries the tool output text (on completion).
type NotifyEvent struct {
	Kind       string
	Text       string
	ToolCallID string
	Title      string
	ToolKind   string
	Status     string
	RawInput   json.RawMessage
	Locations  []string
	Content    string
	// Meta carries optional structured details (e.g. compaction message
	// counts). Forwarded as the ACP _meta extension field when non-empty.
	Meta map[string]any
}

// NotifyFunc receives streaming updates during a prompt. It may be invoked
// concurrently from multiple tool execution goroutines; implementations must
// be safe for concurrent use.
type NotifyFunc func(ev NotifyEvent)
