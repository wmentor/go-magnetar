package tui

import (
	"strings"
	"testing"
)

func TestRawTextBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "simple text",
			text: "Hello\nWorld",
			want: "Hello\nWorld",
		},
		{
			name: "text with special characters",
			text: "Line 1\nLine 2\n  Indented",
			want: "Line 1\nLine 2\n  Indented",
		},
		{
			name: "empty text",
			text: "",
			want: "",
		},
		{
			name: "single line",
			text: "Single line",
			want: "Single line",
		},
		{
			name: "text with tabs",
			text: "Line 1\n\tIndented with tab",
			want: "Line 1\n    Indented with tab",
		},
		{
			name: "multiple tabs",
			text: "\t\tDouble tab",
			want: "        Double tab",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			b := rawTextBlock{text: tt.text}
			got := b.render(80, nil)
			if got != tt.want {
				t.Errorf("rawTextBlock.render() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCodeBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		language string
		check    func(t *testing.T, result string)
	}{
		{
			name:     "go code with highlighting",
			text:     "package main\n\nfunc main() {}",
			language: "go",
			check: func(t *testing.T, result string) {
				t.Helper()
				// Should contain ANSI codes for syntax highlighting
				if result == "" {
					t.Error("expected non-empty output")
				}
			},
		},
		{
			name:     "code with tabs",
			text:     "func main() {\n\tprintln(\"Hello\")\n}",
			language: "go",
			check: func(t *testing.T, result string) {
				t.Helper()
				// Tabs should be replaced with spaces
				if strings.Contains(result, "\t") {
					t.Error("expected tabs to be replaced with spaces")
				}
			},
		},
		{
			name:     "unknown language uses fallback lexer",
			text:     "some text",
			language: "unknown",
			check: func(t *testing.T, result string) {
				t.Helper()
				// Fallback lexer still applies some highlighting
				if result == "" {
					t.Error("expected non-empty output")
				}
			},
		},
		{
			name:     "no language specified",
			text:     "plain text",
			language: "",
			check: func(t *testing.T, result string) {
				t.Helper()
				if result != "plain text" {
					t.Errorf("expected plain text, got %q", result)
				}
			},
		},
		{
			name:     "plain text with tabs",
			text:     "line1\n\tindented",
			language: "",
			check: func(t *testing.T, result string) {
				t.Helper()
				// Tabs should be replaced with spaces
				if strings.Contains(result, "\t") {
					t.Error("expected tabs to be replaced with spaces")
				}
				if !strings.Contains(result, "    indented") {
					t.Errorf("expected tab replaced with 4 spaces, got %q", result)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			b := codeBlock{text: tt.text, language: tt.language}
			got := b.render(80, nil)
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}
