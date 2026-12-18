package tui

import (
	"strings"
	"testing"
)

func TestFirstLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "single line unchanged",
			input: "exec: python3 script.py",
			want:  "exec: python3 script.py",
		},
		{
			name:  "cut at first newline",
			input: "exec: python3 << EOF\nprint(1)\nEOF",
			want:  "exec: python3 << EOF…",
		},
		{
			name:  "cut at carriage return",
			input: "exec: cmd\r\nmore",
			want:  "exec: cmd…",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "leading newline",
			input: "\nsecond",
			want:  "…",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()
			if got := firstLine(tt.input); got != tt.want {
				t.Errorf("firstLine(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestStreamOutputBlockRenderMultilineLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		label    string
		notWant  string
		wantHead string
	}{
		{
			name:     "heredoc label does not break frame",
			label:    "exec: python3 << EOF\nprint('hello')\nEOF",
			notWant:  "print('hello')",
			wantHead: "exec: python3 << EOF…",
		},
		{
			name:     "single line label preserved",
			label:    "exec: ls -la",
			notWant:  "",
			wantHead: "exec: ls -la",
		},
		{
			name:     "long label truncated to 48 chars",
			label:    strings.Repeat("a", 60),
			notWant:  strings.Repeat("a", 49),
			wantHead: strings.Repeat("a", 45) + "...",
		},
		{
			name:     "long multiline label truncated after newline cut",
			label:    strings.Repeat("b", 60) + "\nsecond line",
			notWant:  "second line",
			wantHead: strings.Repeat("b", 45) + "...",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()
			block := &streamOutputBlock{
				label:    tt.label,
				lines:    []string{"output line"},
				maxLines: 10,
			}
			got := block.render(80, nil)

			if !strings.Contains(got, tt.wantHead) {
				t.Errorf("render() output does not contain header %q:\n%s", tt.wantHead, got)
			}
			if tt.notWant != "" && strings.Contains(got, tt.notWant) {
				t.Errorf("render() output unexpectedly contains %q:\n%s", tt.notWant, got)
			}
			// Frame must stay intact: no stray newlines inside the top border.
			firstLineOut, _, _ := strings.Cut(got, "\n")
			if !strings.HasPrefix(firstLineOut, "┌─ ") || !strings.HasSuffix(firstLineOut, "┐") {
				t.Errorf("top border malformed: %q", firstLineOut)
			}
		})
	}
}
