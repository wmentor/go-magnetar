# ExecGuard: Pattern-Based Command Security

## Overview

ExecGuard is go-magnetar's pattern-based command security system for shell command execution. It lives in `internal/security/exec.go` and provides fine-grained control over which commands the agent can execute, using pattern matching and access modes.

Unlike the previous LLM-based guard agent, ExecGuard uses deterministic pattern matching rules that are fast, predictable, and don't require additional LLM calls.

## How It Works

ExecGuard evaluates shell commands against a set of pattern rules configured in `guard.exec`. Each rule specifies a command pattern and an access mode:

- **`ro`** — Read-only command, allowed in any mode
- **`rw`** — Read-write command, allowed only in normal mode (not in ReadOnly)
- **`ask`** — Command requires user confirmation via callback
- **`deny`** — Command always forbidden

### Pattern Matching

Patterns use `filepath.Match` syntax with support for the `*` wildcard:

- **Exact match**: `ls` matches only the command `ls`
- **Wildcard match**: `ls *` matches `ls -la`, `ls -R`, etc.
- **Global wildcard**: `*` matches any command

### Specificity Rules

When multiple patterns could match a command, ExecGuard applies these rules:

1. **Longer patterns take precedence** — More specific patterns win over shorter ones
2. **Non-wildcard patterns win at same length** — Exact matches beat wildcard patterns

Example:
```yaml
guard:
  exec:
    "*": "deny"           # Deny everything by default
    "ls *": "rw"          # But allow ls with any arguments
    "ls -la": "deny"      # Except ls -la specifically
```

In this configuration:
- `ls -la` → denied (matches `ls -la` exactly, which is more specific than `ls *`)
- `ls -R` → allowed (matches `ls *`)
- `rm file.txt` → denied (matches `*`)

### Allowlist Mode

When any rule is present in `guard.exec`, ExecGuard operates in **allowlist mode**: commands that don't match any rule are **forbidden by default**.

This ensures a secure baseline where only explicitly allowed commands can execute.

### Compound Command Handling

ExecGuard parses compound commands using `mvdan.cc/sh/v3` and checks each sub-command individually:

- **Pipelines**: `ls | grep test` — both `ls` and `grep` must be allowed
- **Logical operators**: `cmd1 && cmd2`, `cmd1 || cmd2` — both commands checked
- **Control structures**: `if`, `while`, `for`, `case` — all branches checked
- **Subshells and blocks**: `(cmd)`, `{ cmd; }` — inner commands checked
- **Command substitution**: `echo $(ls)` — inner command `ls` checked

If any sub-command is forbidden, the entire compound command is rejected.

## Configuration

Configure ExecGuard in your `guard.exec` map:

```yaml
guard:
  exec:
    "ls *": "rw"              # Allow ls with any arguments
    "cat *": "rw"             # Allow cat with any arguments
    "grep *": "rw"            # Allow grep with any arguments
    "echo *": "rw"            # Allow echo with any arguments
    "pwd": "rw"               # Allow pwd (exact match)
    "rm *": "deny"            # Deny rm with any arguments
    "sudo *": "deny"          # Deny sudo
    "git push": "ask"         # Require confirmation for git push
    "git commit": "ask"       # Require confirmation for git commit
    "docker *": "ro"          # Allow docker only in read-only mode
```

### Access Modes

| Mode | Description | Use Case |
|------|-------------|----------|
| `ro` | Read-only command, allowed in any mode | Safe read-only commands that can run in both normal and read-only modes |
| `rw` | Read-write command, allowed only in normal mode (not in ReadOnly) | Commands that modify state and should be blocked when `/readonly` is active |
| `ask` | Requires user confirmation | Potentially dangerous commands that need explicit approval |
| `deny` | Always forbidden | Dangerous commands that should never execute |

### Read-Only Mode Integration

The `rw` access mode integrates with the global read-only mode (`/readonly` command):

- When read-only mode is **disabled**: `rw` commands are allowed
- When read-only mode is **enabled**: `rw` commands are forbidden

The `ro` access mode is always allowed regardless of the mode:

- When read-only mode is **disabled**: `ro` commands are allowed
- When read-only mode is **enabled**: `ro` commands are allowed

This is useful for commands that modify state and should be blocked in read-only mode:

```yaml
guard:
  exec:
    "ls *": "ro"              # Safe read-only command, allowed in any mode
    "cat *": "ro"             # Safe read-only command, allowed in any mode
    "rm *": "rw"              # Modifies filesystem, blocked in read-only mode
    "mv *": "rw"              # Modifies filesystem, blocked in read-only mode
```

### Ask Mode Callback

The `ask` mode requires a callback function to prompt the user for confirmation. The callback receives the command string and a reason, and returns `true` to allow or `false` to deny:

```go
guard.SetAskFunc(func(command, reason string) bool {
    // Prompt user for confirmation
    fmt.Printf("Allow command %q? [y/N]: ", command)
    var response string
    fmt.Scanln(&response)
    return response == "y" || response == "Y"
})
```

If no callback is set, `ask` mode commands are treated as forbidden.

## Examples

### Basic Allowlist

Allow only safe inspection commands:

```yaml
guard:
  exec:
    "ls *": "rw"
    "cat *": "rw"
    "grep *": "rw"
    "pwd": "rw"
    "echo *": "rw"
```

All other commands are forbidden.

### Deny Dangerous Commands

Block specific dangerous commands while allowing everything else:

```yaml
guard:
  exec:
    "rm -rf /": "deny"
    "rm -rf /*": "deny"
    "sudo *": "deny"
    "mkfs *": "deny"
    "dd *": "deny"
    "*": "rw"  # Allow everything else
```

### Require Confirmation for Git Operations

Allow git read operations but require confirmation for writes:

```yaml
guard:
  exec:
    "git status": "rw"
    "git log *": "rw"
    "git diff *": "rw"
    "git show *": "rw"
    "git commit": "ask"
    "git push": "ask"
    "git reset *": "ask"
    "git *": "rw"  # Allow other git commands
```

### Read-Only Mode Commands

Mark read-only commands that are safe in any mode, and read-write commands that are blocked in read-only mode:

```yaml
guard:
  exec:
    "ls *": "ro"
    "cat *": "ro"
    "grep *": "ro"
    "pwd": "ro"
    "echo *": "ro"
    "docker ps": "ro"
    "docker logs *": "ro"
    "kubectl get *": "ro"
    "rm *": "rw"
    "mv *": "rw"
    "*": "rw"
```

### Complex Pipeline Control

Control individual commands in pipelines:

```yaml
guard:
  exec:
    "ls *": "rw"
    "grep *": "rw"
    "wc *": "rw"
    "awk *": "rw"
    "sed *": "rw"
    "rm *": "deny"
    "sudo *": "deny"
```

This allows pipelines like `ls -la | grep test | wc -l` but blocks any pipeline containing `rm` or `sudo`.

## Pattern Matching Details

### Wildcard Behavior

The `*` wildcard matches any sequence of characters:

- `ls *` matches `ls -la`, `ls -R /tmp`, `ls`
- `git *` matches `git status`, `git commit -m "msg"`
- `*` matches any command

### Exact vs Wildcard Matching

At the same pattern length, exact matches take precedence:

```yaml
guard:
  exec:
    "ls": "rw"      # Exact match
    "l*": "deny"    # Wildcard match
```

- `ls` → allowed (exact match wins)
- `lsof` → denied (matches `l*`)

### Length-Based Precedence

Longer patterns always win, regardless of wildcards:

```yaml
guard:
  exec:
    "*": "deny"
    "ls -la": "rw"
```

- `ls -la` → allowed (longer pattern wins)
- `ls -R` → denied (matches `*`)

## Comparison with FileGuard

| Feature | ExecGuard | FileGuard |
|---------|-----------|-----------|
| **Purpose** | Command execution security | File access control |
| **Configuration** | `guard.exec` | `guard.directories` |
| **Matching** | Pattern-based (`filepath.Match`) | Path-based (longest prefix) |
| **Access modes** | `rw`, `ro`, `ask`, `deny` | `rw`, `ro`, `deny` |
| **Default behavior** | Deny if any rule present | Deny if no rule matches |
| **Compound handling** | Parses shell syntax | N/A (single paths) |
| **Location** | `internal/security/exec.go` | `internal/security/file.go` |

Both systems work together to provide comprehensive security:
- **FileGuard** controls which files can be accessed
- **ExecGuard** controls which commands can be executed

## Public API

The `internal/security` package exports the following symbols for ExecGuard:

| Symbol | Type | Description |
|--------|------|-------------|
| `ExecGuard` | `struct` | The main command security type; holds sorted pattern rules |
| `NewExecGuard(cfg plugin.Config) *ExecGuard` | constructor | Creates an ExecGuard from the `guard.exec` config map |
| `(*ExecGuard).Check(command string, isReadonly bool) error` | method | Evaluates a command against pattern rules; returns `ErrForbidden` if denied |
| `(*ExecGuard).SetAskFunc(fn func(command, reason string) bool)` | method | Sets the callback for `ask` mode |

## Integration Example

The exec tool uses ExecGuard to validate commands before execution:

```go
// Initialize from config (typically done once at startup)
guard := security.NewExecGuard(cfg)
guard.SetAskFunc(func(command, reason string) bool {
    // Prompt user for confirmation
    return promptUser(command)
})

// Check command before execution
err := guard.Check(command, state.ReadOnly)
if err != nil {
    if errors.Is(err, security.ErrForbidden) {
        return fmt.Errorf("command forbidden by security policy")
    }
    return fmt.Errorf("command check failed: %w", err)
}

// Execute command
return executeCommand(command)
```

## Migration from Guard Agent

ExecGuard replaces the previous LLM-based guard agent with several improvements:

- **Deterministic**: Pattern matching is predictable and consistent
- **Fast**: No LLM calls required for command validation
- **Configurable**: Fine-grained control via pattern rules
- **Transparent**: Rules are explicit in configuration, not hidden in LLM prompts
- **Compound-aware**: Parses shell syntax to check all sub-commands

The old `guard.enable`, `guard.ask`, and `guard.allow` parameters are no longer used. All command security is now controlled via `guard.exec`.
