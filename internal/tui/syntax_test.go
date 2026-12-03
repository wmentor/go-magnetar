package tui

import (
	"strings"
	"testing"
)

func TestHighlightCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		code     string
		language string
		wantErr  bool
		check    func(t *testing.T, result string)
	}{
		{
			name:     "go code",
			code:     "package main\n\nfunc main() {\n\tprintln(\"Hello\")\n}",
			language: "go",
			wantErr:  false,
			check: func(t *testing.T, result string) {
				t.Helper()
				// Should contain ANSI color codes
				if !strings.Contains(result, "\033[") {
					t.Error("expected ANSI color codes in highlighted output")
				}
				// Should contain parts of the original code
				if !strings.Contains(result, "package") || !strings.Contains(result, "main") {
					t.Error("expected code content in output")
				}
			},
		},
		{
			name:     "python code",
			code:     "def hello():\n    print(\"Hello\")",
			language: "python",
			wantErr:  false,
			check: func(t *testing.T, result string) {
				t.Helper()
				if !strings.Contains(result, "\033[") {
					t.Error("expected ANSI color codes in highlighted output")
				}
			},
		},
		{
			name:     "unknown language uses fallback",
			code:     "some text",
			language: "unknown",
			wantErr:  false,
			check: func(t *testing.T, result string) {
				t.Helper()
				// Fallback lexer still applies some highlighting
				if result == "" {
					t.Error("expected non-empty output for unknown language")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result, err := highlightCode(tt.code, tt.language)
			if (err != nil) != tt.wantErr {
				t.Errorf("highlightCode() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}
