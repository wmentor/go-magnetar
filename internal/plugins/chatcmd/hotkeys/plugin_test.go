package hotkeysplugin

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func TestFormatHotkeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		validate func(string) error
	}{
		{
			name: "contains_header",
			validate: func(output string) error {
				expected := "## Keyboard Shortcuts and Special Keys"
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "contains_introduction",
			validate: func(output string) error {
				expected := "The following keyboard shortcuts and special keys are supported in the chat REPL:"
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "contains_hotkeys_table",
			validate: func(output string) error {
				expectedLines := []string{
					"| Shortcut | Description |",
					"|----------|-------------|",
					"| **Ctrl+L** | Clear the screen |",
					"| **Esc** | Interrupt execution |",
					"| **↑/↓** | Navigate command history |",
					"| **Ctrl+^** | Move cursor to start of input line |",
					"| **Ctrl+E** | Move cursor to end of input line |",
					"| **Ctrl+C** | Interrupt execution (if applicable) |",
					"| **Ctrl+D** | Exit (EOF) |",
				}
				for _, expected := range expectedLines {
					if !strings.Contains(output, expected) {
						return fmt.Errorf("expected output to contain %q", expected)
					}
				}
				return nil
			},
		},
		{
			name: "contains_details_section",
			validate: func(output string) error {
				expected := "### Details"
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "contains_details_for_ctrl_l",
			validate: func(output string) error {
				expected := "- **Ctrl+L**: Clears the terminal screen, removing all previous output while preserving the current input line."
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "contains_details_for_esc",
			validate: func(output string) error {
				expected := "- **Esc**: Immediately interrupts any ongoing execution or LLM response, returning control to the prompt."
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "contains_details_for_arrow_keys",
			validate: func(output string) error {
				expected := "- **↑/↓**: Navigate through your command history. Press **↑** to cycle through previous commands and **↓** to move forward."
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "contains_details_for_ctrl_c",
			validate: func(output string) error {
				expected := "- **Ctrl+C**: Sends an interrupt signal to terminate the current process. Use this to stop long-running operations."
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "contains_details_for_ctrl_d",
			validate: func(output string) error {
				expected := "- **Ctrl+D**: Sends an EOF (End of File) signal to exit the REPL session. This is equivalent to typing `/exit`."
				if !strings.Contains(output, expected) {
					return fmt.Errorf("expected output to contain %q", expected)
				}
				return nil
			},
		},
		{
			name: "output_is_complete",
			validate: func(output string) error {
				// Verify the complete structure
				expectedSections := []string{
					"## Keyboard Shortcuts and Special Keys",
					"The following keyboard shortcuts and special keys are supported in the chat REPL:",
					"| Shortcut | Description |",
					"### Details",
					"- **Ctrl+L**:",
					"- **Esc**:",
					"- **↑/↓**:",
					"- **Ctrl+^**:",
					"- **Ctrl+E**:",
					"- **Ctrl+C**:",
					"- **Ctrl+D**:",
				}
				for _, section := range expectedSections {
					if !strings.Contains(output, section) {
						return fmt.Errorf("expected output to contain section %q", section)
					}
				}
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			output := formatHotkeys()
			if err := tt.validate(output); err != nil {
				t.Errorf("validation failed for %s: %v\nOutput:\n%s", tt.name, err, output)
			}
		})
	}
}

func TestFormatHotkeys_Comprehensive(t *testing.T) {
	t.Parallel()

	output := formatHotkeys()

	// Verify the complete output structure
	expectedStructure := []struct {
		name    string
		section string
	}{
		{"header", "## Keyboard Shortcuts and Special Keys"},
		{"introduction", "The following keyboard shortcuts and special keys are supported in the chat REPL:"},
		{"table_header", "| Shortcut | Description |"},
		{"table_separator", "|----------|-------------|"},
		{"ctrl_l_row", "| **Ctrl+L** | Clear the screen |"},
		{"esc_row", "| **Esc** | Interrupt execution |"},
		{"arrow_row", "| **↑/↓** | Navigate command history |"},
		{"ctrl_caret_row", "| **Ctrl+^** | Move cursor to start of input line |"},
		{"ctrl_e_row", "| **Ctrl+E** | Move cursor to end of input line |"},
		{"ctrl_c_row", "| **Ctrl+C** | Interrupt execution (if applicable) |"},
		{"ctrl_d_row", "| **Ctrl+D** | Exit (EOF) |"},
		{"details_header", "### Details"},
		{"ctrl_l_detail", "- **Ctrl+L**: Clears the terminal screen, removing all previous output while preserving the current input line."},
		{"esc_detail", "- **Esc**: Immediately interrupts any ongoing execution or LLM response, returning control to the prompt."},
		{"arrow_detail", "- **↑/↓**: Navigate through your command history. Press **↑** to cycle through previous commands and **↓** to move forward."},
		{"ctrl_caret_detail", "- **Ctrl+^**: Moves the cursor to the beginning of the input line (Ctrl+6 or Ctrl+Shift+6)."},
		{"ctrl_e_detail", "- **Ctrl+E**: Moves the cursor to the end of the input line."},
		{"ctrl_c_detail", "- **Ctrl+C**: Sends an interrupt signal to terminate the current process. Use this to stop long-running operations."},
		{"ctrl_d_detail", "- **Ctrl+D**: Sends an EOF (End of File) signal to exit the REPL session. This is equivalent to typing `/exit`."},
	}

	for _, expected := range expectedStructure {
		if !strings.Contains(output, expected.section) {
			t.Errorf("output missing %s section: %q", expected.name, expected.section)
		}
	}

	// Verify the output contains exactly 7 hotkey rows in the table
	tableSection, _, _ := strings.Cut(output, "### Details")
	tableLines := strings.Split(tableSection, "\n")
	hotkeyRows := 0
	for _, line := range tableLines {
		if strings.HasPrefix(line, "| **") && strings.Contains(line, "|") {
			hotkeyRows++
		}
	}
	if hotkeyRows != 7 {
		t.Errorf("expected 7 hotkey rows in table, got %d", hotkeyRows)
	}

	// Verify the output contains exactly 7 detail items
	detailsSection := strings.Split(output, "### Details")[1]
	detailLines := strings.Split(detailsSection, "\n")
	detailItems := 0
	for _, line := range detailLines {
		if strings.HasPrefix(strings.TrimSpace(line), "- **") {
			detailItems++
		}
	}
	if detailItems != 7 {
		t.Errorf("expected 7 detail items, got %d", detailItems)
	}
}

func TestHotkeysPlugin_Init(t *testing.T) {
	t.Parallel()

	p := &Plugin{}
	hub := &mockHub{}

	err := p.Init(&plugin.State{}, hub)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if len(hub.commands) != 1 {
		t.Errorf("expected 1 command registered, got %d", len(hub.commands))
	}

	if hub.commands[0].Name != "hotkeys" {
		t.Errorf("expected command name 'hotkeys', got '%s'", hub.commands[0].Name)
	}

	if hub.commands[0].Help != "Show keyboard shortcuts and special keys information" {
		t.Errorf("expected help text 'Show keyboard shortcuts and special keys information', got '%s'", hub.commands[0].Help)
	}
}

func TestHotkeysPlugin_Execute(t *testing.T) {
	t.Parallel()

	p := &Plugin{}
	hub := &mockHub{}

	err := p.Init(&plugin.State{}, hub)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	cmd := hub.commands[0]
	response, err := cmd.Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if response == nil {
		t.Fatal("response should not be nil")
	}

	if response.Stdout == "" {
		t.Fatal("response.Stdout should not be empty")
	}

	if !strings.Contains(response.Stdout, "Keyboard Shortcuts") {
		t.Errorf("expected response to contain 'Keyboard Shortcuts', got:\n%s", response.Stdout)
	}

	// Verify the complete output structure
	output := response.Stdout
	expectedSections := []string{
		"## Keyboard Shortcuts and Special Keys",
		"The following keyboard shortcuts and special keys are supported in the chat REPL:",
		"| Shortcut | Description |",
		"### Details",
		"- **Ctrl+L**:",
		"- **Esc**:",
		"- **↑/↓**:",
		"- **Ctrl+^**:",
		"- **Ctrl+E**:",
		"- **Ctrl+C**:",
		"- **Ctrl+D**:",
	}

	for _, section := range expectedSections {
		if !strings.Contains(output, section) {
			t.Errorf("response missing section %q\nFull output:\n%s", section, output)
		}
	}
}

type mockHub struct {
	commands []plugin.ChatCommand
}

func (h *mockHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	h.commands = append(h.commands, cmd)
}

func (h *mockHub) RegisterPreprocessor(fn plugin.PreprocessorFunc) {
	// no-op for testing
}

func (h *mockHub) Go(f func(ctx context.Context)) {
	// no-op for testing
}

func (h *mockHub) Stop() {
	// no-op for testing
}
