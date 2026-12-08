package template

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wmentor/go-magnetar/internal/config/sum"
	"github.com/wmentor/go-magnetar/internal/printer"
)

//go:embed templates/*
var templatesFS embed.FS

// EnsureConfigDir checks if ~/.go-magnetar/ exists and creates it with templates if needed.
func EnsureConfigDir(configDir string, p printer.Printer) error {
	// Check if config directory exists
	if _, err := os.Stat(configDir); err == nil {
		// Directory exists, sync templates
		if err := SyncTemplates(configDir, p); err != nil {
			return err
		}
		// Ensure store directory exists
		storeDir := filepath.Join(configDir, "store")
		if err := os.MkdirAll(storeDir, 0o755); err != nil {
			return err
		}
		// Ensure mcp directory exists
		mcpDir := filepath.Join(configDir, "mcp")
		if err := os.MkdirAll(mcpDir, 0o755); err != nil {
			return fmt.Errorf("failed to create mcp directory: %w", err)
		}
		return nil
	}

	// Directory doesn't exist, create it
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}

	// Copy all templates (excluding hidden files/directories)
	if err := copyDir(configDir, "templates", p); err != nil {
		return err
	}

	// Ensure store directory exists
	storeDir := filepath.Join(configDir, "store")
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return err
	}

	// Ensure mcp directory exists
	mcpDir := filepath.Join(configDir, "mcp")
	if err := os.MkdirAll(mcpDir, 0o755); err != nil {
		return fmt.Errorf("failed to create mcp directory: %w", err)
	}

	return nil
}

// SyncTemplates copies new template files from embed.FS to config directory.
func SyncTemplates(configDir string, p printer.Printer) error {
	// Copy all templates (excluding hidden files/directories)
	return copyDir(configDir, "templates", p)
}

// copyDir recursively copies files from embed.FS to local filesystem.
func copyDir(baseDir string, embedPrefix string, p printer.Printer) error {
	return fs.WalkDir(templatesFS, embedPrefix, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// Skip hidden files and directories (starting with .)
		if isHidden(path) {
			return nil
		}

		// Skip directories
		if d.IsDir() {
			return nil
		}

		// Calculate relative path from embedPrefix
		relativePath := strings.TrimPrefix(path, embedPrefix+"/")

		// Deliver file with checksum management
		if err := DeliverFile(baseDir, path, filepath.Join(baseDir, relativePath), nil, p); err != nil {
			// If checksum error, log and continue (preserve user files)
			if errors.Is(err, sum.ErrChecksumNotFound) || errors.Is(err, sum.ErrChecksumMismatch) {
				return nil
			}
			return err
		}

		return nil
	})
}

// isHidden checks if a path contains hidden components (starting with .)
func isHidden(path string) bool {
	// Skip if path contains /.
	if strings.Contains(path, "/.") {
		return true
	}
	// Skip if path starts with .
	if strings.HasPrefix(path, ".") {
		return true
	}
	return false
}

// DeliverFile delivers a file to the target path with checksum verification.
//
// Rules:
//   - If file doesn't exist: write file and add checksum to DB
//   - If file exists:
//   - If checksum matches: do nothing
//   - If checksum differs: return ErrChecksumMismatch
//   - If checksum missing in DB: return ErrChecksumNotFound
//   - After successful delivery, call db.Save(configDir)
//   - Save errors are logged and ignored (non-blocking)
func DeliverFile(configDir, templatePath, targetPath string, content []byte, p printer.Printer) error {
	// Normalize templatePath to relative path (remove "templates/" prefix if present)
	relPath := strings.TrimPrefix(templatePath, "templates/")

	// Read content if not provided
	if content == nil {
		data, err := templatesFS.ReadFile(templatePath)
		if err != nil {
			return fmt.Errorf("failed to read template file: %w", err)
		}
		content = data
	}

	// Compute expected checksum from content
	expectedChecksum, err := sum.ComputeFileChecksumFromBytes(content)
	if err != nil {
		return fmt.Errorf("failed to compute checksum: %w", err)
	}

	// Check if file exists
	_, err = os.Stat(targetPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to stat target file: %w", err)
	}
	fileExists := err == nil

	if !fileExists {
		// File doesn't exist: write it
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return fmt.Errorf("failed to create directory: %w", err)
		}

		if err := os.WriteFile(targetPath, content, 0o644); err != nil {
			return fmt.Errorf("failed to write file: %w", err)
		}

		// Load existing DB to preserve checksums from other files
		db, err := sum.Load(configDir)
		if err != nil {
			return fmt.Errorf("failed to load checksum DB: %w", err)
		}

		// Add checksum to DB
		db.SetChecksum(relPath, expectedChecksum)

		// Save to configDir (non-blocking on error)
		if err := db.Save(configDir); err != nil {
			p.Error("Failed to save checksum DB", "err", err)
		}

		return nil
	}

	// File exists: check checksum
	db, err := sum.Load(configDir)
	if err != nil {
		return fmt.Errorf("failed to load checksum DB: %w", err)
	}

	// Check if checksum exists in DB
	storedChecksum, ok := db.GetChecksum(relPath)
	if !ok {
		return fmt.Errorf("file exists but no checksum in DB: %w", sum.ErrChecksumNotFound)
	}

	// Compute actual checksum of existing file
	actualChecksum, err := db.ComputeFileChecksum(targetPath)
	if err != nil {
		return fmt.Errorf("failed to compute actual checksum: %w", err)
	}

	// Compare checksums
	if storedChecksum != actualChecksum {
		return fmt.Errorf("checksum mismatch for %s: expected %s, got %s: %w", relPath, storedChecksum, actualChecksum, sum.ErrChecksumMismatch)
	}

	// Check if content checksum matches
	if actualChecksum != expectedChecksum {
		if err := os.WriteFile(targetPath, content, 0o644); err != nil {
			return fmt.Errorf("failed to write file: %w", err)
		}
		// Add checksum to DB
		db.SetChecksum(relPath, expectedChecksum)

		// Save to configDir (non-blocking on error)
		if err := db.Save(configDir); err != nil {
			p.Error("Failed to save checksum DB", "err", err)
		}
	}

	return nil
}
