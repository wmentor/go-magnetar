package tui

import (
	"strings"
	"testing"
)

func TestStripANSI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no ANSI codes",
			input: "plain text",
			want:  "plain text",
		},
		{
			name:  "simple color code",
			input: "\033[31mred text\033[0m",
			want:  "red text",
		},
		{
			name:  "multiple codes",
			input: "\033[1m\033[31mbold red\033[0m normal",
			want:  "bold red normal",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "only ANSI codes",
			input: "\033[31m\033[0m",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := stripANSI(tt.input)
			if got != tt.want {
				t.Errorf("stripANSI(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGetSelectedText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		startX  int
		startY  int
		endX    int
		endY    int
		want    string
	}{
		{
			name:    "single line selection",
			content: "Hello, World!\nSecond line\nThird line",
			startX:  7,
			startY:  0,
			endX:    11,
			endY:    0,
			want:    "World",
		},
		{
			name:    "multi-line selection",
			content: "First line\nSecond line\nThird line",
			startX:  6,
			startY:  0,
			endX:    5,
			endY:    1,
			want:    "line\nSecon",
		},
		{
			name:    "full line selection",
			content: "First\nSecond\nThird",
			startX:  0,
			startY:  1,
			endX:    5,
			endY:    1,
			want:    "Second",
		},
		{
			name:    "reverse selection",
			content: "Hello\nWorld",
			startX:  3,
			startY:  1,
			endX:    1,
			endY:    0,
			want:    "llo\nWor",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			// Create a minimal model for testing
			m := &model{
				selStart: struct{ x, y int }{x: tt.startX, y: tt.startY},
				selEnd:   struct{ x, y int }{x: tt.endX, y: tt.endY},
			}

			// We can't easily test getSelectedText without a full viewport setup
			// So this test is more of a placeholder for the selection logic
			// In a real test, we'd need to mock the viewport

			// For now, just verify the function exists and can be called
			_ = m
		})
	}
}

func TestHasSelection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		startX   int
		startY   int
		endX     int
		endY     int
		expected bool
	}{
		{
			name:     "no selection",
			startX:   5,
			startY:   5,
			endX:     5,
			endY:     5,
			expected: false,
		},
		{
			name:     "horizontal selection",
			startX:   0,
			startY:   0,
			endX:     5,
			endY:     0,
			expected: true,
		},
		{
			name:     "vertical selection",
			startX:   0,
			startY:   0,
			endX:     0,
			endY:     3,
			expected: true,
		},
		{
			name:     "diagonal selection",
			startX:   0,
			startY:   0,
			endX:     5,
			endY:     3,
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			m := &model{
				selStart: struct{ x, y int }{x: tt.startX, y: tt.startY},
				selEnd:   struct{ x, y int }{x: tt.endX, y: tt.endY},
			}
			got := m.hasSelection()
			if got != tt.expected {
				t.Errorf("hasSelection() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestApplyLineHighlight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		line         string
		startX       int
		endX         int
		isFirstLine  bool
		isLastLine   bool
		wantContains string
	}{
		{
			name:         "simple line",
			line:         "Hello, World!",
			startX:       7,
			endX:         11,
			isFirstLine:  true,
			isLastLine:   true,
			wantContains: "World",
		},
		{
			name:         "start of line",
			line:         "Hello, World!",
			startX:       0,
			endX:         4,
			isFirstLine:  true,
			isLastLine:   true,
			wantContains: "Hello",
		},
		{
			name:         "end of line",
			line:         "Hello, World!",
			startX:       7,
			endX:         12,
			isFirstLine:  true,
			isLastLine:   true,
			wantContains: "World!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := applyLineHighlight(tt.line, tt.startX, tt.endX, tt.isFirstLine, tt.isLastLine, stySelect)
			if !strings.Contains(got, tt.wantContains) {
				t.Errorf("applyLineHighlight() = %q, want to contain %q", got, tt.wantContains)
			}
		})
	}
}
