package tui

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// handleKey processes keyboard input.
func (m *model) handleKey(msg tea.KeyMsg) []tea.Cmd {
	var cmds []tea.Cmd
	key := msg.String()

	if key == "ctrl+c" || key == "ctrl+d" {
		m.quitting = true
		cmds = append(cmds, tea.Quit)
		return cmds
	}

	// Handle ask mode - when waiting for user confirmation
	if m.askPending {
		return m.handleAskKey(msg)
	}

	switch key {
	case "esc":
		if m.busy {
			// Cancel the current operation
			m.cancelMu.Lock()
			if m.cancelFunc != nil {
				m.cancelFunc()
				m.cancelFunc = nil
			}
			m.cancelMu.Unlock()
			m.busy = false
			m.currentActivity = ""
			m.appendBlock(noticeBlock{text: styWarn.Render("⚠ Request cancelled")})
			m.layout()
		} else if m.picker.visible {
			m.hidePicker()
			m.layout()
		} else if m.completionPicker.visible {
			m.hideCompletionPicker()
			m.layout()
		}
	case "enter":
		return m.handleEnter()
	case "shift+enter", "alt+enter", "ctrl+j":
		m.input.InsertString("\n")
		m.updatePicker()
		m.syncInputHeight()
	case "up":
		if m.picker.visible {
			m.movePickerSelection(-1)
		} else if m.completionPicker.visible {
			m.moveCompletionPickerSelection(-1)
		} else if record := m.history.Prev(); record != "" {
			m.setInputValue(record)
		}
	case "down":
		if m.picker.visible {
			m.movePickerSelection(1)
		} else if m.completionPicker.visible {
			m.moveCompletionPickerSelection(1)
		} else {
			record := m.history.Next()
			m.setInputValue(record)
		}
	case "pgup":
		m.viewport.SetYOffset(max(0, m.viewport.YOffset-m.viewport.Height/2))
	case "pgdown":
		m.viewport.SetYOffset(m.viewport.YOffset + m.viewport.Height/2)
	case "shift+up":
		m.viewport.SetYOffset(max(0, m.viewport.YOffset-1))
	case "shift+down":
		m.viewport.SetYOffset(m.viewport.YOffset + 1)
	case "shift+home":
		m.viewport.GotoTop()
	case "shift+end":
		m.viewport.GotoBottom()
	case "tab":
		if m.acceptPicker() {
			break
		}
		if m.picker.visible {
			// Multiple matches with no common prefix - cycle through picker
			m.movePickerSelection(1)
			break
		}
		if m.completionPicker.visible {
			// Cycle through completion options
			m.moveCompletionPickerSelection(1)
			break
		}
		// Try file path completion
		m.handleTabCompletion()
	case "ctrl+l":
		m.blocks = nil
		m.rendered = nil
		m.refreshViewport()
	case "ctrl+a":
		m.input.CursorStart()
		m.input, _ = m.input.Update(nil)
		m.syncInputHeight()
	case "ctrl+e":
		m.input.CursorEnd()
		m.input, _ = m.input.Update(nil)
		m.syncInputHeight()
	default:
		// Intercept paste events before they reach the textarea.
		if cmd := m.handlePaste(msg); cmd != nil {
			// Paste was handled; do not pass to textarea.
			break
		}
		cmds = append(cmds, m.updateInput(msg))
	}
	return cmds
}

// handleEnter processes the Enter key.
func (m *model) handleEnter() []tea.Cmd {
	text := strings.TrimSpace(m.input.Value())
	if text == "" {
		return nil
	}

	// Replace paste placeholders with actual content
	if len(m.pasteBuffer) > 0 {
		text = replacePastePlaceholders(text, m.pasteBuffer)
		m.resetPasteState()
	}

	// If completion picker is visible, accept the current selection
	if m.completionPicker.visible {
		m.acceptCompletionPicker()
		return nil
	}

	// If picker is visible, accept the selected command
	if m.picker.visible && len(m.picker.matches) > 0 {
		// Try to accept (will succeed if single match or input matches selected command)
		if m.acceptPicker() {
			return nil
		}
		// Multiple matches with no common prefix - accept currently selected command
		cmd := m.picker.matches[m.picker.selected].cmd
		m.input.SetValue(cmd)
		m.picker = commandPicker{dismissedFor: cmd}
		m.layout()
		return nil
	}

	// Handle slash commands.
	if after, ok := strings.CutPrefix(text, "/"); ok {
		// Check for exit/quit commands
		cmd := strings.ToLower(after)
		if cmd == "exit" || cmd == "quit" {
			m.quitting = true
			return []tea.Cmd{tea.Quit}
		}
		// Check for clear command
		if cmd == "clear" {
			m.blocks = nil
			m.rendered = nil
			m.refreshViewport()
			m.resetInput()
			return nil
		}
		// Save to history
		m.history.Add(text)
		// Display the command in transcript
		m.appendBlock(slashCommandBlock{text: text})
		m.resetInput()
		m.busy = true
		m.busySince = time.Now()
		return []tea.Cmd{m.handleCommand(text)}
	}

	// Check for exit/quit commands without slash
	trimLine := strings.TrimSpace(text)
	if trimLine == "exit" || trimLine == "quit" {
		m.quitting = true
		return []tea.Cmd{tea.Quit}
	}

	// Check for clear command without slash
	if trimLine == "clear" {
		m.blocks = nil
		m.rendered = nil
		m.refreshViewport()
		m.resetInput()
		return nil
	}

	// Check if this is a shell command.
	parts := strings.SplitN(trimLine, " ", 2)
	name := parts[0]

	// Skip if it looks like a question or has uppercase (likely natural language).
	if name == "what" || name == "where" || strings.ToLower(name) != name {
		// Fall through to normal agent query.
	} else if m.isShellCommand(name) {
		// This is a shell command.
		if m.busy {
			m.appendBlock(noticeBlock{text: "Please wait for current request to complete"})
			return nil
		}
		// Save to history
		if text != "" {
			m.history.Add(text)
		}
		// Display the command in transcript
		m.appendBlock(shellCommandBlock{text: text})
		m.resetInput()
		m.busy = true
		m.busySince = time.Now()
		return []tea.Cmd{m.handleShellCommand(text)}
	}

	// Normal user input.
	if m.busy {
		m.appendBlock(noticeBlock{text: "Please wait for current request to complete"})
		return nil
	}

	// Save to history
	if text != "" {
		m.history.Add(text)
	}

	m.resetInput()
	m.appendBlock(userBlock{text: text})
	m.busy = true
	m.busySince = time.Now()
	m.spin.Style = lipgloss.NewStyle().Foreground(colDotThinking)
	return []tea.Cmd{m.startSend(text)}
}

// updateInput passes the message to the textarea.
func (m *model) updateInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.updatePicker()
	m.hideCompletionPicker() // Hide completion picker on any input change
	m.syncInputHeight()
	return cmd
}

// handleMouse processes mouse events for viewport scrolling and text selection.
func (m *model) handleMouse(msg tea.MouseMsg) []tea.Cmd { //nolint:unparam // it's ok.
	// Handle mouse wheel for scrolling the viewport.
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.viewport.SetYOffset(max(0, m.viewport.YOffset-3))
		if m.selecting {
			m.refreshViewport()
		}
	case tea.MouseButtonWheelDown:
		m.viewport.SetYOffset(m.viewport.YOffset + 3)
		if m.selecting {
			m.refreshViewport()
		}
	}

	// Handle text selection with left mouse button
	switch msg.Action {
	case tea.MouseActionPress:
		if msg.Button == tea.MouseButtonLeft {
			m.selecting = true
			// msg.Y is relative to viewport, need to add viewport scroll offset
			// to get content coordinates
			contentY := msg.Y + m.viewport.YOffset
			m.selStart = struct{ x, y int }{x: msg.X, y: contentY}
			m.selEnd = m.selStart
			m.refreshViewport()
		}

	case tea.MouseActionMotion:
		if m.selecting {
			// msg.Y is relative to viewport, need to add viewport scroll offset
			contentY := msg.Y + m.viewport.YOffset
			m.selEnd = struct{ x, y int }{x: msg.X, y: contentY}
			m.refreshViewport()
		}

	case tea.MouseActionRelease:
		if msg.Button == tea.MouseButtonLeft && m.selecting {
			m.selecting = false
			// msg.Y is relative to viewport, need to add viewport scroll offset
			contentY := msg.Y + m.viewport.YOffset
			m.selEnd = struct{ x, y int }{x: msg.X, y: contentY}
			// Copy selected text to clipboard
			if text := m.getSelectedText(); strings.TrimSpace(text) != "" {
				if err := clipboard.WriteAll(text); err != nil {
					// Silently ignore clipboard errors
					_ = err
				} else {
					// Show notification that text was copied
					m.appendBlock(noticeBlock{text: styOK.Render("✓ Copied to clipboard")})
				}
			}
			// Reset selection after copying
			m.selStart = struct{ x, y int }{x: 0, y: 0}
			m.selEnd = struct{ x, y int }{x: 0, y: 0}
			m.refreshViewport()
		}
	}

	return nil
}

// handleAskKey processes keyboard input when waiting for user confirmation.
func (m *model) handleAskKey(msg tea.KeyMsg) []tea.Cmd {
	key := msg.String()

	switch key {
	case "enter":
		// Get the input text
		text := strings.TrimSpace(m.input.Value())

		// Send the answer to the waiting goroutine
		if m.askResult != nil {
			m.askResult <- text
		}

		// Reset ask state
		m.askPending = false
		m.askQuestion = ""
		m.askResult = nil

		// Clear input
		m.resetInput()
		m.layout()

	case "esc":
		// Send empty answer (treated as "no")
		if m.askResult != nil {
			m.askResult <- ""
		}

		// Reset ask state
		m.askPending = false
		m.askQuestion = ""
		m.askResult = nil

		// Clear input
		m.resetInput()
		m.layout()

	default:
		// Pass other keys to the textarea
		return []tea.Cmd{m.updateInput(msg)}
	}

	return nil
}

// handleTabCompletion handles tab completion for file paths.
func (m *model) handleTabCompletion() {
	text := m.input.Value()
	if text == "" {
		return
	}

	// Get the last word for completion
	words := strings.Fields(text)
	if len(words) == 0 {
		return
	}

	lastWord := words[len(words)-1]
	completions := completeFilePath(lastWord)

	if len(completions) == 0 {
		m.hideCompletionPicker()
		return
	}

	if len(completions) == 1 {
		// Single completion - replace the last word
		completion := completions[0]

		// Check if it's a directory and add separator
		expandedPath := completion
		if strings.HasPrefix(completion, "~") {
			if expanded, err := expandTilde(completion); err == nil {
				expandedPath = expanded
			}
		}
		if info, err := os.Stat(expandedPath); err == nil && info.IsDir() {
			if !strings.HasSuffix(completion, string(filepath.Separator)) {
				completion += string(filepath.Separator)
			}
		}

		words[len(words)-1] = completion
		m.setInputValue(strings.Join(words, " "))
		m.hideCompletionPicker()
	} else {
		// Multiple completions - show picker
		// First, apply common prefix if it's longer than current input
		commonPrefix := findCommonPrefix(completions)
		if commonPrefix != "" && commonPrefix != lastWord {
			words[len(words)-1] = commonPrefix
			m.setInputValue(strings.Join(words, " "))
		}
		// Show completion picker with all options
		m.updateCompletionPicker(completions, lastWord)
		m.layout()
	}
}

// setInputValue replaces the input text, moves the cursor to the end and
// repositions the textarea viewport so the cursor stays visible.
// textarea only repositions its view inside Update, so a no-op message is sent.
func (m *model) setInputValue(s string) {
	m.input.SetValue(s)
	m.input.CursorEnd()
	m.input, _ = m.input.Update(nil)
	m.syncInputHeight()
}
