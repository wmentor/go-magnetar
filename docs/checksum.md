# Checksum Management System

The `internal/config/sum` package manages a checksum database for configuration files to protect against accidental overwrites of user modifications.

## Overview

The checksum system tracks the integrity of configuration files by storing SHA512 checksums in a JSON database (`sum.db`). This prevents template updates from overwriting user-customized configuration files.

### Key Concepts

- **sum.db** — JSON file stored in the config directory (`{configDir}/sum.db`) containing checksums of configuration files
- **Relative paths** — Keys in the database are relative paths to files (without the `templates/` prefix)
- **SHA512** — Cryptographic hash algorithm used for checksums (stored as 128-character hex strings)

## Checksum Database

The checksum database is a JSON file with the following structure:

```json
{
  "config.yml": "cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e",
  "plugins/github.yml": "a3f5e8d9c0b1a2e3f4d5c6b7a8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8"
}
```

## Delivery Rules

When delivering a file from a template to its target location, the system follows these rules:

1. **File doesn't exist** → Write the file and add checksum to database
2. **File exists and checksum matches** → Skip delivery (no changes)
3. **File exists but checksum doesn't match** → Return error (don't overwrite user changes)
4. **File exists but no checksum in database** → Return error (unknown file)

## API Reference

### `New() *DB`

Creates a new checksum database instance with empty checksums.

```go
db := sum.New()
```

### `Load(configDir string) (*DB, error)`

Loads the checksum database from `{configDir}/sum.db`. If the file doesn't exist, returns an empty DB.

**Parameters:**
- `configDir` (string) — Path to the configuration directory

**Returns:**
- `*DB` — Checksum database instance
- `error` — Error if loading fails (e.g., invalid JSON)

**Example:**
```go
db, err := sum.Load("/home/user/.go-magnetar")
if err != nil {
    log.Fatal(err)
}
```

### `Save(configDir string) error`

Saves the checksum database to `{configDir}/sum.db`.

**Parameters:**
- `configDir` (string) — Path to the configuration directory

**Returns:**
- `error` — Error if saving fails

### `GetChecksum(filePath string) (string, bool)`

Retrieves the checksum for a file path.

**Parameters:**
- `filePath` (string) — Relative path to the file (e.g., `"config.yml"`)

**Returns:**
- `string` — Checksum (empty if not found)
- `bool` — Whether the checksum exists

### `SetChecksum(filePath string, checksum string)`

Sets the checksum for a file path.

**Parameters:**
- `filePath` (string) — Relative path to the file
- `checksum` (string) — SHA512 checksum as hex string

### `RemoveChecksum(filePath string)`

Removes the checksum for a file path.

**Parameters:**
- `filePath` (string) — Relative path to the file

### `HasChecksum(filePath string) bool`

Checks if a checksum exists for a file path.

**Parameters:**
- `filePath` (string) — Relative path to the file

**Returns:**
- `bool` — Whether checksum exists

### `ComputeFileChecksum(filePath string) (string, error)`

Computes the SHA512 checksum for a file on disk.

**Parameters:**
- `filePath` (string) — Absolute path to the file

**Returns:**
- `string` — Hex-encoded SHA512 checksum
- `error` — Error if reading fails

### `ComputeFileChecksumFromBytes(content []byte) (string, error)`

Computes the SHA512 checksum for byte content.

**Parameters:**
- `content` ([]byte) — File content

**Returns:**
- `string` — Hex-encoded SHA512 checksum
- `error` — Always nil (checksum computation doesn't fail)

### `DeliverFile(configDir string, templatePath string, targetPath string, content []byte) error`

Delivers a file from template to target location with checksum management.

**Parameters:**
- `configDir` (string) — Path to the configuration directory
- `templatePath` (string) — Path inside templates (e.g., `"templates/config.yml"`)
- `targetPath` (string) — Absolute path on disk (e.g., `"/home/user/.go-magnetar/config.yml"`)
- `content` ([]byte) — File content from template

**Returns:**
- `error` — Error if delivery fails (see delivery rules above)

**Delivery Logic:**
1. Extracts relative path from `templatePath` (removes `templates/` prefix)
2. Checks if target file exists
3. Loads existing checksum database
4. Computes checksum of new content
5. Applies delivery rules:
   - File doesn't exist → Write file and add checksum
   - File exists + checksum matches → Skip
   - File exists + checksum mismatch → Error
   - File exists + no checksum in DB → Error
6. Saves checksum database (non-blocking on error)

## Integration with Template System

The checksum system is integrated into `internal/template/template.go` to protect user configuration files:

```go
func deliverFileWithChecksum(baseDir string, embedPath string, localName string) error {
    data, err := templatesFS.ReadFile(embedPath)
    if err != nil {
        return err
    }

    localPath := filepath.Join(baseDir, localName)

    // Deliver file with checksum management
    return sum.DeliverFile(baseDir, embedPath, localPath, data)
}
```

## Usage Example

```go
package main

import (
    "fmt"
    "log"

    "github.com/wmentor/go-magnetar/internal/config/sum"
)

func main() {
    configDir := "/home/user/.go-magnetar"
    
    // Load checksum database
    db, err := sum.Load(configDir)
    if err != nil {
        log.Fatal(err)
    }

    // Deliver a configuration file
    templatePath := "templates/config.yml"
    targetPath := "/home/user/.go-magnetar/config.yml"
    content := []byte("server:\n  port: 8080\n")

    err = db.DeliverFile(configDir, templatePath, targetPath, content)
    if err != nil {
        // Handle delivery error (e.g., user modified file)
        fmt.Printf("Warning: could not deliver config.yml: %v\n", err)
        return
    }

    // Save checksum database
    if err := db.Save(configDir); err != nil {
        log.Printf("Warning: failed to save checksum DB: %v\n", err)
    }
}
```

## Error Cases

The `DeliverFile` function returns errors in the following scenarios:

1. **File exists but has no checksum in DB**
   - Error message: `file exists but has no checksum in DB: <path>`
   - Reason: Unknown file that might contain user changes

2. **Checksum mismatch**
   - Error message: `checksum mismatch for <path>: DB has <old>, new content has <new>`
   - Reason: User has modified the file since last delivery

3. **Directory creation failed**
   - Error message: `failed to create directory for <path>: <underlying error>`
   - Reason: Insufficient permissions or invalid path

4. **File write failed**
   - Error message: `failed to write file <path>: <underlying error>`
   - Reason: Disk full, permission denied, etc.

5. **Database load/save failed**
   - Error message: `failed to load checksum DB: <underlying error>` or `failed to save checksum DB: <underlying error>`
   - Reason: Invalid JSON, permission denied, etc.

## Security Considerations

- Checksums are stored in plain JSON (not encrypted)
- SHA512 provides collision resistance but not cryptographic security
- The system is designed to prevent accidental overwrites, not malicious attacks
- File permissions are set to `0644` (readable by all, writable by owner)

## Performance Notes

- Checksum computation uses Go's `crypto/sha512` package (hardware-accelerated on modern CPUs)
- Database is loaded into memory on each delivery operation
- Save operations are non-blocking on error (warnings logged to stderr)
