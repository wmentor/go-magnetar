package session

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
)

// maxTitleRunes caps auto-generated session titles. Titles are truncated at
// a word boundary with an ellipsis when they exceed the limit.
const maxTitleRunes = 80

// compile-time check: Manager satisfies the optional ACP titler extension.
var _ acp.SessionTitler = (*Manager)(nil)

// deriveTitle builds a human-readable session title from the conversation
// history: the first user message with a non-empty text content, whitespace
// collapsed and truncated to maxTitleRunes at a word boundary. It never
// calls an LLM. Returns an empty string when no user text exists yet.
//
// The history stores the processed input (after preprocessors), which is
// what the user effectively asked; command-like inputs are skipped so a
// session started with a slash command gets the first real question instead.
func deriveTitle(msgs []openai.ChatCompletionMessage) string {
	for _, msg := range msgs {
		if msg.Role != openai.ChatMessageRoleUser {
			continue
		}

		text := msg.Content
		if text == "" && len(msg.MultiContent) > 0 {
			text = multiContentText(msg.MultiContent)
		}

		text = collapseWhitespace(text)
		if text == "" || strings.HasPrefix(text, "/") {
			continue
		}

		return truncateTitle(text, maxTitleRunes)
	}

	return ""
}

// collapseWhitespace replaces every run of whitespace (including newlines)
// with a single space and trims the result.
func collapseWhitespace(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// truncateTitle shortens text to at most limit runes, cutting at the last
// word boundary and appending an ellipsis. Text within the limit is
// returned unchanged.
func truncateTitle(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}

	cut := runes[:limit]

	// Back off to the last space so words are not split; if the first word
	// alone exceeds the limit, hard-cut instead.
	if idx := lastSpace(cut); idx > 0 {
		cut = cut[:idx]
	}

	return strings.TrimRightFunc(string(cut), unicode.IsSpace) + "…"
}

// lastSpace returns the index of the last whitespace rune, or -1.
func lastSpace(runes []rune) int {
	for i, r := range slices.Backward(runes) {
		if unicode.IsSpace(r) {
			return i
		}
	}

	return -1
}

// SetTitle sets a manual session title, overriding the auto-generated one.
// The title is whitespace-collapsed and truncated like auto titles. An
// empty title clears the manual override (the auto title, if any, applies
// again). The change is persisted best-effort when the session has a
// history file; sessions without a file keep the title in memory only.
//
// Unknown session IDs return ErrUnknownSession; non-canonical-UUID IDs
// return ErrInvalidSessionID. Both additionally wrap the protocol-core
// sentinels so the ACP layer maps them to invalid params.
func (m *Manager) SetTitle(sessionID, title string) error {
	parsed, err := uuid.Parse(sessionID)
	if err != nil || parsed.String() != sessionID {
		return fmt.Errorf("acp/session: set title %q: %w: %w", sessionID, ErrInvalidSessionID, acp.ErrInvalidSessionID)
	}

	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	m.mu.Unlock()

	if !ok {
		return fmt.Errorf("acp/session: set title %q: %w: %w", sessionID, ErrUnknownSession, acp.ErrUnknownSession)
	}

	title = truncateTitle(collapseWhitespace(title), maxTitleRunes)

	s.titleMu.Lock()
	s.manualTitle = title
	effective := s.titleLocked()
	s.titleMu.Unlock()

	// Persist immediately when a history file already exists, so the
	// manual title survives eviction/restart even before the next prompt.
	// The prompt lock guards FullMessages() against an in-flight prompt.
	if m.store != nil && m.hasPersistedFile(sessionID) {
		s.mu.Lock()
		err := m.store.save(sessionID, s.cwd, effective, s.agent.FullMessages())
		s.mu.Unlock()

		if err != nil && m.state.Printer != nil {
			m.state.Printer.Warn("acp/session: persist session title failed", "session", sessionID, "err", err)
		}
	}

	return nil
}

// titleLocked returns the effective session title: the manual override when
// set, otherwise the auto-generated one. Callers must hold s.titleMu.
func (s *session) titleLocked() string {
	if s.manualTitle != "" {
		return s.manualTitle
	}

	return s.autoTitle
}

// currentTitle returns the effective session title under titleMu, without
// blocking behind an in-flight prompt.
func (s *session) currentTitle() string {
	s.titleMu.Lock()
	defer s.titleMu.Unlock()

	return s.titleLocked()
}

// setAutoTitle records the auto-generated title if none is set yet. It
// reports whether the title was newly assigned.
func (s *session) setAutoTitle(title string) bool {
	s.titleMu.Lock()
	defer s.titleMu.Unlock()

	if s.autoTitle != "" || title == "" {
		return false
	}

	s.autoTitle = title

	return true
}
