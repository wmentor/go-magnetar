package tui

import (
	"testing"
)

func TestCompletionPicker(t *testing.T) {
	t.Parallel()

	t.Run("updateCompletionPicker with empty completions", func(t *testing.T) {
		t.Parallel()
		m := &model{}
		m.updateCompletionPicker([]string{}, "test", 0, 0)
		if m.completionPicker.visible {
			t.Error("completion picker should not be visible with empty completions")
		}
	})

	t.Run("updateCompletionPicker with completions", func(t *testing.T) {
		t.Parallel()
		m := &model{}
		completions := []string{"file1.txt", "file2.txt", "file3.txt"}
		m.updateCompletionPicker(completions, "file", 5, 9)

		if !m.completionPicker.visible {
			t.Error("completion picker should be visible")
		}
		if len(m.completionPicker.matches) != 3 {
			t.Errorf("expected 3 matches, got %d", len(m.completionPicker.matches))
		}
		if m.completionPicker.selected != 0 {
			t.Errorf("expected selected to be 0, got %d", m.completionPicker.selected)
		}
		if m.completionPicker.prefix != "file" {
			t.Errorf("expected prefix to be 'file', got %q", m.completionPicker.prefix)
		}
		if m.completionPicker.wordStart != 5 {
			t.Errorf("expected wordStart to be 5, got %d", m.completionPicker.wordStart)
		}
		if m.completionPicker.wordEnd != 9 {
			t.Errorf("expected wordEnd to be 9, got %d", m.completionPicker.wordEnd)
		}
	})

	t.Run("moveCompletionPickerSelection", func(t *testing.T) {
		t.Parallel()
		m := &model{}
		completions := []string{"file1.txt", "file2.txt", "file3.txt"}
		m.updateCompletionPicker(completions, "file", 5, 9)

		// Move down
		if !m.moveCompletionPickerSelection(1) {
			t.Error("moveCompletionPickerSelection should return true")
		}
		if m.completionPicker.selected != 1 {
			t.Errorf("expected selected to be 1, got %d", m.completionPicker.selected)
		}

		// Move down again
		if !m.moveCompletionPickerSelection(1) {
			t.Error("moveCompletionPickerSelection should return true")
		}
		if m.completionPicker.selected != 2 {
			t.Errorf("expected selected to be 2, got %d", m.completionPicker.selected)
		}

		// Move down with wrap
		if !m.moveCompletionPickerSelection(1) {
			t.Error("moveCompletionPickerSelection should return true")
		}
		if m.completionPicker.selected != 0 {
			t.Errorf("expected selected to wrap to 0, got %d", m.completionPicker.selected)
		}

		// Move up with wrap
		if !m.moveCompletionPickerSelection(-1) {
			t.Error("moveCompletionPickerSelection should return true")
		}
		if m.completionPicker.selected != 2 {
			t.Errorf("expected selected to wrap to 2, got %d", m.completionPicker.selected)
		}
	})

	t.Run("moveCompletionPickerSelection when not visible", func(t *testing.T) {
		t.Parallel()
		m := &model{}
		if m.moveCompletionPickerSelection(1) {
			t.Error("moveCompletionPickerSelection should return false when picker is not visible")
		}
	})

	t.Run("hideCompletionPicker", func(t *testing.T) {
		t.Parallel()
		m := &model{}
		completions := []string{"file1.txt", "file2.txt"}
		m.updateCompletionPicker(completions, "file", 5, 9)

		m.hideCompletionPicker()

		if m.completionPicker.visible {
			t.Error("completion picker should not be visible after hide")
		}
		if len(m.completionPicker.matches) != 0 {
			t.Error("completion picker matches should be cleared")
		}
		if m.completionPicker.selected != 0 {
			t.Error("completion picker selected should be reset to 0")
		}
		if m.completionPicker.prefix != "" {
			t.Error("completion picker prefix should be cleared")
		}
		if m.completionPicker.wordStart != 0 {
			t.Error("completion picker wordStart should be reset to 0")
		}
		if m.completionPicker.wordEnd != 0 {
			t.Error("completion picker wordEnd should be reset to 0")
		}
	})

	t.Run("completionPickerHeight when not visible", func(t *testing.T) {
		t.Parallel()
		m := &model{}
		height := m.completionPickerHeight()
		if height != 0 {
			t.Errorf("expected height to be 0 when not visible, got %d", height)
		}
	})

	t.Run("completionPickerHeight when visible", func(t *testing.T) {
		t.Parallel()
		m := &model{}
		m.width = 80
		m.height = 40 // Set height so maxPickerRows returns > 0
		completions := []string{"file1.txt", "file2.txt"}
		m.updateCompletionPicker(completions, "file", 5, 9)

		height := m.completionPickerHeight()
		if height <= 0 {
			t.Errorf("expected height to be > 0 when visible, got %d", height)
		}
	})
}

func TestRenderCompletionPicker(t *testing.T) {
	t.Parallel()

	t.Run("render with empty matches", func(t *testing.T) {
		t.Parallel()
		picker := completionPicker{
			visible: true,
			matches: []string{},
		}
		result := renderCompletionPicker(80, picker)
		if result != "" {
			t.Error("expected empty result for empty matches")
		}
	})

	t.Run("render with matches", func(t *testing.T) {
		t.Parallel()
		picker := completionPicker{
			visible:   true,
			matches:   []string{"file1.txt", "file2.txt"},
			selected:  0,
			prefix:    "file",
			wordStart: 5,
			wordEnd:   9,
		}
		result := renderCompletionPicker(80, picker)
		if result == "" {
			t.Error("expected non-empty result")
		}
		// Check that it contains the header
		if !containsString(result, "Completions") {
			t.Error("expected result to contain 'Completions' header")
		}
		// Check that it contains the files
		if !containsString(result, "file1.txt") {
			t.Error("expected result to contain 'file1.txt'")
		}
		if !containsString(result, "file2.txt") {
			t.Error("expected result to contain 'file2.txt'")
		}
	})

	t.Run("render with width limit", func(t *testing.T) {
		t.Parallel()
		picker := completionPicker{
			visible:  true,
			matches:  []string{"file1.txt", "file2.txt"},
			selected: 0,
		}
		result := renderCompletionPicker(20, picker)
		if result == "" {
			t.Error("expected non-empty result")
		}
	})
}

// Helper function to check if a string contains a substring
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) &&
		(s[:len(substr)] == substr || s[len(s)-len(substr):] == substr ||
			findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
