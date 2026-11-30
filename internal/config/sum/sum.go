package sum

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Load loads checksums from a file in the given config directory.
// If the file does not exist, it returns an empty database.
func Load(configDir string) (*DB, error) {
	db := New()
	sumDBPath := filepath.Join(configDir, "sum.db")

	data, err := os.ReadFile(sumDBPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return db, nil
		}
		return nil, fmt.Errorf("failed to read sum.db: %w", err)
	}

	var checksums map[string]string
	if err := json.Unmarshal(data, &checksums); err != nil {
		return nil, fmt.Errorf("failed to parse sum.db: %w", err)
	}

	db.checksums = checksums
	return db, nil
}

// Save writes the checksum database to a file in the given config directory.
func (db *DB) Save(configDir string) error {
	sumDBPath := filepath.Join(configDir, "sum.db")

	data, err := json.MarshalIndent(db.checksums, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal checksums: %w", err)
	}

	if err := os.WriteFile(sumDBPath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write sum.db: %w", err)
	}

	return nil
}

// SetChecksum stores a checksum for the given relative path.
func (db *DB) SetChecksum(relPath string, checksum string) {
	db.checksums[relPath] = checksum
}

// GetChecksum returns the stored checksum for the given relative path and a boolean indicating if found.
func (db *DB) GetChecksum(relPath string) (string, bool) {
	checksum, ok := db.checksums[relPath]
	return checksum, ok
}

// HasChecksum returns true if the relative path has a stored checksum.
func (db *DB) HasChecksum(relPath string) bool {
	_, ok := db.checksums[relPath]
	return ok
}

// RemoveChecksum removes the checksum for the given relative path.
func (db *DB) RemoveChecksum(relPath string) {
	delete(db.checksums, relPath)
}

// ComputeFileChecksum calculates SHA512 checksum of the file at the given path.
func (db *DB) ComputeFileChecksum(filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to read file: %w", err)
	}

	return computeChecksum(data), nil
}

// ComputeFileChecksumFromBytes calculates SHA512 checksum of the given bytes.
func ComputeFileChecksumFromBytes(data []byte) (string, error) {
	return computeChecksum(data), nil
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
func DeliverFile(configDir, templatePath, targetPath string, content []byte) error {
	// Normalize templatePath to relative path (remove "templates/" prefix if present)
	relPath := strings.TrimPrefix(templatePath, "templates/")

	// Compute expected checksum from content
	expectedChecksum, err := ComputeFileChecksumFromBytes(content)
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
		db, err := Load(configDir)
		if err != nil {
			return fmt.Errorf("failed to load checksum DB: %w", err)
		}

		// Add checksum to DB
		db.SetChecksum(relPath, expectedChecksum)

		// Save to configDir (non-blocking on error)
		_ = db.Save(configDir)

		return nil
	}

	// File exists: check checksum
	db, err := Load(configDir)
	if err != nil {
		return fmt.Errorf("failed to load checksum DB: %w", err)
	}

	// Check if checksum exists in DB
	storedChecksum, ok := db.GetChecksum(relPath)
	if !ok {
		return fmt.Errorf("file exists but no checksum in DB: %w", ErrChecksumNotFound)
	}

	// Compute actual checksum of existing file
	actualChecksum, err := db.ComputeFileChecksum(targetPath)
	if err != nil {
		return fmt.Errorf("failed to compute actual checksum: %w", err)
	}

	// Compare checksums
	if storedChecksum != actualChecksum {
		return fmt.Errorf("checksum mismatch for %s: expected %s, got %s: %w", relPath, storedChecksum, actualChecksum, ErrChecksumMismatch)
	}

	// Check if content checksum matches
	if actualChecksum != expectedChecksum {
		return fmt.Errorf("content checksum mismatch for %s: expected %s, got %s: %w", relPath, expectedChecksum, actualChecksum, ErrChecksumMismatch)
	}

	// Checksums match: do nothing
	return nil
}
