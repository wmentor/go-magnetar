# Agent Tools

go-magnetar provides the following tools for the chat agent:

**Note:** For MCP (Model Context Protocol) server mode (`--mcp` flag), only the following tools are exposed to MCP clients: `web_fetch`, `file_read`, `rag_search`, and `cve_info`. All other tools are available only through the chat REPL interface. See [docs/mcp_mode.md](./mcp_mode.md) for details.

Note that some tools have different names in MCP mode vs. regular mode. For example, `cve` (regular) is called `cve_info` in MCP mode.

| Tool | Signature | Description |
|---|---|---|
| `file_read` | `(filename: string, limit: int, offset: int) -> string` | Reads file contents from the filesystem; supports `.txt`, `.md`, `.csv`, `.tsv`, `.docx`, `.pdf`, `.odt`, `.pptx`, `.xlsx`, `.html`, `.htm`, `.epub`, and `.gz` (transparent decompression); `limit` and `offset` specify line range (0 = read all). See [file_codecs.md](file_codecs.md) for complete format support and codec details |
| `file_list` | `(filter: string) -> []string` | Recursively lists files in the current directory using glob pattern (e.g. `*.go`) |
| `archive_list` | `(filename: string, filter: string) -> string` | Lists files within an archive with metadata (name, size, modification time); `filter` supports glob patterns (e.g., `*.txt`, `docs/*.md`). See [archive.md](archive.md) for complete documentation |
| `archive_read` | `(archive_path: string, file_path: string) -> string` | Reads file contents from within an archive. See [archive.md](archive.md) for complete documentation |
| `file_write` | `(filename: string, content: string) -> bool` | Writes content to a file in the filesystem (blocked in read-only mode); transparently converts Markdown to DOCX or PDF when writing `.docx` or `.pdf` files |
| `edit` | `(filename: string, old_text: string, new_text: string) -> string` | Edits a **plain-text** file by replacing text. **CRITICAL**: `old_text` must appear EXACTLY ONCE in the file. Returns error if `old_text` appears multiple times. Case-sensitive search. Not supported for `.docx`, `.pdf`, `.odt`, `.xlsx`, `.pptx`, `.csv`, `.tsv`, `.html`, `.htm`, `.epub` — use `file_write` for those. |
| `exec` | `(command: string, stdin: string) -> string` | Executes a shell command via `sh -c` with clean environment, current working directory, and built-in safety guard. Command output (stdout+stderr) is displayed in real-time in a 10-line frame; the LLM receives full output (up to 64 KB) |
| `ssh` | `(command: string, stdin: string, addr: string, user: string, dir: string) -> string` | Execute a shell command on a remote server via SSH. Connection parameters loaded from config. `user` and `dir` are optional; if not provided, uses `ssh.user` and `ssh.remote_dir` from config. Command output (stdout+stderr) is displayed in real-time in a 10-line frame; the LLM receives full output (up to 64 KB) |
| `date` | `() -> string` | Returns the current date in the "Mon Jan _2 15:04:05 MST 2006" format |
| `uuid` | `() -> string` | Generates a cryptographically secure UUID v4 identifier |
| `system_grep` | `(filename: string, pattern: string) -> string` | Executes system grep or rg (ripgrep) command with safe parameters: -n (always), -i (case-insensitive for both), -r (recursive for grep, implicit for rg), -E (extended regex for grep, implicit for rg). Uses rg if available, otherwise falls back to grep. |
| `local_changes` | `() -> string` | Returns local Git repository changes: git status, git diff, and git diff --staged output. Useful for reviewing uncommitted changes before pushing to remote repository. |
| `web_fetch` | `(url: string) -> string` | Fetches a web page and returns Markdown content (also fetches Confluence pages, JIRA issues, GitHub repositories/issues lists/milestones/pull requests lists/releases, GitLab merge requests, RSS feeds). See [tool_web_fetch.md](./tool_web_fetch.md) for complete documentation |
| `web_search` | `(query: string) -> string` | Execute web search and return results in Markdown format (e.g., for current events, news, popular topics) |
| `rag_search` | `(query: string) -> string` | Search the knowledge base for relevant information (e.g., for domain-specific questions) |
| `cve` | `(id: string) -> string` | Fetches vulnerability information from OSV database; supports all OSV database identifiers (CVE-, GO-, GHSA-, OSV-, GSD-, ALPINE-, and 50+ more). See [vulnerability_lookup.md](./vulnerability_lookup.md) for complete documentation |
| `github_repo` | `(repo: string) -> string` | Fetches GitHub repository information and returns its details in Markdown format |
| `github_file` | `(repo: string, branch: string, file: string) -> string` | Fetches a file from GitHub repository and returns its content |
| `github_tree` | `(repo: string, branch: string, path: string) -> string` | Lists repository contents at root or specified path |
| `github_issue` | `(repo: string, issue: string) -> string` | Fetches a GitHub issue and its comments, returns issue details in Markdown format |
| `github_milestone` | `(repo: string, milestone: string) -> string` | Fetches a GitHub milestone and returns its details in Markdown format |
| `github_pull_request` | `(repo: string, pr: string) -> string` | Fetches a GitHub pull request with all details including files changed, comments, and reviews |
| `github_release_info` | `(repo: string, tag: string) -> string` | Fetches a GitHub release by tag name and returns its details in Markdown format, including changelog and assets |
| `gitlab_fetch_mr` | `(project_path: string, mr_id: string) -> string` | Fetches a GitLab merge request and returns its details in Markdown format. See [plugin_gitlab.md](./plugin_gitlab.md) for complete documentation |
| `gitlab_repo` | `(project_path: string) -> string` | Fetches GitLab repository information and returns its details in Markdown format. See [plugin_gitlab.md](./plugin_gitlab.md) for complete documentation |
| `gitlab_file` | `(project_path: string, branch: string, file: string) -> string` | Fetches a file from GitLab repository and returns its content. See [plugin_gitlab.md](./plugin_gitlab.md) for complete documentation |
| `gitlab_tree` | `(project_path: string, branch: string, path: string) -> string` | Lists repository contents at root or specified path. See [plugin_gitlab.md](./plugin_gitlab.md) for complete documentation |
| `confluence_page_fetch` | `(page_id: string) -> string` | Fetches a Confluence page by ID and returns its content in Markdown format |
| `confluence_page_edit` | `(page_id: string, markdown: string) -> string` | Edits a Confluence page by converting Markdown to HTML and updating via REST API |
| `confluence_search` | `(query: string, limit: int) -> string` | Search Confluence pages using CQL (Confluence Query Language) and return results in Markdown format. See [tool_confluence_search.md](./tool_confluence_search.md) for complete documentation |
| `smtp` | `(to: string, subject: string, body: string, attachments: []string) -> string` | Sends an email via SMTP with Markdown body (auto-converted to HTML) and optional file attachments. First recipient goes to "To" field, remaining recipients and sender are added to "Cc" field. See [plugin_smtp.md](./plugin_smtp.md) for complete documentation |
| `imap_list_folders` | `() -> []string` | Lists folders in the configured IMAP account. See [plugin_imap.md](./plugin_imap.md) |
| `imap_search` | `(folder?, from?, to?, subject?, since?, before?, unseen?, flagged?, query?) -> []UID` | Searches mail and returns message UIDs. See [plugin_imap.md](./plugin_imap.md) |
| `imap_read` | `(folder?, sequence?, uid?) -> message` | Reads a message with a Markdown body and attachment filenames. See [plugin_imap.md](./plugin_imap.md) |
| `telegram` | `(chat_id: string, text: string, disable_preview: boolean) -> string` | Sends a message to Telegram chat with Markdown-to-HTML conversion. Requires telegram.enable=true, telegram.bot_token in config. Optional: telegram.default_chat_id, telegram.allowed_chat_ids. See [tool_telegram.md](./tool_telegram.md) for complete documentation |
| `slack` | `(channel: string, text: string, thread_ts: string, unfurl_links: boolean, unfurl_media: boolean) -> object` | Posts a message to a Slack channel in Slack's own markdown. Requires slack.enable=true and slack.token; optional: slack.default_channel_id, slack.allowed_channel_ids. See [tool_slack.md](./tool_slack.md) for complete documentation |
| `jira_issue_create` | `(project_key: string, summary: string, description: string, issue_type: string) -> object` | Creates a new JIRA issue with Markdown-to-Jira conversion (blocked in read-only mode). See [tool_jira.md](./tool_jira.md) for complete documentation |
| `agent_<name>` | `(message: string) -> string` | Dynamically generated tools for each available subagent. Each tool invokes a specific agent (e.g., `agent_code_reviewer`, `agent_security_analyzer`). See [tool_agent.md](./tool_agent.md) for complete documentation |
| `flow_<name>` | `(message: string) -> string` | Dynamically generated tools for each enabled flow (flows with `hide.tool: true` are excluded). Each tool executes a complete flow (e.g., `flow_dev_workflow`, `flow_code_review`). See [flow.md](./flow.md#flow-tools) for complete documentation |

## File editing tools

### edit behavior

The `edit` tool performs exact string replacement with strict requirements:

- **Plain-text only**: Works only with plain-text files (`.go`, `.py`, `.js`, `.ts`, `.md`, `.yaml`, `.json`, `.txt`, etc.). Files with a registered codec — `.docx`, `.pdf`, `.pages`, `.odt`, `.xlsx`, `.pptx`, `.csv`, `.tsv`, `.html`, `.htm`, `.epub` — are rejected with an error because their binary/structured format cannot be round-tripped through text replacement. Use `file_write` or a dedicated tool for those formats.
- **Uniqueness**: `old_text` must appear exactly once in the file. If it appears multiple times, the tool returns an error asking you to provide more context to identify a unique occurrence.
- **Case-sensitive**: The search is case-sensitive. "Hello" will NOT match "hello".
- **Exact match**: All whitespace, special characters, and formatting must match exactly.

Use `edit` when you need to make a single, precise replacement in an existing plain-text file.

### Sequential execution guarantee

`file_write` and `edit` are marked `Sequential: true` in the agent's tool execution loop. This means:

- They are **never executed in parallel** with each other or with other tools in the same LLM response.
- They run **one at a time**, in the order the LLM listed them, after all parallel tools (reads, searches) in the same batch have finished.
- Each call sees the fully up-to-date filesystem state written by the previous call.

This prevents the lost-write race condition where two concurrent edits both read the original file and the second overwrites the result of the first.

See [chat_agent_ask.md](./chat_agent_ask.md) for details on tool execution categories.

### Markdown to PDF conversion

When writing to a `.pdf` file, the content is treated as Markdown and rendered to PDF with fonts embedded in the binary (Latin, Cyrillic, Greek, Chinese, Japanese, Korean). See [file_codecs.md](file_codecs.md#pdf-writing).

### Markdown to DOCX conversion

When writing content to a `.docx` file using `file_write`, the content is treated as Markdown and automatically converted to DOCX format. This allows you to write rich documents using Markdown syntax and have them saved as proper Word documents.

### Guidelines

1. Use `file_read` first to see the file contents before editing
2. Use `edit` for single, unique replacements
3. Use `file_write` when you need to create a new file or completely rewrite an existing one
4. Use `file_write` with `.docx` or `.pdf` extension to create DOCX or PDF files from Markdown content (automatic conversion)

## Exec Tool

The `exec` tool executes shell commands and displays output in real-time.

### Real-Time Output Display

Command output (stdout and stderr combined) is streamed to the terminal **as the command executes**:

- **Terminal display**: Output appears in a compact framed box (max 10 lines) that updates in real-time. The frame shows the command label (e.g., "exec: ls -la") and displays the most recent output lines as they arrive.
- **LLM response**: The LLM receives the full output (up to 64 KB). If the output exceeds 64 KB, it's truncated and the LLM is notified.
- **Empty output**: If the command produces no output, nothing is displayed.

The terminal frame uses box-drawing characters to create a visual boundary around the output, making it easy to distinguish command output from other content. As new output arrives, the frame updates to show the latest 10 lines, providing a rolling preview of long-running commands.

### Example

```bash
> exec ls -la
┌─ exec: ls -la ─────────────────────────┐
│ total 24                               │
│ drwxr-xr-x  5 user user 4096 Jan 15 10 │
│ drwxr-xr-x  3 user user 4096 Jan 15 10 │
│ -rw-r--r--  1 user user  220 Jan 15 10 │
│ -rw-r--r--  1 user user  450 Jan 15 10 │
└────────────────────────────────────────┘
```

The output streams into the frame as the command runs, and the LLM receives the complete output to continue the conversation.

## SSH Tool

The `ssh` tool executes shell commands on remote servers via SSH and displays output in real-time, matching the behavior of the `exec` tool.

### Real-Time Output Display

Command output (stdout and stderr combined) is streamed to the terminal **as the command executes**:

- **Terminal display**: Output appears in a compact framed box (max 10 lines) that updates in real-time. The frame shows the command label (e.g., "ssh: user@host: ls -la") and displays the most recent output lines as they arrive.
- **LLM response**: The LLM receives the full output (up to 64 KB). If the output exceeds 64 KB, it's truncated and the LLM is notified.
- **Empty output**: If the command produces no output, nothing is displayed.

The terminal frame uses box-drawing characters to create a visual boundary around the output, making it easy to distinguish command output from other content. As new output arrives, the frame updates to show the latest 10 lines, providing a rolling preview of long-running commands.

### Example

```bash
> ssh ls -la on server.example.com
┌─ ssh: user@server.example.com: ls -la ─────────────────────────┐
│ total 24                                                       │
│ drwxr-xr-x  5 user user 4096 Jan 15 10                         │
│ drwxr-xr-x  3 user user 4096 Jan 15 10                         │
│ -rw-r--r--  1 user user  220 Jan 15 10                         │
│ -rw-r--r--  1 user user  450 Jan 15 10                         │
└────────────────────────────────────────────────────────────────┘
```

The output streams into the frame as the command runs, and the LLM receives the complete output to continue the conversation.

## Search Tools

go-magnetar provides two independent search tools: `web_search` and `rag_search`. Each tool can be called separately or together based on the query requirements. With `web.disable.search: true` the `web_search` tool is not offered (see [Configuration](configuration.md#web-web)).

**Note:** In MCP server mode (`--mcp` flag), only `rag_search` is available among the search tools. The `web_search` tool is not exposed via MCP. Use `web_fetch` for fetching specific URLs.

### web_search

Execute web search and return results in Markdown format. Use `web_search` for:
- Time-sensitive queries (current events, news, popular topics)
- General knowledge questions
- Information not in the knowledge base

### rag_search

Search the knowledge base for relevant information. Use `rag_search` for:
- Domain-specific questions
- Questions about documents in the knowledge base
- Historical or archived information

### Search Strategy

The agent can choose to call either `web_search`, `rag_search`, or both tools based on the query requirements:

- For time-sensitive or general knowledge queries: use `web_search`
- For domain-specific questions: use `rag_search`
- For comprehensive answers: use both tools in parallel

When results from either tool are relevant, the answer is formed exclusively based on those results. If both tools provide no relevant results, the agent explicitly states this.

### Search Tool Call Limit

To prevent infinite loops, each user request is limited to a maximum number of search-related tool calls. Each search tool (`web_search` and `rag_search`) counts as 1 search call independently. By default, the limit is 20 calls per request. When the limit is exceeded, an error message is sent to the LLM and no more search tools are invoked for that request.

See [chat_agent_ask.md](./chat_agent_ask.md) for complete documentation on the Ask method, including tool categorization, protection mechanisms, and full algorithm description.

