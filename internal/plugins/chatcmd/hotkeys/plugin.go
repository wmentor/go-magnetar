package hotkeysplugin

import (
	"context"
	"fmt"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func init() {
	plugin.Register("chatcmd.hotkeys", &Plugin{})
}

// Plugin registers the /hotkeys chat command.
type Plugin struct{}

func (p *Plugin) Init(_ *plugin.State, hub plugin.Hub) error {
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "hotkeys",
		Aliases: []string{},
		Help:    "Show keyboard shortcuts and special keys information",
		Execute: func(_ context.Context, _ *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
			return &plugin.ChatCommandResponse{Stdout: formatHotkeys()}, nil
		},
	})
	return nil
}

func formatHotkeys() string {
	var sb strings.Builder
	sb.WriteString("## Keyboard Shortcuts and Special Keys\n\n")
	sb.WriteString("The following keyboard shortcuts and special keys are supported in the chat REPL:\n\n")
	sb.WriteString("| Shortcut | Description |\n")
	sb.WriteString("|----------|-------------|\n")
	fmt.Fprintf(&sb, "| **Ctrl+L** | Clear the screen |\n")
	fmt.Fprintf(&sb, "| **Esc** | Interrupt execution |\n")
	fmt.Fprintf(&sb, "| **↑/↓** | Navigate command history |\n")
	fmt.Fprintf(&sb, "| **Ctrl+^** | Move cursor to start of input line |\n")
	fmt.Fprintf(&sb, "| **Ctrl+E** | Move cursor to end of input line |\n")
	fmt.Fprintf(&sb, "| **Ctrl+C** | Interrupt execution (if applicable) |\n")
	fmt.Fprintf(&sb, "| **Ctrl+D** | Exit (EOF) |\n")
	sb.WriteString("\n### Details\n\n")
	sb.WriteString("- **Ctrl+L**: Clears the terminal screen, removing all previous output while preserving the current input line.\n")
	sb.WriteString("- **Esc**: Immediately interrupts any ongoing execution or LLM response, returning control to the prompt.\n")
	sb.WriteString("- **↑/↓**: Navigate through your command history. Press **↑** to cycle through previous commands and **↓** to move forward.\n")
	sb.WriteString("- **Ctrl+^**: Moves the cursor to the beginning of the input line (Ctrl+6 or Ctrl+Shift+6).\n")
	sb.WriteString("- **Ctrl+E**: Moves the cursor to the end of the input line.\n")
	sb.WriteString("- **Ctrl+C**: Sends an interrupt signal to terminate the current process. Use this to stop long-running operations.\n")
	sb.WriteString("- **Ctrl+D**: Sends an EOF (End of File) signal to exit the REPL session. This is equivalent to typing `/exit`.\n")
	return sb.String()
}
