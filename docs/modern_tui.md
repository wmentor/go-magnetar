# Modern TUI Interface

go-magnetar features a modern TUI interface providing a rich terminal experience while preserving all existing CLI features.

## Features

### Visual Improvements
- **Full-screen alt screen mode** - Clean, focused interface without terminal scrollback clutter
- **Split-pane layout** - Left pane for conversation, right pane showing enabled plugins
- **Scrollable transcript viewport** - Navigate through conversation history with keyboard or mouse
- **Status line with activity indicator** - Color-coded dot shows current state (ready/thinking/tool running)
- **Footer with context** - Displays current directory, context window usage, total generated tokens (LLM completion + embedding prompt tokens), and active model
- **Styled blocks** - Different visual styles for user messages, assistant responses, tool calls, and results
- **Version indicator** - Version number displayed with color coding: green for stable releases, bright red for development versions
- **Command visibility** - Shell commands (prefixed with `$`) and slash commands (prefixed with `/`) are displayed in the transcript for better context tracking

### Enhanced Input
- **Multi-line input support** - Use `Shift+Enter`, `Alt+Enter`, or `Ctrl+J` for new lines
- **Inline command picker** - Type `/` to see available commands with descriptions, navigate with ↑/↓
- **Dynamic textarea** - Input area grows as needed (up to 8 lines)
- **Shell command execution** - Run shell commands directly (e.g., `ls -la`, `git status`) without prefix
- **Command history** - Navigate previous commands with ↑/↓ arrows, persisted across sessions
- **Tab completion** - Complete file paths, commands, profile names, and skill names with intelligent suggestions

### Navigation
- **Viewport scrolling**:
  - `Page Up` / `Page Down` - Scroll by half page
  - `Shift+Up` / `Shift+Down` - Scroll line by line
  - `Shift+Home` / `Shift+End` - Jump to top/bottom
  - Mouse wheel (when supported)
- **Tab completion** - Complete commands and file paths

### Visual Feedback
- **Spinner animation** - Shows when agent is processing; displays the name of the currently running agent (e.g., during `/flow` execution) next to the spinner. During flow execution, also shows task progress as `(completed/total)` (e.g., `agent_name (3/7)`)
- **Elapsed time display** - Shows how long each request took
- **Tool call receipts** - Concise summary of completed tool operations
- **Real-time tool output panel** - Framed panel showing live output from tools (e.g. `exec`); the frame header shows the command label, truncated to the first line (multi-line commands such as heredocs are cut at the first newline with a `…` suffix) and capped at 48 characters, so the border always stays intact
- **Error highlighting** - Clear visual indication of errors

### Response Management
- **Automatic response storage** - All responses (from agent and shell commands) are stored for later use
- **Copy to clipboard** - Use `/copy` to copy the most recent response, or `/copy N` to copy the N-th previous response

### Plugins Panel
The right panel displays all enabled plugins:
- **confluence** - Confluence integration
- **gitlab** - GitLab integration
- **github** - GitHub integration
- **guard** - Security guard plugin
- **jira** - JIRA integration
- **rag** - RAG (Retrieval-Augmented Generation) plugin
- **smtp** - SMTP email plugin
- **ssh** - SSH plugin
- **telegram** - Telegram bot plugin

Each enabled plugin is shown with a green dot indicator (●). The panel is separated from the main chat area by 2 spaces and automatically adjusts its width based on terminal size (minimum 25 characters, or 20% of screen width).

## Usage

Simply run go-magnetar to start the interactive TUI:

```bash
./bin/go-magnetar
```

All existing features work seamlessly:
- Tab completion for commands and file paths
- Command history (↑/↓)
- All slash commands (`/index`, `/fetch`, `/help`, etc.)
- Shell command execution (e.g., `ls -la`, `git status`, `cat file.txt`)
- Skills and preprocessors
- Session management
- Response copying with `/copy` command

## Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `Enter` | Send message or execute command |
| `Shift+Enter` / `Alt+Enter` / `Ctrl+J` | Insert newline |
| `Esc` | Close command/completion picker or cancel current operation |
| `Tab` | Accept selected command/completion or complete file path |
| `↑` / `↓` | Navigate command history, command picker, or completion picker |
| `Page Up` / `Page Down` | Scroll transcript |
| `Shift+Up` / `Shift+Down` | Scroll transcript line by line |
| `Shift+Home` / `Shift+End` | Jump to top/bottom of transcript |
| `Ctrl+A` | Move cursor to start of input line |
| `Ctrl+E` | Move cursor to end of input line |
| `Ctrl+L` | Clear transcript |
| `Ctrl+C` / `Ctrl+D` | Quit |

## Features

### Command History
- Navigate through previous commands using `↑` / `↓` arrow keys
- History is automatically saved to `~/.go-magnetar-history.json`
- Maximum 200 commands stored
- History persists across sessions

### Tab Completion
- Press `Tab` to complete file paths, commands, profile names, and skill names in your input
- Works with absolute paths, relative paths, and `~` expansion
- Automatically adds `/` suffix for directories
- **Works in the middle of messages** - completion works regardless of cursor position (e.g., `/profile def| text2` completes the profile name even with text after it)
- When multiple completions match:
  - First Tab applies common prefix and shows picker with all options
  - Use `↑` / `↓` to navigate through completions
  - Press `Tab` again to accept selected completion
  - Press `Esc` to close picker
- Works for slash commands (e.g., `/ind` → `/index`)
- Works for `/profile` command arguments (e.g., `/profile d` → `/profile default`)
  - Type `/profile` + `Tab` to see all available profiles
  - Type `/profile <partial>` + `Tab` to complete matching profile names
  - Case-insensitive matching (e.g., `/profile DE` matches "default" and "development")
  - Completion works even when cursor is not at the end of the line
  - After completing a profile name, subsequent Tab presses fall back to file path completion
- Works for `/skill` command arguments (e.g., `/skill cod` → `/skill coding-assistant`)
  - Type `/skill` + `Tab` to see all enabled skills
  - Type `/skill <partial>` + `Tab` to complete matching skill names
  - Works with the `/sk` alias as well
  - Case-insensitive matching (e.g., `/skill COD` matches "coding-assistant")
  - Completion works even when cursor is not at the end of the line
  - After completing a skill name, subsequent Tab presses fall back to file path completion

## Mouse Support

The TUI supports mouse interaction:

- **Scroll**: Use mouse wheel to scroll through the transcript
- **Copy text**: The mouse is captured by the TUI for scrolling, so native text selection doesn't work directly

### How to Copy Text

Since the TUI runs in alt-screen mode with mouse capture enabled, you have several options to copy text:

1. **Use `/copy` command** (recommended):
   ```
   /copy      # Copy the most recent response
   /copy 1    # Copy the previous response
   /copy 2    # Copy the response before that
   ```
   This copies the response to your system clipboard. All responses (from agent queries and shell commands) are automatically stored and can be copied later.

2. **Terminal-specific Shift+click** (varies by terminal):
   - **iTerm2**: Hold `Option` while selecting (not Shift)
   - **Kitty**: Hold `Shift+Alt` while selecting
   - **Ghostty**: Hold `Shift` while selecting
   - **WezTerm**: Hold `Shift` while selecting
   - **Alacritty**: Hold `Shift` while selecting
   
   Note: This doesn't work reliably in all terminals.

3. **Use keyboard navigation** to scroll through the transcript:
   - `Shift+Up` / `Shift+Down` — scroll line by line
   - `Page Up` / `Page Down` — scroll by half page
   - `Shift+Home` / `Shift+End` — jump to top/bottom

The `/copy` command is the most reliable way to copy text regardless of your terminal emulator.

## Architecture

The TUI is implemented in `internal/tui/` with a modular architecture:

- `model.go` - Main bubbletea model and layout management
- `blocks.go` - Block system for rendering different content types
- `styles.go` - Color palette and style definitions
- `input.go` - Keyboard input handling
- `command_picker.go` - Inline command selector
- `adapter.go` - Integration with existing ChatAgent

The TUI uses the bubbletea framework for reactive UI updates and maintains full compatibility with the existing agent architecture.

## Future Enhancements

Potential improvements for future versions:
- Syntax highlighting for code blocks in real-time
- Side panel for tool call details
- Model browser for switching models
- Approval workflow for sensitive operations
- Theme customization
