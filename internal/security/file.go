package security

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// Compile-time check: FileGuard implements the sandboxed filesystem interface.
var _ plugin.FileGuard = (*FileGuard)(nil)

// ErrForbidden is returned when access to a path is denied.
var ErrForbidden = errors.New("access forbidden")

// ErrInvalidAccess is returned when a directory rule has an unsupported access mode.
var ErrInvalidAccess = errors.New("invalid access mode")

// Dir represents a directory with its access mode.
type Dir struct {
	Path   string
	Access string // "rw", "ro", or "deny"
}

// FileGuard checks file access based on directory rules.
// Access control is purely rule-based: every operation is validated against
// the configured directory rules (deny by default) before it runs. To confine
// a guard to a single directory, create it with that directory as the only
// "rw" rule — no other location matches any rule and is denied.
type FileGuard struct {
	workDir string
	dirs    []Dir
	state   *plugin.State // plugin state for read-only mode enforcement
}

// NewFileGuard creates a new FileGuard from config.
// Directories are sorted by path length in descending order (longer paths first = higher priority).
// Directory paths support the ~ symbol to represent the user's home directory.
// If guard.enable is false, returns a permissive FileGuard (all access allowed).
func NewFileGuard(workDir string, cfg plugin.Config) (*FileGuard, error) {
	// If guard is disabled, return permissive FileGuard (all access allowed)
	if !cfg.Bool("guard.enable") {
		return &FileGuard{
			workDir: workDir,
			dirs:    []Dir{{Path: "/", Access: "rw"}}, // allow everything
		}, nil
	}

	dirMap := cfg.Map("guard.directories")

	// Get user home directory once for ~ expansion
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("guard: failed to get user home directory: %w", err)
	}

	dirs := make([]Dir, 0, len(dirMap))
	for path, access := range dirMap {
		// Validate access mode
		if access != "rw" && access != "ro" && access != "deny" {
			return nil, fmt.Errorf("guard: directory %q: access mode %q: %w", path, access, ErrInvalidAccess)
		}

		// Resolve "." to the current working directory
		dirPath := path
		if dirPath == "." {
			dirPath = workDir
		}

		// Replace ~ with home directory
		expandedPath := expandHomePath(dirPath, homeDir)

		dirs = append(dirs, Dir{
			Path:   expandedPath,
			Access: access,
		})
	}

	// If no directories configured, use defaults
	if len(dirs) == 0 {
		dirs = []Dir{
			{Path: "/tmp", Access: "rw"},
			{Path: workDir, Access: "rw"},
		}
	}

	// Sort by path length in descending order (longer paths first = higher priority)
	sort.Slice(dirs, func(i, j int) bool {
		return len(dirs[i].Path) > len(dirs[j].Path)
	})

	return &FileGuard{
		workDir: workDir,
		dirs:    dirs,
	}, nil
}

// expandHomePath replaces ~ with the user's home directory.
// Supports both exact match (~) and prefix (~/path) forms.
func expandHomePath(path, homeDir string) string {
	if path == "~" {
		return homeDir
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(homeDir, path[2:])
	}
	return path
}

// SetState sets the plugin state for read-only mode enforcement.
// Must be called after State is fully initialized.
func (fg *FileGuard) SetState(state *plugin.State) {
	fg.state = state
}

// Check verifies if the given path is allowed based on directory rules.
// Returns ErrForbidden if access is denied or no rule matches.
// The forWrite parameter indicates whether the access is for writing operations.
func (fg *FileGuard) Check(path string, state *plugin.State, forWrite bool) error {
	// Clean the path
	cleanPath := filepath.Clean(path)

	// Check against each directory rule in priority order
	for _, dir := range fg.dirs {
		// Check if path is under this directory (must match exactly or be a proper subdirectory)
		// Special case: if dir.Path is "/", it matches everything
		if dir.Path == "/" || cleanPath == dir.Path || strings.HasPrefix(cleanPath, dir.Path+string(filepath.Separator)) {
			if dir.Access == "deny" {
				return ErrForbidden
			}
			// For write operations, check if directory is read-only
			if forWrite && dir.Access == "ro" {
				return ErrForbidden
			}
			// For write operations, check global read-only mode
			if forWrite && state != nil && state.ReadOnly {
				return ErrForbidden
			}
			return nil
		}
	}

	// If no rule matches, deny by default
	return ErrForbidden
}

// Name returns the root directory path.
func (fg *FileGuard) Name() string {
	return fg.workDir
}

// resolvePath converts a relative path to absolute, relative to workDir.
func (fg *FileGuard) resolvePath(name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(fg.workDir, name)
}

// Open opens a file for reading.
// Access is checked against directory rules before opening.
func (fg *FileGuard) Open(name string) (*os.File, error) {
	absPath := fg.resolvePath(name)
	if err := fg.Check(absPath, fg.state, false); err != nil {
		return nil, err
	}
	return os.Open(absPath)
}

// ReadFile reads the entire contents of a file.
// Access is checked against directory rules before reading.
func (fg *FileGuard) ReadFile(name string) ([]byte, error) {
	absPath := fg.resolvePath(name)
	if err := fg.Check(absPath, fg.state, false); err != nil {
		return nil, err
	}
	return os.ReadFile(absPath)
}

// WriteFile writes data to a file, creating it if necessary.
// Access is checked against directory rules before writing.
func (fg *FileGuard) WriteFile(name string, data []byte, perm fs.FileMode) error {
	absPath := fg.resolvePath(name)
	if err := fg.Check(absPath, fg.state, true); err != nil {
		return err
	}
	return os.WriteFile(absPath, data, perm)
}

// MkdirAll creates a directory tree.
// Access is checked against directory rules before creating.
func (fg *FileGuard) MkdirAll(path string, perm fs.FileMode) error {
	absPath := fg.resolvePath(path)
	if err := fg.Check(absPath, fg.state, true); err != nil {
		return err
	}
	return os.MkdirAll(absPath, perm)
}

// Close releases resources held by the guard. FileGuard holds no persistent
// handles, so it is a no-op kept for plugin.FileGuard interface compatibility.
func (fg *FileGuard) Close() error {
	return nil
}
