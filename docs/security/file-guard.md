# FileGuard: Directory-Based Access Control

## Overview

FileGuard is go-magnetar's directory-based access control system for file operations. It lives in `internal/security/file.go` and replaces the previous `os.Root` sandboxing approach with a more flexible, rule-based system that supports per-directory access modes.

FileGuard provides fine-grained control over which directories the agent and its tools can read from or write to, enforcing a deny-by-default security model.

## How It Works

FileGuard evaluates file paths against a set of directory rules configured in `guard.directories`. Each rule specifies a directory path and an access mode:

- **`rw`** — Read and write access allowed
- **`ro`** — Read-only access (write operations are blocked)
- **`deny`** — No access allowed

> **Validation:** `NewFileGuard` validates every access mode at startup. Only `"rw"`, `"ro"`, and `"deny"` are accepted. Any other value causes a startup error wrapping `ErrInvalidAccess` (`internal/security/file.go`).

## Priority Rules

When multiple rules could match a path, **the longest (most specific) path takes precedence**:

```yaml
guard:
  directories:
    /tmp: rw              # Allow /tmp and subdirectories
    /tmp/secret: deny     # But deny /tmp/secret and its subdirectories
    /home: ro             # Read-only access to /home
```

In this example:
- `/tmp/file.txt` → allowed (matches `/tmp` with `rw`)
- `/tmp/secret/file.txt` → denied (matches `/tmp/secret` with `deny`, which is more specific)
- `/home/user/doc.txt` → allowed (matches `/home` with `ro`)

Rules are sorted by path length in descending order during construction, ensuring that more specific rules are checked first during path validation.

## Default Deny Behavior

If no rule matches a path, **access is denied by default**. This ensures a secure baseline where only explicitly allowed directories can be accessed.

## Configuration Example

```yaml
guard:
  enable: true
  directories:
    /home/user/projects: rw    # Full access to project directory
    /home/user/docs: ro        # Read-only access to documents
    /etc: deny                 # Block system configuration
    /tmp: rw                   # Allow temporary files
    /tmp/secret: deny          # But protect sensitive temp data
```

## Home Directory Support

Directory paths support the `~` symbol to represent the user's home directory:

```yaml
guard:
  directories:
    "~": "rw"                    # Home directory with read/write access
    "~/documents": "ro"          # Documents folder with read-only access
    "~/projects": "rw"           # Projects folder with read/write access
    "/tmp": "rw"                 # System temp directory
```

The `~` symbol is expanded to the user's home directory at startup. Both `~` (exact match) and `~/path` (subdirectory) forms are supported.

## Path Normalization

FileGuard automatically normalizes paths before checking rules using `filepath.Clean`:
- Removes trailing slashes: `/tmp/` → `/tmp`
- Resolves relative segments: `/tmp/./sub/../file.txt` → `/tmp/file.txt`
- Collapses multiple slashes: `/tmp//sub//file.txt` → `/tmp/sub/file.txt`

This prevents path traversal attacks and ensures consistent rule matching.

## Check Method

The core access check is performed by the `Check` method:

```go
func (fg *FileGuard) Check(path string, state *plugin.State, forWrite bool) error
```

The `forWrite` parameter controls whether the check is for read or write access. The following table describes all decision paths:

| `forWrite` | Dir Access | `state.ReadOnly` | Result |
|---|---|---|---|
| `false` | `ro` | any | allowed |
| `false` | `rw` | any | allowed |
| `true` | `ro` | any | `ErrForbidden` |
| `true` | `rw` | `false`/nil | allowed |
| `true` | `rw` | `true` | `ErrForbidden` |
| any | `deny` | any | `ErrForbidden` |
| any | no match | any | `ErrForbidden` |

When `forWrite` is `true` and `state.ReadOnly` is `true` (global read-only mode), the check returns `ErrForbidden` regardless of the directory rule. This ensures that the `/readonly` chat command blocks all write operations across the system.

## Public API

The `internal/security` package exports the following symbols for FileGuard:

| Symbol | Type | Description |
|---|---|---|
| `ErrForbidden` | `error` | Returned when access to a path is denied |
| `ErrInvalidAccess` | `error` | Returned when a directory rule has an unsupported access mode |
| `Dir` | `struct` | Represents a directory with its access mode (`Path string`, `Access string`) |
| `FileGuard` | `struct` | The main access control type; holds sorted directory rules |
| `NewFileGuard(cfg plugin.Config) (*FileGuard, error)` | constructor | Creates a FileGuard from the `guard.directories` config map; validates access modes and expands `~` paths |
| `(*FileGuard).Check(path string, state *plugin.State, forWrite bool) error` | method | Evaluates a path against directory rules; returns `ErrForbidden` if denied |

## Integration Example

Tools use FileGuard to validate file access before performing operations:

```go
// Initialize from config (typically done once at startup)
fg, err := security.NewFileGuard(cfg)
if err != nil {
    return fmt.Errorf("failed to create file guard: %w", err)
}

// Check read access
err = fg.Check(path, state, false)
if err != nil {
    // Access denied (ErrForbidden)
    return fmt.Errorf("read access denied: %w", err)
}

// Check write access
err = fg.Check(path, state, true)
if err != nil {
    // Write access denied (ErrForbidden)
    return fmt.Errorf("write access denied: %w", err)
}
```

## Migration from os.Root

The FileGuard system replaces the previous `os.Root` sandboxing approach. While `os.Root` provided a single root directory for all file operations, FileGuard offers:

- **Granular control**: Different access modes for different directories
- **Flexible rules**: Allow, deny, or read-only access per directory
- **Priority-based matching**: More specific paths override general rules
- **Explicit defaults**: Deny-by-default ensures secure baseline

The `Root` field in `plugin.State` is now of type `FileGuard` (previously `*os.Root`). All file access control should use FileGuard's `Check` method.
