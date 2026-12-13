package tui

import (
	"testing"
)

func TestShouldUsePlaceholder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{
			name:  "short plain text",
			input: "hello",
			want:  false,
		},
		{
			name:  "exactly 72 chars",
			input: "123456789012345678901234567890123456789012345678901234567890123456789012",
			want:  false,
		},
		{
			name:  "73 chars exceeds threshold",
			input: "1234567890123456789012345678901234567890123456789012345678901234567890123",
			want:  true,
		},
		{
			name:  "contains newline",
			input: "hello\nworld",
			want:  true,
		},
		{
			name:  "contains tab",
			input: "hello\tworld",
			want:  true,
		},
		{
			name:  "contains carriage return",
			input: "hello\rworld",
			want:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := shouldUsePlaceholder(tt.input)
			if got != tt.want {
				t.Errorf("shouldUsePlaceholder(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestReplacePastePlaceholders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		text   string
		buffer []string
		want   string
	}{
		{
			name:   "empty buffer",
			text:   "[PASTE-1]",
			buffer: []string{},
			want:   "[PASTE-1]",
		},
		{
			name:   "single placeholder",
			text:   "Before [PASTE-1] after",
			buffer: []string{"replaced content"},
			want:   "Before replaced content after",
		},
		{
			name:   "multiple placeholders",
			text:   "[PASTE-1] and [PASTE-2]",
			buffer: []string{"first", "second"},
			want:   "first and second",
		},
		{
			name:   "out of range placeholder",
			text:   "[PASTE-5]",
			buffer: []string{"only one"},
			want:   "[PASTE-5]",
		},
		{
			name:   "user typed placeholder manually",
			text:   "I typed [PASTE-1] myself",
			buffer: []string{},
			want:   "I typed [PASTE-1] myself",
		},
		{
			name:   "multiline content",
			text:   "[PASTE-1]",
			buffer: []string{"line1\nline2\nline3"},
			want:   "line1\nline2\nline3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := replacePastePlaceholders(tt.text, tt.buffer)
			if got != tt.want {
				t.Errorf("replacePastePlaceholders(%q, %v) = %q, want %q",
					tt.text, tt.buffer, got, tt.want)
			}
		})
	}
}

func TestFormatPastePlaceholder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		index int
		want  string
	}{
		{name: "index 1", index: 1, want: "[PASTE-1]"},
		{name: "index 42", index: 42, want: "[PASTE-42]"},
		{name: "index 100", index: 100, want: "[PASTE-100]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := formatPastePlaceholder(tt.index)
			if got != tt.want {
				t.Errorf("formatPastePlaceholder(%d) = %q, want %q", tt.index, got, tt.want)
			}
		})
	}
}
