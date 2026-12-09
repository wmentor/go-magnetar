package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
)

// pasteThreshold is the maximum number of runes for pasted text to be
// inserted directly. Longer text or text containing special characters
// (newlines, tabs) is replaced with a placeholder.
const pasteThreshold = 32

// pastePlaceholderRe matches [PASTE-N] placeholders in text.
var pastePlaceholderRe = regexp.MustCompile(`\[PASTE-(\d+)\]`)

// replacePastePlaceholders replaces [PASTE-N] placeholders in text with the
// actual content from the buffer. If N > len(buffer), the placeholder is
// left as-is (user typed it manually).
func replacePastePlaceholders(text string, buffer []string) string {
	if len(buffer) == 0 {
		return text
	}

	return pastePlaceholderRe.ReplaceAllStringFunc(text, func(match string) string {
		// Extract the number from [PASTE-N]
		submatch := pastePlaceholderRe.FindStringSubmatch(match)
		if len(submatch) < 2 {
			return match
		}

		n, err := strconv.Atoi(submatch[1])
		if err != nil {
			return match
		}

		// N is 1-indexed, buffer is 0-indexed
		if n < 1 || n > len(buffer) {
			return match // Leave as-is if out of range
		}

		return buffer[n-1]
	})
}

// shouldUsePlaceholder returns true if the pasted text should be replaced
// with a placeholder (too long or contains special characters).
func shouldUsePlaceholder(text string) bool {
	runeCount := len([]rune(text))
	hasSpecialChars := strings.ContainsAny(text, "\n\r\t")
	return runeCount > pasteThreshold || hasSpecialChars
}

// formatPastePlaceholder returns the placeholder string for the given index.
func formatPastePlaceholder(index int) string {
	return fmt.Sprintf("[PASTE-%d]", index)
}

// handlePaste intercepts paste events and replaces long/multiline content with placeholders.
// Returns a tea.Cmd if paste was handled, nil if the message should be passed to textarea.
func (m *model) handlePaste(msg tea.KeyMsg) tea.Cmd {
	// Check if this is a bracketed paste (terminal sends \x1b[200~ ... \x1b[201~)
	// Bubble Tea v1.3.10 sets msg.Paste = true for bracketed paste
	if msg.Paste {
		// Extract pasted text from runes
		text := string(msg.Runes)
		return m.processPasteContent(text)
	}

	// Check if this is Ctrl+V
	key := msg.String()
	if key == "ctrl+v" {
		// Read clipboard asynchronously
		return func() tea.Msg {
			text, err := clipboard.ReadAll()
			if err != nil || text == "" {
				return nil
			}
			return pasteMsg{text: text}
		}
	}

	return nil
}

// processPasteContent handles the paste logic (threshold check, placeholder insertion).
func (m *model) processPasteContent(text string) tea.Cmd {
	if shouldUsePlaceholder(text) {
		// Store in buffer and insert placeholder
		m.pasteBuffer = append(m.pasteBuffer, text)
		m.pasteCount++
		placeholder := formatPastePlaceholder(m.pasteCount)
		m.input.InsertString(placeholder)
	} else {
		// Insert directly
		m.input.InsertString(text)
	}
	return func() tea.Msg { return nil } // Return no-op to signal paste was handled
}

// resetPasteState clears the paste buffer and counter.
func (m *model) resetPasteState() {
	m.pasteBuffer = m.pasteBuffer[:0] // reuse underlying array
	m.pasteCount = 0
}

// pasteMsg is used to deliver clipboard content asynchronously.
type pasteMsg struct {
	text string
}
