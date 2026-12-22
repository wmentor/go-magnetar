# Security

See also: [docs/data_residency.md](./data_residency.md) for information about local data processing and zero-data-exfiltration configurations.

## ExecGuard: Pattern-Based Command Security

All commands executed via the `exec` tool are validated by ExecGuard before execution. ExecGuard uses pattern-based rules to determine which commands are allowed, providing deterministic and fast command security without requiring LLM calls.

See [ExecGuard Documentation](./security/exec-guard.md) for complete details on configuration, pattern matching rules, access modes, and compound command handling.

### Key Features

- **Pattern matching**: Uses `filepath.Match` syntax with `*` wildcard support
- **Access modes**: `ro` (read-only command, allowed in any mode), `rw` (read-write command, allowed only in normal mode), `ask` (requires confirmation), `deny` (always forbidden)
- **Specificity rules**: Longer patterns win; non-wildcard patterns take precedence at same length
- **Allowlist mode**: When any rule is present, unmatched commands are forbidden by default
- **Compound command parsing**: Parses shell syntax via `mvdan.cc/sh/v3` to check all sub-commands in pipelines, conditionals, and loops

### Configuration Example

```yaml
guard:
  exec:
    "ls *": "ro"               # Read-only command, allowed in any mode
    "cat *": "ro"              # Read-only command, allowed in any mode
    "grep *": "ro"             # Read-only command, allowed in any mode
    "rm *": "rw"               # Read-write command, blocked in ReadOnly mode
    "sudo *": "deny"           # Always forbidden
    "git push": "ask"          # Require confirmation
    "docker *": "rw"           # Read-write command, blocked in ReadOnly mode
```

### Read-Only Mode

When the system is in read-only mode (via `/readonly` command or `--read-only` flag), commands with `ro` access mode are always allowed (safe read-only commands), but `rw` mode commands become forbidden (commands that modify state). Commands with `deny` or unmatched commands (in allowlist mode) remain forbidden.

### Environment Variable Filtering

Sensitive environment variables containing patterns like `PASS`, `SEC`, `CRED`, `TOKEN`, `KEY`, `AUTH`, `PWD`, `CERT`, `SIGN`, `SALT`, `BEARER`, `AMQP`, `CONNECT` are filtered out before command execution to prevent accidental exposure of secrets.

## Extra protection

For enhanced security, certain plugins provide additional protection mechanisms beyond the global read-only mode:

### Confluence plugin: read-only mode

The Confluence plugin supports a `readonly` configuration parameter that completely disables Confluence page editing:

```yaml
confluence:
  enable: true
  readonly: true  # Disables confluence_page_edit tool registration
  base_url: https://your-domain.atlassian.net
  api_key: ""  # API key not required in read-only mode
```

When `confluence.readonly` is set to `true`:
- The `confluence_page_edit` tool is **not registered**, making it impossible for the agent to invoke it
- This setting persists across sessions and cannot be overridden at runtime
- Useful for production systems or audit scenarios where Confluence editing should never be allowed

Note: If the Confluence plugin is enabled without the `readonly` flag, the API key is required for the `confluence_page_edit` tool to function.

## Root user prevention

The application **cannot be run as root user**. If the current user is `root` (username or UID 0), the application prints an error message and exits immediately to prevent accidental system-wide modifications.

## FileGuard: Directory-Based Access Control

go-magnetar provides directory-based access control through the `FileGuard` component. See [FileGuard Documentation](./security/file-guard.md) for complete details on configuration, access modes, priority rules, the `Check` API, and single-directory confinement (creating a guard with one `rw` directory rule, used by the [ACP protocol core](./acp.md) for per-session cwd sandboxing).

## IsSafePath Security Function

The `IsSafePath` function in `internal/security/is_safe_path.go` validates file paths to prevent unauthorized file access. It performs the following checks:

- **FileGuard enforcement**: Validates paths against FileGuard's directory rules before allowing access
- **Dangerous pattern blocking**: Blocks access to sensitive system files (`/etc/passwd`, `/etc/shadow`, `/.git/`, `.ssh/`, etc.)
- **Path traversal prevention**: Detects and blocks `../` sequences that escape allowed directories
- **Absolute path validation**: Verifies absolute paths match configured directory rules

## Data Residency

See [docs/data_residency.md](./data_residency.md) for complete information about local data processing, Chromem architecture, and privacy guarantees.

## Sensitive Data Masking

go-magnetar automatically masks sensitive data in both user inputs and tool responses to prevent accidental leakage of secrets and personal information.

### How It Works

The built-in `internal/mask.Service` automatically processes:

1. **System prompts** - The initial system prompt is masked before being sent to the LLM
2. **User inputs** - All user messages are masked before being added to conversation history
3. **Tool responses** - Results from all tools are masked before being returned to the LLM

### What Gets Masked

The mask service automatically detects and replaces the following patterns:

| Pattern | Replacement |
|---------|-------------|
| Email addresses | `[MASKED_EMAIL]` |
| Phone numbers | `[MASKED_PHONE]` |
| IPv4 and IPv6 addresses | `[MASKED_IP]` |
| GitHub tokens | `[MASKED_TOKEN]` |
| GitLab tokens | `[MASKED_TOKEN]` |
| AWS tokens | `[MASKED_TOKEN]` |
| Google API keys, OAuth 2.0 tokens (`ya29.*`), and service account JSON | `[MASKED_TOKEN]` |
| Russian passport | `[MASKED_PASSPORT]` |
| Russian SNILS | `[MASKED_SNILS]` |
| US Social Security Number (SSN) | `[MASK_SSN]` |
| Credit card number (16 digits in groups of 4, separated by spaces or dashes) | `[MASK_CARD]` |

#### Google API Key Masking

The mask service detects and redacts Google credentials across all masked outputs:
- **Google Cloud API keys** (`AIza...`, 39 characters) -> `[MASKED_TOKEN]`
- **Google OAuth 2.0 access tokens** (`ya29....`) -> `[MASKED_TOKEN]`
- **Google service account JSON** (JSON objects containing `"type": "service_account"`) -> `[MASKED_TOKEN]`

Example:
```text
API key: AIzaSyA1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6q  ->  API key: [MASKED_TOKEN]
Token: ya29.a0AfH6SMC1234567890                ->  Token: [MASKED_TOKEN]
```

### Configuration

Sensitive data masking is enabled by default via the mask plugin. You can configure it in your config file:

```yaml
mask:
  enable: true          # Set to false to disable masking (not recommended)
  skip:
    email: false        # Set to true to skip email masking
    phone: false        # Set to true to skip phone number masking
    ip: false           # Set to true to skip all IP address masking, or specify exclusion rules:
    # ip:
    #   - "192.168.1.1"     # Single IP exclusion (IPv4 or IPv6 e.g., "2001:db8::1")
    #   - "192.168.1.0/24"  # CIDR subnet exclusion (e.g., "2001:db8::/32")
    #   - "10.0.*.*"        # Wildcard pattern exclusion
```

### Important Notes

- **Always enabled**: Masking runs automatically for all inputs and outputs - there's no way to disable it per-request
- **Non-intrusive**: Masked data is only replaced in the conversation history; original values are never stored
- **Persists across sessions**: Masked data remains masked even when loading saved conversation sessions
- **Tool-specific**: Each tool receives its own masked context, ensuring proper isolation

See [Configuration > Mask Plugin](./configuration.md#mask-plugin) for more details on configuring the mask plugin.
