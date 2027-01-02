# Chat Commands

go-magnetar provides several built-in chat commands accessible from the interactive REPL.

## Built-in Chat Commands

| Command | Aliases | Description |
|---|---|---|
| `/agent [agent_name] [request]` | — | List available subagents or switch to a named subagent |
| `/clear` | — | Clear the terminal screen |
| `/compact [soft\|full]` | — | Immediately compress conversation history via the summarizer |
| `/confluence.edit` | — | Edit a Confluence page using Markdown content from a file |
| `/continue <message>` | — | Continue conversation with the last used subagent |
| `/copy [index]` | `/c` | Copy an assistant answer to clipboard (default: the last one) |
| `/exec` | — | Execute a shell command, redirect stdout/stderr, print exit code on failure |
| `/exit` | `/quit` | End the session and exit the program |
| `/fetch` | `/f` | Fetch content from a URL, optionally save to file |
| `/flow` | — | List available flows (flows with `hide.command: true` are excluded) |
| `/<flow-name> [message]` | — | Execute a flow directly (e.g., `/dev-workflow Implement feature`) |
| `/help` | `/h` | Show the list of available chat commands |
| `/hotkeys` | - | Show keyboard shortcuts and special keys information |
| `/idxtab` | — | Index multiple files/URLs from a JSON lines file (one per line, format: `{"source":"path\|url","message":"text"}`) |
| `/index` | `/i` | Index a file, URL, or directory into RAG knowledge base (use `-r` for directories) |
| `/init` | — | Initialize project documentation (AGENTS.md) by analyzing codebase structure |
| `/new` | — | Start a new chat session |
| `/profile` | — | Show current profile or switch to a different profile |
| `/prompt [file]` | — | Show current system prompt or save it to a file |
| `/readonly` | — | Toggle read-only mode (blocks all modification operations) |
| `/revert` | `/r` | Revert to the previous assistant answer and display it again |
| `/session.save` | — | Save the full conversation history to a file (uncompacted, even after `/compact`) |
| `/skill` | `/sk` | List available skills or load/activate a skill |
| `/<skill-name> [message]` | — | Run a skill directly (e.g., `/coding Write a function`) |
| `/stat` | — | Print context statistics: messages, tokens, bytes, LLM model, RAG model, vector size |
| `/timing` | — | Toggle execution time display (on\|off) |
| `/tool` | — | Execute a registered tool directly with JSON parameters |
| `/tools` | `/t` | List all available tools and their descriptions |
| `/write` | `/w` | Write content to a file |

## /hotkeys Command

Show keyboard shortcuts and special keys information:

```
> /hotkeys
## Keyboard Shortcuts and Special Keys

The following keyboard shortcuts and special keys are supported in the chat REPL:

| Shortcut | Description |
|----------|-------------|
| **Ctrl+L** | Clear the screen |
| **Esc** | Interrupt execution |
| **↑/↓** | Navigate command history |
| **Ctrl+A** | Move cursor to start of input line |
| **Ctrl+E** | Move cursor to end of input line |
| **Ctrl+C** | Interrupt execution (if applicable) |
| **Ctrl+D** | Exit (EOF) |

### Details

- **Ctrl+L**: Clears the terminal screen, removing all previous output while preserving the current input line.
- **Esc**: Immediately interrupts any ongoing execution or LLM response, returning control to the prompt.
- **↑/↓**: Navigate through your command history. Press **↑** to cycle through previous commands and **↓** to move forward.
- **Ctrl+A**: Moves the cursor to the beginning of the input line.
- **Ctrl+E**: Moves the cursor to the end of the input line.
- **Ctrl+C**: Sends an interrupt signal to terminate the current process. Use this to stop long-running operations.
- **Ctrl+D**: Sends an EOF (End of File) signal to exit the REPL session. This is equivalent to typing `/exit`.
```

This command displays all available keyboard shortcuts for interacting with the go-magnetar REPL. These shortcuts help you navigate and control the application without using chat commands.

### Usage

```
/hotkeys
```

### Keyboard Shortcuts

| Shortcut | Description |
|----------|-------------|
| **Ctrl+L** | Clear the screen (same as `/clear` command) |
| **Esc** | Interrupt execution (stops long-running operations) |
| **↑/↓** | Navigate command history (scroll through previously entered commands) |
| **Ctrl+A** | Move cursor to start of input line |
| **Ctrl+E** | Move cursor to end of input line |
| **Ctrl+C** | Interrupt execution (stops long-running operations) |
| **Ctrl+D** | Exit the program (EOF signal) |

### Examples

Display keyboard shortcuts:
```
> /hotkeys
## Keyboard Shortcuts and Special Keys

The following keyboard shortcuts and special keys are supported in the chat REPL:

| Shortcut | Description |
|----------|-------------|
| **Ctrl+L** | Clear the screen |
| **Esc** | Interrupt execution |
| **↑/↓** | Navigate command history |
| **Ctrl+A** | Move cursor to start of input line |
| **Ctrl+E** | Move cursor to end of input line |
| **Ctrl+C** | Interrupt execution (if applicable) |
| **Ctrl+D** | Exit (EOF) |

### Details

- **Ctrl+L**: Clears the terminal screen, removing all previous output while preserving the current input line.
- **Esc**: Immediately interrupts any ongoing execution or LLM response, returning control to the prompt.
- **↑/↓**: Navigate through your command history. Press **↑** to cycle through previous commands and **↓** to move forward.
- **Ctrl+A**: Moves the cursor to the beginning of the input line.
- **Ctrl+E**: Moves the cursor to the end of the input line.
- **Ctrl+C**: Sends an interrupt signal to terminate the current process. Use this to stop long-running operations.
- **Ctrl+D**: Sends an EOF (End of File) signal to exit the REPL session. This is equivalent to typing `/exit`.
```

### Notes

- `Ctrl+L` and `/clear` both clear the screen but preserve conversation history
- `Esc` and `Ctrl+C` both interrupt execution; use whichever is more convenient
- Command history navigation works with all previously entered commands (chat and chat commands)
- `Ctrl+D` sends an EOF signal to terminate the session gracefully
- `Ctrl+A` and `Ctrl+E` provide quick cursor navigation within the input field

## Shell Command Direct Execution

If your message starts with a shell command (e.g., `ls`, `git`, `cat`, `grep`), the agent automatically detects it and executes it in your shell without requiring the `/exec` prefix. This allows you to combine the chat interface with your terminal interpreter without switching contexts.

**Examples:**
```
> ls -la
> git status
> grep pattern file.txt
> cat config.yml
```

This feature works seamlessly with the agent's tool calling capabilities, enabling you to:
- Execute shell commands naturally in your conversation flow
- Combine shell commands with RAG search and other tools
- Avoid context switching between chat and terminal

## /agent Command

Run `/agent` without arguments to list enabled subagents from the agent store.
Each entry shows the agent name (formatted in backticks) and its description when one is provided.
Disabled agents and agents with `hide.command: true` are omitted. Listing agents does not make a model request.

```
> /agent
Available agents:
  * `research` - Research assistant
  * `coding` - Programming assistant
```

To initialize a named subagent, use `/agent <agent_name>`. Add a request after
the name to send it to that subagent: `/agent <agent_name> <request>`.

**Note:** Agents with `hide.command: true` are hidden from this listing and do not have dedicated `/agent-name` chat commands registered. However, they remain available as tools for other agents (unless `hide.tool: true` is also set). Agents with `hide.tool: true` do not have `agent_<name>` tools registered but are still listed here (unless `hide.command: true` is also set). See [agent_system.md](./agent_system.md) for details on hidden agents.

## /continue Command

Continue conversation with the last used subagent:

```
> /agent research What is Go?
Go is a statically typed, compiled programming language...
> /continue Can you explain its concurrency model?
Go's concurrency model is based on CSP (Communicating Sequential Processes)...
```

The `/continue` command allows you to resume interaction with the last active subagent without re-specifying the agent name. This is useful when you need to ask follow-up questions or provide additional context to the same subagent.

**Usage:**
```
/continue <message>
```

**Parameters:**
- `message` — Your message or question for the subagent

**Behavior:**
- Stores the subagent instance when `/agent` command is executed
- Preserves conversation context with the selected subagent
- Allows seamless continuation of dialogue without re-specifying agent name
- Returns error if no agent is available (no previous `/agent` command was executed)

**Examples:**

Continue with the last subagent:
```
> /agent coding How to implement a binary tree in Go?
// Code example for binary tree implementation...
> /continue Can you add unit tests for this implementation?
// Unit tests for binary tree...
```

Error when no agent is available:
```
> /continue What is Go?
Error: no agent available to continue the conversation
```

## /compact Command

Immediately compress conversation history via the summarizer:

```
> /compact
Context compacted: 12 → 7 messages.

> /compact soft
Context compacted: 12 → 7 messages.

> /compact full
Context compacted: 12 → 2 messages.
```

- `/compact` — runs compaction using the strategy configured via `compact.mode` in `config.yml` (`soft` by default).
- `/compact soft` — runs direct soft compaction (preserves the last `compact.save_tail` messages).
- `/compact full` — runs full compaction (summarizes the entire conversation into a single message).

The default strategy configured via `compact.mode` in `config.yml` supports:

- **`soft`** (default): Summarizes older conversation messages while preserving the last `compact.save_tail` messages unchanged (`[system, summary, ...tail]`).
- **`compact`**: Reads the full conversation history, uses the LLM to generate a summary of the entire conversation, and replaces the entire history with a single summary message alongside the system prompt (`[system, summary]`).

**Configuration:**

```yaml
compact:
  mode: soft      # soft (default) or compact
  threshold: 0    # token threshold for automatic compaction (0 = 80% of llm.context)
  save_tail: 6    # trailing messages preserved in soft mode
```

## /clear Command

Clear the terminal screen and remove all visible content from the transcript:

```
> /clear
```

The command clears the visible output area while preserving the conversation history and context. This is useful for:

- **Cleaning up the workspace**: Remove clutter from the terminal after long conversations
- **Starting fresh visually**: Clear previous output without losing conversation context
- **Better readability**: Make room for new content when the screen becomes crowded

You can also use `clear` without the slash prefix, or press `Ctrl+L` to achieve the same result.

**Note:** The command only clears the visual display. The conversation history, indexed documents, and all other state remain intact.

**Memory Management:** The TUI automatically limits the transcript to the last 10,000 blocks to prevent memory issues during long sessions. When this limit is reached, the oldest blocks are automatically removed. Use `/clear` to manually clear the transcript at any time.

## /fetch Command

Fetch content from a URL, optionally save to file:

```
> /fetch https://example.com/article
> /fetch https://example.com/article output.md
```

The command cleans HTML content and converts it to Markdown. If a filename is provided, the content is saved to that file; otherwise, it's displayed in the terminal (using `less` if available).

## /index Command

Index a file, URL, or directory into the RAG knowledge base:

```
> /index docs/guide.md
> /index https://example.com/article
> /index docs/ -r
> /index project/ -r -m "API documentation"
```

The command detects whether the target is a URL, a directory, or a file. Directories require `-r` (or `--recursive`) to be indexed recursively; the flag is ignored for files and URLs. Use `-m <message>` to prepend context to each chunk.

When indexing a directory, files with a supported extension are indexed: plain text (`.md`, `.txt`), source code (`.go`, `.py`, `.js`, `.jsx`, `.ts`, `.tsx`, `.php`, `.rb`, `.rs`, `.c`, `.h`, `.cpp`, `.hpp`, `.java`, `.sh`), config files (`.yaml`, `.yml`, `.toml`, `.ini`) and the formats listed in [file_codecs.md](file_codecs.md). Files without an extension (such as `Makefile` or `Dockerfile`) and `.json` files are skipped. Hidden directories (names starting with `.`) are skipped, plus `node_modules` and `__pycache__`. A file that cannot be read or indexed is reported with a warning and does not stop the run. A summary with the number of files, chunks and failures is printed at the end.

## /exec Command

Execute a shell command and redirect stdout/stderr to the console:

```
> /exec ls -la
> /exec grep pattern file.txt
> /exec go build ./...
```

**Usage:**
```
/exec <command> [args...]
```

**Parameters:**
- `command` — Shell command to execute (e.g., `ls`, `grep`, `cat`)
- `args` — Additional arguments for the command

**Output:**
- `stdout` and `stderr` are printed directly to the console
- If the command fails (exit code != 0), the exit code is printed at the end: `[Exit code: N]`
- For non-command errors (e.g., command not found), an `[Error: <error message>]` line is printed

**Security:**
The command is blocked if it contains dangerous patterns:
- `rm -rf /` — recursive deletion of root directory
- `rm -rf *` — recursive deletion of all files in current directory
- `dd` with `if=` parameter — direct memory access (e.g., `dd if=/dev/zero`)
- `mkfs` — create filesystem commands
- `fdisk` — disk partitioning tool
- `bash -c`, `sh -c`, `zsh -c` — execute command from string argument
- `curl ... | bash`, `wget ... | sh` — download and pipe to shell

**Examples:**

Display files in current directory:
```
> /exec ls -la
total 123
drwxr-xr-x  10 user  staff   320 Oct 18 12:00 .
drwxr-xr-x  10 user  staff   320 Oct 17 10:30 ..
...
```

Search for pattern in file:
```
> /exec grep "TODO" *.go
file1.go:42:    // TODO: implement this
file2.go:15:    // TODO: fix this bug
```

Run Go build:
```
> /exec go build -v ./...
github.com/wmentor/go-magnetar
```

Command with failure (exit code printed):
```
> /exec cat nonexistent.txt
cat: nonexistent.txt: No such file or directory

[Exit code: 1]
```

Command not found (error printed):
```
> /exec nonexistentcommand
zsh:1: command not found: nonexistentcommand

[Error: exit status 127]
```

## /confluence.edit Command

Edit a Confluence page by uploading Markdown content:

```
> /confluence.edit <url> <markdown_file>
```

**Parameters:**
- `url` — Confluence page URL (supports full or short links)
- `markdown_file` — Path to local Markdown file containing the new page content

**Example:**
```
> /confluence.edit https://confluence.example.com/spaces/TEAM/pages/123456 /path/to/content.md
```

The command:
1. Extracts page ID and space key from the URL
2. Reads Markdown content from the specified file
3. Converts Markdown to HTML for Confluence storage format
4. Updates the page via Confluence REST API
5. Increments page version number automatically

**Configuration:**

Enable Confluence editing in your config:

```yaml
confluence:
  enable: true
  base_url: https://confluence.example.com
  api_key: $env:CONFLUENCE_API_KEY
```

See [docs/security.md](./security.md) for Confluence security considerations.

## /copy Command

Copy a response from the response history to the clipboard. This includes assistant answers and output from chat commands:

```
> /copy
Response copied to clipboard
```

The optional `index` selects which response to copy, counting back from the most recent one:

| Index | Response |
|---|---|
| `0` (default) | The most recent response |
| `1` | The response before the most recent one |
| `n` | The response `n` steps back |

```
> /copy 1
Response copied to clipboard
```

If the index is not a non-negative integer, the command prints its usage. If no response is stored at the requested index, nothing is copied:

```
> /copy 5
Nothing to copy: no response found at index 5
```


## /new Command

Start a new session and clear conversation history:

```
> /new
New session started. Context cleared.
```


## Paste Buffer

When pasting text into the chat input (via Ctrl+V or terminal bracketed paste), go-magnetar optimizes the experience based on content size:

**Short text** (≤32 characters, no newlines/tabs):
- Inserted directly into the input field
- Behaves like normal typing

**Long or multiline text** (>32 characters OR contains newlines/tabs):
- A placeholder `[PASTE-N]` is inserted instead (e.g., `[PASTE-1]`, `[PASTE-2]`)
- The actual content is stored in a buffer
- Placeholders are automatically replaced with the original content when you press Enter

**Example:**
```
> Please review this code:
[PASTE-1]

# After pressing Enter, [PASTE-1] is replaced with the full pasted content
```

**Notes:**
- Multiple pastes in the same input create sequential placeholders: `[PASTE-1]`, `[PASTE-2]`, etc.
- Placeholders are reset after each message is sent
- If you manually type `[PASTE-N]` where N exceeds the buffer size, it's left as-is
- This optimization prevents terminal rendering issues with large pasted content

## Mouse Text Selection

In the interactive TUI mode, you can select text with the mouse and copy it to the clipboard:

1. **Click and drag** with the left mouse button to select text in the transcript area
2. **Real-time visual highlighting** - the selected text is highlighted in purple **immediately as you drag**
3. **Release the mouse button** to automatically copy the selected text to the clipboard
4. **Confirmation message** - a green "✓ Copied to clipboard" notification appears
5. **Selection disappears** - the purple highlighting is removed after copying
6. The selected text is copied as plain text (without formatting or colors)

**Features:**
- Works with single-line and multi-line selections
- Supports selecting in any direction (left-to-right, right-to-left, top-to-bottom, bottom-to-top)
- **Real-time visual feedback** - highlighting updates instantly as you move the mouse
- Automatic confirmation message after successful copy
- Compatible with scroll wheel navigation

**Example:**
```
> What is Go?
Go is a statically typed, compiled programming language...

# Start selecting with mouse → purple highlighting appears immediately
# Continue dragging → highlighting updates in real-time
# Release mouse → text copied to clipboard
# Green notification: "✓ Copied to clipboard"
# Highlighting disappears
# Paste anywhere with Ctrl+V (or Cmd+V on macOS)
```

**Notes:**
- Mouse selection only works in the transcript (output) area
- The purple highlighting provides instant visual feedback during selection
- The green confirmation message confirms successful copying
- If the selected text is empty or contains only whitespace, nothing is copied and no notification is shown
- If clipboard is unavailable, the selection still works but copying may fail silently
- Selection coordinates are stored in content space, so they remain accurate even when scrolling
- Selection highlighting updates correctly when scrolling with mouse wheel during active selection
- Selection is cleared after copying to avoid visual clutter

## /revert Command

**/revert — the time machine for your conversation**

Revert to the previous assistant answer and display it again:

```
> /revert
Reverted to previous answer:
This is the previous answer
```

The `/revert` command acts as a **time machine** for your conversation. It undoes the last turn of the conversation by removing all messages after the last assistant answer (including the most recent user message), effectively rolling back the conversation to the previous state and displaying the previous answer. This is useful for:

- **Reviewing past responses**: See what the assistant previously said without navigating through history
- **Trying a different approach**: Go back to a previous point and change your question or request
- **Correcting course**: If the conversation took an unexpected turn, use `/revert` to go back and start fresh
- **Comparing answers**: Review previous responses side-by-side with your current context

The command:
- Identifies the last assistant answer (skipping tool calls)
- Removes all subsequent messages (including the last user message)
- Re-displays the previous answer

If there is only one assistant answer or no assistant answer in the conversation history, the command displays an appropriate message.

## /profile Command

Display available profiles and their status:

```
> /profile
Available profiles:
 * > default
    production
    development

Current profile: default
LLM model: gpt-4o
Total messages: 15
```

Switch to a different profile:

```
> /profile production
Switched to profile: production
```

**Tab Completion:** The `/profile` command supports tab completion for profile names:
- Type `/profile` + `Tab` to see all available profiles
- Type `/profile <partial>` + `Tab` to complete matching profile names (e.g., `/profile d` → `/profile default`)
- Completion is case-insensitive (e.g., `/profile DE` matches "default" and "development")
- When multiple profiles match, a picker is shown for navigation with `↑`/`↓` arrows
- Completion works even when cursor is not at the end of the line (e.g., `/profile def| text2` completes the profile name)
- After completing a profile name, subsequent Tab presses fall back to file path completion

## /prompt Command

Display the current system prompt or save it to a file:

```
> /prompt
You are a helpful assistant with access to various tools...

> /prompt system.txt
System prompt saved to system.txt
```

**Usage:**
- `/prompt` — display the current system prompt in the terminal
- `/prompt <file>` — save the system prompt to the specified file

**Parameters:**
- `file` (optional) — path to the file where the system prompt should be saved

**Behavior:**
- Without arguments, the command outputs the full system prompt text to the terminal
- With a filename argument, the system prompt is written to that file
- If no messages exist in the conversation context, displays an appropriate message
- Returns an error if the file cannot be written (e.g., invalid path, permission denied)

**Examples:**

View the current system prompt:
```
> /prompt
You are a helpful assistant. You have access to various tools and can search the web...
```

Save the system prompt to a file for review or editing:
```
> /prompt my_prompt.txt
System prompt saved to my_prompt.txt
```

## /skill Command

List available skills or load/activate a skill:

```
> /skill
Available skills:
  * `coding` - Programming and code assistance
  * `writing` - Writing and content creation
```

Load a skill:

```
> /skill coding
Loaded skill: coding
```

Load a skill with context:

```
> /skill writing "Help me write a blog post"
Loaded skill: writing
```

The `/sk` alias provides a shorter alternative:

```
> /sk coding
Loaded skill: coding
```

**Tab Completion:** The `/skill` command supports tab completion for skill names:
- Type `/skill` + `Tab` to see all enabled skills
- Type `/skill <partial>` + `Tab` to complete matching skill names (e.g., `/skill cod` → `/skill coding`)
- Works with the `/sk` alias as well (e.g., `/sk cod` + `Tab`)
- Completion is case-insensitive (e.g., `/skill COD` matches "coding")
- When multiple skills match, a picker is shown for navigation with `↑`/`↓` arrows
- Completion works even when cursor is not at the end of the line (e.g., `/skill cod| text` completes the skill name)
- After completing a skill name, subsequent Tab presses fall back to file path completion

When a skill is loaded, the command injects synthetic messages into the conversation history that simulate the LLM having called the `skill` tool itself. This produces more reliable adherence to skill instructions than plain text injection. The skill content is protected from immediate compaction even in long conversations.

See [docs/skill.md](./skill.md) for complete skill documentation, including how skill content is applied to the conversation.

## /timing Command

Display or toggle execution time measurement:

```
> /timing on
Execution time measurement enabled.
— Execution time: 0s
```

> What is Go?
Go is a statically typed, compiled programming language designed for simplicity, reliability, and efficiency.
— Execution time: 1.234s

> /timing off
Execution time measurement disabled.
```

**Parameters:**
- `on` — enable execution time display
- `off` — disable execution time display
- (no args) — show current status

The time shown runs from the chat command (if one was called) to the end of the answer, or covers only the chat command when it has no content to send to the model. Only one value is shown per response.

**CLI Flag:**

```bash
```

It only sets the starting value; `/timing off` still turns the display off.

**Output Format:**
Timing is displayed after each response as a single line:

```
— Execution time: 1.234s
```

Duration is Go's `time.Duration` text:
- rounded to the millisecond below 10 seconds (`850ms`, `1.234s`)
- rounded to the second from 10 seconds up (`12s`, `1m16s`)

## /tool Command

Execute any registered plugin tool directly from the REPL by passing its name and optional JSON parameters:

```
/tool <tool_name> [json_params]
```

**Parameters:**
- `tool_name` — Registered tool name (run `/tools` to list available tools)
- `json_params` — Optional JSON object matching the tool's parameter schema (defaults to `{}` if omitted)

**Behavior:**
- Validates that `json_params` is a single valid JSON object (rejects malformed JSON, trailing tokens, and non-object values such as `null`, arrays, strings, or numbers)
- Resolves the tool from the registered tool store and respects session settings such as `--read-only` (`/readonly`) and sensitive data masking
- Displays the tool's output directly in the terminal without sending a prompt to the LLM
- Saves successful tool outputs to the response history so they can be copied with `/copy`
- Displays clear error messages for missing tools, invalid JSON, schema validation failures, or tool execution errors

**Examples:**

Run a tool that takes no parameters (defaults to `{}`):
```
> /tool date
Mon Nov 28 14:00:00 UTC 2026
```

Run a tool with JSON parameters:
```
> /tool file_read {"filename": "README.md", "start_line": 1, "end_line": 20}
```

Unknown tool or malformed JSON:
```
> /tool unknown_tool {}
Error: tool "unknown_tool" not found. Use /tools to list available tools.

> /tool file_read {invalid}
Error: invalid JSON parameters: ...
```

## /tools Command

Run `/tools` (or alias `/t`) without arguments to list all registered tools with their names and descriptions:

```
> /tools
Available tools:
  * confluence_page_get - Get content of Confluence page by ID
  * file_read - Read file content
  * web_search - Search web using DuckDuckGo
```

Tools are sorted alphabetically by their name for easy discovery.

## /init Command

Initialize project documentation by scanning project structure and generating an `AGENTS.md` file:

```
> /init
Initializing project: analyzing structure and generating AGENTS.md...
```

The command:
- Checks if `AGENTS.md`, `CLAUDE.md` or `GEMINI.md` already exists in the current directory; if found, reports that the project is already initialized.
- Scans top-level files and directories to detect key build configurations, dependencies, and project conventions (e.g., `go.mod`, `package.json`, `Cargo.toml`, `Makefile`, `Dockerfile`).
- Invokes the language model to analyze the codebase and write a comprehensive `AGENTS.md` file in the project root.


## Command Syntax

Commands are entered in the REPL and always start with `/`:

```
> /help
> /exit
> /index docs/guide.md
> /session.save /tmp/session.json
```

## Command History

The chat agent maintains command history in `~/.go-magnetar-history.json`. Use **↑/↓** arrows to navigate through previously entered commands.

### History Storage

- **Location**: `~/.go-magnetar-history.json`
- **Format**: JSON lines file (one command per line)
- **Limit**: 200 entries (oldest entries are removed when limit is exceeded)

### Usage

- **↑** — navigate to previous command
- **↓** — navigate to next command

### Example

```
> ./bin/go-magnetar
> /index docs/guide.md
Indexed 15 chunks from docs/guide.md
> /fetch https://example.com/article
> # Press ↑ to see previous commands
```

## Command Execution Flow

1. Input is stripped of leading `/` and split into `name` + `args` on the first space
2. Command matching is case-insensitive against `Name` and `Aliases`
3. Commands are never added to the message history
4. Commands are dispatched by iterating over `plugin.ChatCommands()`

## Saving and Loading Sessions

### Save a session

To save your current conversation session:

```
/session.save /path/to/session.json
```

The **archival full log** is saved — the complete conversation history, never the compacted working context. Even after `/compact` (manual or automatic), the saved file contains every original message, so no history is lost.

The session is saved in OpenAI-compatible JSON format with the following structure:

```json
[
  {
    "role": "system",
    "content": "You are a helpful assistant..."
  },
  {
    "role": "user",
    "content": "Hello"
  },
  {
    "role": "assistant",
    "content": "Hi there! How can I help you?"
  }
]
```

### Load a session on startup

To load a previously saved session:

```bash
go-magnetar --session /path/to/session.json
```

The conversation history is restored, and you can continue from where you left off.

### Non-interactive mode with session

You can also use saved sessions with the `-f` flag:

```bash
go-magnetar -f commands.txt --session session.json
```

In this mode, text preprocessors are applied but chat commands (e.g., `/readonly`, `/fetch`, `/index`) are not available.

## Text Preprocessing

See [docs/preprocessor.md](./preprocessor.md) for a complete reference on text preprocessors and available placeholders.
