package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/glamour"
)

func TestShellOutputBlockPreservesNewlines(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		contains string
	}{
		{
			name:     "multiline output",
			input:    "line1\nline2\nline3",
			contains: "line1\nline2\nline3",
		},
		{
			name:     "output with blank lines",
			input:    "line1\n\nline3",
			contains: "line1\n\nline3",
		},
		{
			name:     "single line",
			input:    "single line",
			contains: "single line",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block := shellOutputBlock{text: tt.input}
			md, _ := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"))
			result := block.render(80, md)

			if !strings.Contains(result, tt.contains) {
				t.Errorf("shellOutputBlock.render() = %q, want to contain %q", result, tt.contains)
			}
		})
	}
}

func TestShellCommandBlock(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		contains string
	}{
		{
			name:     "simple command",
			input:    "ls -la",
			contains: "ls -la",
		},
		{
			name:     "command with arguments",
			input:    "git commit -m 'test'",
			contains: "git commit -m 'test'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block := shellCommandBlock{text: tt.input}
			result := block.render(80, nil)

			if !strings.Contains(result, tt.contains) {
				t.Errorf("shellCommandBlock.render() = %q, want to contain %q", result, tt.contains)
			}
		})
	}
}

func TestSlashCommandBlock(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		contains string
	}{
		{
			name:     "simple command",
			input:    "/help",
			contains: "help",
		},
		{
			name:     "command with arguments",
			input:    "/index file.txt",
			contains: "index file.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block := slashCommandBlock{text: tt.input}
			result := block.render(80, nil)

			if !strings.Contains(result, tt.contains) {
				t.Errorf("slashCommandBlock.render() = %q, want to contain %q", result, tt.contains)
			}
		})
	}
}
