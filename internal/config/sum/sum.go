package sum

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
