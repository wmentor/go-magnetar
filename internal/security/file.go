package security

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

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
type FileGuard struct {
	dirs []Dir
}

// NewFileGuard creates a new FileGuard from config.
// Directories are sorted by path length in descending order (longer paths first = higher priority).
// Directory paths support the ~ symbol to represent the user's home directory.
func NewFileGuard(cfg plugin.Config) (*FileGuard, error) {
	dirMap := cfg.Map("guard.directories")

	// Get user home directory once for ~ expansion
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get user home directory: %w", err)
	}

	dirs := make([]Dir, 0, len(dirMap))
	for path, access := range dirMap {
		// Validate access mode
		if access != "rw" && access != "ro" && access != "deny" {
			return nil, fmt.Errorf("guard: directory %q: access mode %q: %w", path, access, ErrInvalidAccess)
		}

		// Replace ~ with home directory
		expandedPath := expandHomePath(path, homeDir)

		dirs = append(dirs, Dir{
			Path:   expandedPath,
			Access: access,
		})
	}

	// Sort by path length in descending order (longer paths first = higher priority)
	sort.Slice(dirs, func(i, j int) bool {
		return len(dirs[i].Path) > len(dirs[j].Path)
	})

	return &FileGuard{dirs: dirs}, nil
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

// Check verifies if the given path is allowed based on directory rules.
// Returns ErrForbidden if access is denied or no rule matches.
// The forWrite parameter indicates whether the access is for writing operations.
func (fg *FileGuard) Check(path string, state *plugin.State, forWrite bool) error {
	// Clean the path
	cleanPath := filepath.Clean(path)

	// Check against each directory rule in priority order
	for _, dir := range fg.dirs {
		// Check if path is under this directory (must match exactly or be a proper subdirectory)
		if cleanPath == dir.Path || strings.HasPrefix(cleanPath, dir.Path+string(filepath.Separator)) {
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
