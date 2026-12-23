package plugin

import "context"

// AskService requests human approval for actions that require confirmation
// (e.g., shell commands flagged as "ask" by the security ExecGuard).
//
// Implementations:
//   - printer-based: interactive terminal prompt (TUI / CLI modes);
//   - ACP-based: outgoing "session/request_permission" request to the client.
//
// Ask must return false when the context is cancelled, the user rejects the
// action, or no answer can be obtained (fail-closed).
type AskService interface {
	// Ask shows the message describing what needs approval and returns true
	// only when the action is explicitly approved.
	Ask(ctx context.Context, message string) bool
}
