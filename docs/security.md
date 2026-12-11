# Security

See also: [docs/data_residency.md](./data_residency.md) for information about local data processing and zero-data-exfiltration configurations.

## Command safety guard

All commands executed via the `exec` tool are analyzed by a built-in security guard before execution. The guard uses an LLM to evaluate whether a command is safe based on several criteria:

- **Destructive commands**: `rm -rf /`, `sudo`, `mkfs`, `dd` with `/dev/`, `fdisk`, `chmod 777`, `rd`, `rmdir`, `reboot`, `shutdown`, `del`, `assoc`
- **Shell pipes**: `| bash`, `| sh`, `| zsh`
- **Git modifications**: `git commit`, `push`, `rebase`, `pull`, `cherry-pick`, `reset`, `stash`, `clean`, `reflog`, `clone`
- **System-level operations**: `su`, `chmod`, `chown`, `dscl`, `fdisk`, `format`, `dseditgroup`, `brew`, `dpkg`, `apt`, `cargo`, `rpm`, `npm`, `apt-get`, `groupadd`, `usermod`, `gpasswd`, `useradd`, `adduser`, `userdel`, `deluser`, `passwd`, `systemctl`, `sysadminctl`
- **Untrusted script execution**: `curl ... | bash`, `wget ... | sh`
- **Environment variable filtering**: Sensitive environment variables containing patterns like `PASS`, `SEC`, `CRED`, `TOKEN`, `KEY`, `AUTH`, `PWD`, `CERT`, `SIGN`, `SALT`, `BEARER`, `AMQP`, `CONNECT` are filtered out before command execution

## Allowed utilities (white list)

You can configure a white list of trusted utilities using the `guard.allow` parameter:

```yaml
guard:
  enable: true
  allow: ["ls", "pwd"]  # trusted utilities
```

When `guard.allow` is set, the guard agent will consider commands using only utilities from this list as safe, **provided they don't use dangerous patterns** (e.g., `ls | bash`, `pwd > /tmp/file`).

**Important notes:**
- Even allowed utilities become dangerous when combined with destructive patterns
- The white list is passed to the guard agent's system prompt to inform its decision-making
- If the white list is empty or not configured, all commands are evaluated based on the security criteria above
- The white list does not bypass the guard check; it only helps the LLM identify safe commands more accurately

See [Configuration > Guard](./configuration.md#guard-agent) for more details on the `guard.allow` parameter.

When the system is in read-only mode, **NO modification operations are allowed** — all such commands are automatically rejected.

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

go-magnetar provides directory-based access control through the `FileGuard` component. See [FileGuard Documentation](./security/file-guard.md) for complete details on configuration, access modes, priority rules, and the `Check` API.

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
