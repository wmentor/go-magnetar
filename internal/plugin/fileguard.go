package plugin

import (
	"io/fs"
	"os"
)

// FileGuard provides sandboxed filesystem access.
// It mirrors the os.Root API, allowing implementations to add
// access control or other security checks internally.
type FileGuard interface {
	// Name returns the root directory path.
	Name() string

	// Open opens a file for reading, relative to the root directory.
	Open(name string) (*os.File, error)

	// ReadFile reads the entire contents of a file.
	ReadFile(name string) ([]byte, error)

	// WriteFile writes data to a file, creating it if necessary.
	WriteFile(name string, data []byte, perm fs.FileMode) error

	// MkdirAll creates a directory tree.
	MkdirAll(path string, perm fs.FileMode) error

	// Close releases any resources held by the FileGuard.
	Close() error
}
