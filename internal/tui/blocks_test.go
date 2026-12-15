package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/glamour"
)

func TestShellOutputBlockPreservesNewlines(t *testing.T) {
	t.Parallel()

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
			t.Helper()
			t.Parallel()
			block := shellOutputBlock{text: tt.input}
			md, _ := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"))
			result := block.render(80, md)

			if !strings.Contains(result, tt.contains) {
				t.Errorf("shellOutputBlock.render() = %q, want to contain %q", result, tt.contains)
			}
		})
	}
}

func TestShellOutputBlockTrailingNewline(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "multiline with trailing newline removes last newline",
			input: "line1\nline2\n",
			want:  "line1\nline2",
		},
		{
			name:  "single line with trailing newline keeps as-is",
			input: "single_line\n",
			want:  "single_line\n",
		},
		{
			name:  "multiline with double trailing newline removes only one",
			input: "line1\nline2\n\n",
			want:  "line1\nline2\n",
		},
		{
			name:  "single line without trailing newline keeps as-is",
			input: "single_line",
			want:  "single_line",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "only newline",
			input: "\n",
			want:  "\n",
		},
		{
			name:  "two newlines",
			input: "\n\n",
			want:  "\n",
		},
		{
			name:  "three lines with trailing newline",
			input: "a\nb\nc\n",
			want:  "a\nb\nc",
		},
		{
			name:  "multiline with tabs and trailing newline",
			input: "col1\tcol2\nval1\tval2\n",
			want:  "col1    col2\nval1    val2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()
			block := shellOutputBlock{text: tt.input}
			got := block.render(80, nil)

			if got != tt.want {
				t.Errorf("shellOutputBlock.render() = %q, want %q", got, tt.want)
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

func TestSplashBlockRender(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		block       splashBlock
		width       int
		wantContain []string
		wantAbsent  []string
	}{
		{
			name: "all fields populated stable",
			block: splashBlock{
				version:   "v1.2.3",
				isStable:  true,
				model:     "gpt-4o",
				cwd:       "/home/user/project",
				gitBranch: "main",
			},
			width: 80,
			wantContain: []string{
				"go-magnetar",
				"v1.2.3",
				"Multi-agent TUI: agents, knowledge base, MCP server, codecs and security",
				"Model:",
				"gpt-4o",
				"Dir:",
				"/home/user/project",
				"Git:",
				"main",
				"Type your question and press Enter to send.",
				"Use / for commands, ↑↓ for history, Tab for completion.",
			},
		},
		{
			name: "unstable version",
			block: splashBlock{
				version:  "v0.0.1-dev",
				isStable: false,
				model:    "claude-3-5-sonnet",
			},
			width: 80,
			wantContain: []string{
				"go-magnetar",
				"v0.0.1-dev",
				"Model:",
				"claude-3-5-sonnet",
			},
			wantAbsent: []string{
				"Dir:",
				"Git:",
			},
		},
		{
			name: "empty optional fields",
			block: splashBlock{
				version:  "v1.0.0",
				isStable: true,
			},
			width: 80,
			wantContain: []string{
				"go-magnetar",
				"v1.0.0",
				"Multi-agent TUI:",
				"Type your question and press Enter to send.",
				"Use / for commands, ↑↓ for history, Tab for completion.",
			},
			wantAbsent: []string{
				"Model:",
				"Dir:",
				"Git:",
			},
		},
		{
			name: "narrow width",
			block: splashBlock{
				version:   "v1.0.0",
				isStable:  true,
				model:     "test-model",
				cwd:       "/tmp",
				gitBranch: "feature/test",
			},
			width: 20,
			wantContain: []string{
				"go-magnetar",
				"v1.0.0",
				"Model:",
				"test-model",
				"Dir:",
				"/tmp",
				"Git:",
				"feature/test",
			},
		},
		{
			name: "zero width",
			block: splashBlock{
				version:  "v2.0.0",
				isStable: false,
			},
			width: 0,
			wantContain: []string{
				"go-magnetar",
				"v2.0.0",
				"Type your question and press Enter to send.",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := tt.block.render(tt.width, nil)
			if result == "" {
				t.Fatal("splashBlock.render() returned empty string")
			}

			for _, want := range tt.wantContain {
				if !strings.Contains(result, want) {
					t.Errorf("splashBlock.render() = %q, want to contain %q", result, want)
				}
			}

			for _, absent := range tt.wantAbsent {
				if strings.Contains(result, absent) {
					t.Errorf("splashBlock.render() = %q, did not expect to contain %q", result, absent)
				}
			}
		})
	}
}

func TestDiffBlockRender(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "plain diff with tabs",
			input: "-\tremoved\n+\tadded",
			want:  "-   removed\n+   added",
		},
		{
			name:  "ANSI colored diff with tabs",
			input: "\033[31m-\tremoved\033[0m\n\033[32m+\tadded\033[0m",
			want:  "\033[31m-   removed\033[0m\n\033[32m+   added\033[0m",
		},
		{
			name:  "no tabs passes through unchanged",
			input: "- removed\n+ added",
			want:  "- removed\n+ added",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			block := diffBlock{text: tt.input}
			got := block.render(80, nil)

			if got != tt.want {
				t.Errorf("diffBlock.render() = %q, want %q", got, tt.want)
			}
		})
	}
}
