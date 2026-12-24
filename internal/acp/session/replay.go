package session

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
)

// ErrLoadNotSupported is returned by SessionMessages when the manager was
// created without a persistence store, so no history can be replayed.
var ErrLoadNotSupported = errors.New("acp/session: session loading not supported")

// compile-time check: Manager satisfies the optional ACP loader extension.
var _ acp.SessionLoader = (*Manager)(nil)

// SessionMessages returns the stored conversation of a registered session as
// plain acp.ReplayMessage values for the ACP session/load history replay.
// It is the SessionLoader adapter over LoadSession: the protocol layer calls
// it only after a successful LoadSession. Managers without a persistence
// store return ErrLoadNotSupported.
//
// The history is read under the per-session prompt lock so it never races an
// in-flight prompt mutating the agent messages.
func (m *Manager) SessionMessages(sessionID string) ([]acp.ReplayMessage, error) {
	if m.store == nil {
		return nil, fmt.Errorf("acp/session: session messages %q: %w", sessionID, ErrLoadNotSupported)
	}

	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	m.mu.Unlock()

	if !ok {
		return nil, fmt.Errorf("acp/session: session messages %q: %w", sessionID, ErrUnknownSession)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Replay the archival full log, not the compacted working context:
	// the client must see the complete conversation, and every replayed
	// tool_call_update must have its originating tool_call announcement.
	return replayMessages(s.agent.FullMessages()), nil
}

// replayMessages converts stored chat messages to the plain replay types of
// the protocol core. Multi-part content is flattened to its text parts;
// reasoning content is not replayed (the protocol core skips thoughts).
func replayMessages(msgs []openai.ChatCompletionMessage) []acp.ReplayMessage {
	result := make([]acp.ReplayMessage, 0, len(msgs))

	for _, msg := range msgs {
		rm := acp.ReplayMessage{
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCallID: msg.ToolCallID,
		}

		if rm.Content == "" && len(msg.MultiContent) > 0 {
			rm.Content = multiContentText(msg.MultiContent)
		}

		for _, call := range msg.ToolCalls {
			rm.ToolCalls = append(rm.ToolCalls, acp.ReplayToolCall{
				ID:        call.ID,
				Name:      call.Function.Name,
				Arguments: call.Function.Arguments,
			})
		}

		result = append(result, rm)
	}

	return result
}

// multiContentText flattens multi-part message content to plain text,
// joining the text parts with newlines. Non-text parts are skipped.
func multiContentText(parts []openai.ChatMessagePart) string {
	var sb strings.Builder

	for _, part := range parts {
		if part.Type != openai.ChatMessagePartTypeText || part.Text == "" {
			continue
		}

		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}

		sb.WriteString(part.Text)
	}

	return sb.String()
}
