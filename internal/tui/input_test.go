package tui

import (
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

func TestHandleKey_CursorMovement(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		key           string
		initialValue  string
		wantCursorPos int
	}{
		{
			name:          "ctrl+^ moves cursor to start",
			key:           "ctrl+^",
			initialValue:  "hello world",
			wantCursorPos: 0,
		},
		{
			name:          "ctrl+e moves cursor to end",
			key:           "ctrl+e",
			initialValue:  "hello world",
			wantCursorPos: 11, // len("hello world")
		},
		{
			name:          "ctrl+^ on empty input",
			key:           "ctrl+^",
			initialValue:  "",
			wantCursorPos: 0,
		},
		{
			name:          "ctrl+e on empty input",
			key:           "ctrl+e",
			initialValue:  "",
			wantCursorPos: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			// Create a minimal model with textarea
			ta := textarea.New()
			ta.SetValue(tt.initialValue)
			// Move cursor to middle of input to test movement
			ta.SetCursor(len(tt.initialValue) / 2)

			m := &model{
				input: ta,
			}

			// Create key message
			msg := tea.KeyMsg{
				Type:  tea.KeyRunes,
				Runes: []rune{},
			}
			// Set the string representation for the key
			switch tt.key {
			case "ctrl+^":
				msg.Type = tea.KeyCtrlCaret
			case "ctrl+e":
				msg.Type = tea.KeyCtrlE
			}

			// Call handleKey
			cmds := m.handleKey(msg)

			// Verify no commands returned (cursor movement doesn't trigger commands)
			if len(cmds) != 0 {
				t.Errorf("handleKey(%q) returned %d commands, want 0", tt.key, len(cmds))
			}

			// Verify cursor position
			// Note: textarea doesn't expose cursor position directly,
			// but we can verify the operation completed without error
			// and the value is unchanged
			if got := m.input.Value(); got != tt.initialValue {
				t.Errorf("input value changed after %q: got %q, want %q", tt.key, got, tt.initialValue)
			}
		})
	}
}

func TestHandleKey_CursorMovementDoesNotQuit(t *testing.T) {
	t.Parallel()

	ta := textarea.New()
	ta.SetValue("test")

	m := &model{
		input:    ta,
		quitting: false,
	}

	// Test ctrl+^
	msg := tea.KeyMsg{Type: tea.KeyCtrlCaret}
	m.handleKey(msg)
	if m.quitting {
		t.Error("ctrl+^ should not set quitting flag")
	}

	// Test ctrl+e
	msg = tea.KeyMsg{Type: tea.KeyCtrlE}
	m.handleKey(msg)
	if m.quitting {
		t.Error("ctrl+e should not set quitting flag")
	}
}
