package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// completionPicker is the inline file path completion selector.
type completionPicker struct {
	visible   bool
	matches   []string
	selected  int
	prefix    string // the original prefix being completed
	wordStart int    // start position of the word being completed
	wordEnd   int    // end position of the word being completed
}

// updateCompletionPicker updates the completion picker visibility based on completions.
func (m *model) updateCompletionPicker(completions []string, prefix string, wordStart, wordEnd int) {
	if len(completions) == 0 {
		m.hideCompletionPicker()
		return
	}

	m.completionPicker.matches = completions
	m.completionPicker.prefix = prefix
	m.completionPicker.visible = true
	m.completionPicker.selected = 0
	m.completionPicker.wordStart = wordStart
	m.completionPicker.wordEnd = wordEnd
}

// moveCompletionPickerSelection moves the selection up or down.
func (m *model) moveCompletionPickerSelection(delta int) bool { //nolint:unparam // it's ok.
	if !m.completionPicker.visible || len(m.completionPicker.matches) == 0 {
		return false
	}
	n := len(m.completionPicker.matches)
	m.completionPicker.selected = (m.completionPicker.selected + delta + n) % n
	return true
}

// acceptCompletionPicker accepts the currently selected completion.
func (m *model) acceptCompletionPicker() bool {
	if !m.completionPicker.visible || len(m.completionPicker.matches) == 0 {
		return false
	}

	completion := m.completionPicker.matches[m.completionPicker.selected]
	text := m.input.Value()

	// Use stored word boundaries to replace the correct word
	newText := replaceWordAt(text, m.completionPicker.wordStart, m.completionPicker.wordEnd, completion)
	m.setInputValue(newText)
	// Position cursor at end of completed word
	m.input.SetCursor(m.completionPicker.wordStart + len(completion))
	m.hideCompletionPicker()
	return true
}

// hideCompletionPicker hides the completion picker.
func (m *model) hideCompletionPicker() {
	m.completionPicker.visible = false
	m.completionPicker.matches = nil
	m.completionPicker.selected = 0
	m.completionPicker.prefix = ""
	m.completionPicker.wordStart = 0
	m.completionPicker.wordEnd = 0
}

// replaceWordAt replaces the word at the specified position in the text.
// wordStart and wordEnd are rune-based indices.
func replaceWordAt(text string, wordStart, wordEnd int, replacement string) string {
	runes := []rune(text)
	if wordStart < 0 || wordEnd > len(runes) || wordStart > wordEnd {
		return text
	}
	return string(runes[:wordStart]) + replacement + string(runes[wordEnd:])
}

// completionPickerView renders the completion picker.
func (m *model) completionPickerView() string {
	if !m.completionPicker.visible || len(m.completionPicker.matches) == 0 {
		return ""
	}
	return renderCompletionPicker(m.width, m.completionPicker, m.maxPickerRows())
}

// renderCompletionPicker renders the completion picker UI.
func renderCompletionPicker(width int, picker completionPicker, rowLimits ...int) string {
	if width <= 0 || len(picker.matches) == 0 {
		return ""
	}
	maxRows := len(picker.matches) + 2 // heading + matches + footer
	if len(rowLimits) > 0 {
		maxRows = min(maxRows, rowLimits[0])
	}
	if maxRows < 3 {
		return ""
	}
	start, end := pickerWindow(len(picker.matches), picker.selected, maxRows-2)
	contentWidth := max(width-2, 1)

	lines := []string{styLabel.Render("Completions")}
	for i := start; i < end; i++ {
		c := picker.matches[i]
		name := truncate(c, contentWidth-4)
		prefix := "  "
		cmdStyle := styPickerCommand
		if i == picker.selected {
			prefix = styPickerSelected.Render("›") + " "
			cmdStyle = styPickerSelected
		}
		line := prefix + cmdStyle.Render(name)
		lines = append(lines, line)
	}
	footer := fmt.Sprintf("↑↓ select · tab insert · esc close  %d/%d", picker.selected+1, len(picker.matches))
	lines = append(lines, styMuted.Render(truncate(footer, contentWidth)))
	return styPicker.Render(strings.Join(lines, "\n"))
}

// completionPickerHeight returns the height of the completion picker.
func (m *model) completionPickerHeight() int {
	view := m.completionPickerView()
	if view == "" {
		return 0
	}
	return lipgloss.Height(view)
}
