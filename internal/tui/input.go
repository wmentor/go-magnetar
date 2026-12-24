package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// profileCommand is the chat command for switching configuration profiles.
const profileCommand = "/profile"

// skillCommand is the chat command for loading/activating skills.
const skillCommand = "/skill"

// skillCommandAlias is the short alias for the skill command.
const skillCommandAlias = "/sk"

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
		// Special case: if input is exactly "/profile", "/skill", or "/sk" (case-insensitive) and
		// completion picker is not visible, skip command picker and go directly
		// to name completion. The completion picker check ensures that
		// subsequent Tab presses cycle through options instead of re-triggering.
		if !m.completionPicker.visible {
			trimmedInput := strings.TrimSpace(m.input.Value())
			if strings.EqualFold(trimmedInput, profileCommand) ||
				strings.EqualFold(trimmedInput, skillCommand) ||
				strings.EqualFold(trimmedInput, skillCommandAlias) {
				m.hidePicker()
				m.handleTabCompletion()
				break
			}
		}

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

// handleTabCompletion handles tab completion for file paths and command arguments.
func (m *model) handleTabCompletion() {
	text := m.input.Value()
	if text == "" {
		return
	}

	// Get cursor position
	// For multi-line text, we need to calculate the absolute position
	lineInfo := m.input.LineInfo()
	currentLine := m.input.Line()

	// Calculate absolute cursor position by summing rune counts of previous lines
	// Use rune count (not byte length) to match CharOffset which is rune-based
	cursorAbsPos := 0
	lines := strings.Split(text, "\n")
	for i := 0; i < currentLine && i < len(lines); i++ {
		cursorAbsPos += utf8.RuneCountInString(lines[i]) + 1 // +1 for newline
	}
	cursorAbsPos += lineInfo.CharOffset

	// Find word boundaries at cursor position (rune-based)
	wordStart, wordEnd := findWordAtCursor(text, cursorAbsPos)
	runes := []rune(text)
	targetWord := string(runes[wordStart:wordEnd])

	// Check if we're completing arguments for /profile command
	words := strings.Fields(text)
	if len(words) == 0 {
		return
	}

	// Determine which word the cursor is on
	wordIdx := wordIndexAtPosition(text, cursorAbsPos)

	var completions []string
	isProfileCmd := strings.EqualFold(words[0], profileCommand)
	isSkillCmd := strings.EqualFold(words[0], skillCommand) || strings.EqualFold(words[0], skillCommandAlias)
	textRuneCount := utf8.RuneCountInString(text)

	// Special case: "/profile" without space - complete profile names with empty target
	if isProfileCmd && len(words) == 1 && cursorAbsPos == textRuneCount && !strings.HasSuffix(text, " ") {
		// Cursor is at end of "/profile" with no space - treat as starting new argument
		targetWord = ""
		if m.cfg != nil {
			profiles := m.cfg.Profiles()
			completions = completeName(targetWord, profiles)
		}
	} else if isProfileCmd && wordIdx == 1 {
		// Completing the first argument (profile name) - cursor is on the profile name
		if m.cfg != nil {
			profiles := m.cfg.Profiles()
			completions = completeName(targetWord, profiles)
		}
	} else if isSkillCmd && len(words) == 1 && cursorAbsPos == textRuneCount && !strings.HasSuffix(text, " ") {
		// Cursor is at end of "/skill" or "/sk" with no space - treat as starting new argument
		targetWord = ""
		if m.state != nil && m.state.SkillStore != nil {
			skills := m.getEnabledSkillNames()
			completions = completeName(targetWord, skills)
		}
	} else if isSkillCmd && wordIdx == 1 {
		// Completing the first argument (skill name) - cursor is on the skill name
		if m.state != nil && m.state.SkillStore != nil {
			skills := m.getEnabledSkillNames()
			completions = completeName(targetWord, skills)
		}
	} else {
		// Default to file path completion
		completions = completeFilePath(targetWord)
	}

	if len(completions) == 0 {
		m.hideCompletionPicker()
		return
	}

	if len(completions) == 1 {
		// Single completion - apply it
		completion := completions[0]

		// For file path completions, add trailing separator for directories
		isProfileCompletion := isProfileCmd && wordIdx == 1
		isSkillCompletion := isSkillCmd && wordIdx == 1
		if !isProfileCompletion && !isSkillCompletion {
			completion = addTrailingSeparator(completion)
		}

		// Special case: "/profile", "/skill", or "/sk" without space - append with space
		// Only apply when completing the command itself (len(words) == 1), not when completing arguments
		if (isProfileCmd || isSkillCmd) && len(words) == 1 && cursorAbsPos == textRuneCount && !strings.HasSuffix(text, " ") {
			newText := text + " " + completion
			m.setInputValue(newText)
			// Position cursor at end of completed word
			m.input.SetCursor(textRuneCount + 1 + utf8.RuneCountInString(completion))
		} else {
			// Replace the word at cursor position
			newText := replaceWordAt(text, wordStart, wordEnd, completion)
			m.setInputValue(newText)
			// Position cursor at end of completed word
			m.input.SetCursor(wordStart + utf8.RuneCountInString(completion))
		}
		m.hideCompletionPicker()
		return
	}

	// Multiple completions - show picker
	// First, apply common prefix if it's longer than current input
	commonPrefix := findCommonPrefix(completions)

	// Special case: "/profile", "/skill", or "/sk" without space - append with space
	// Only apply when completing the command itself (len(words) == 1), not when completing arguments
	if commonPrefix != "" && commonPrefix != targetWord {
		// Apply common prefix
		if (isProfileCmd || isSkillCmd) && len(words) == 1 && cursorAbsPos == textRuneCount && !strings.HasSuffix(text, " ") {
			// Special case: command without space
			newText := text + " " + commonPrefix
			m.setInputValue(newText)
			// Update word boundaries after applying common prefix
			wordStart = textRuneCount + 1 // after the space
			wordEnd = wordStart + utf8.RuneCountInString(commonPrefix)
			// Position cursor at end of common prefix
			m.input.SetCursor(wordEnd)
		} else {
			newText := replaceWordAt(text, wordStart, wordEnd, commonPrefix)
			m.setInputValue(newText)
			// Update word boundaries after applying common prefix
			wordEnd = wordStart + utf8.RuneCountInString(commonPrefix)
			// Position cursor at end of common prefix
			m.input.SetCursor(wordEnd)
		}
	}

	m.updateCompletionPicker(completions, targetWord, wordStart, wordEnd)
	m.layout()
}

// addTrailingSeparator adds a trailing separator to a path if it's a directory.
func addTrailingSeparator(path string) string {
	expandedPath := path
	if strings.HasPrefix(path, "~") {
		if expanded, err := expandTilde(path); err == nil {
			expandedPath = expanded
		}
	}
	if info, err := os.Stat(expandedPath); err == nil && info.IsDir() {
		if !strings.HasSuffix(path, string(filepath.Separator)) {
			return path + string(filepath.Separator)
		}
	}
	return path
}

// getEnabledSkillNames returns a list of enabled skill names from the skill store.
func (m *model) getEnabledSkillNames() []string {
	if m.state == nil || m.state.SkillStore == nil {
		return nil
	}

	skills, err := m.state.SkillStore.List(context.Background())
	if err != nil {
		return nil
	}

	var names []string
	for _, skill := range skills {
		if skill.Enable {
			names = append(names, skill.Name)
		}
	}
	return names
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
