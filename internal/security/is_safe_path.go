package security

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// IsSafePath checks if the file path is safe to read/edit.
// It blocks dangerous system file patterns (e.g., /etc/passwd, .ssh/).
// Root boundary enforcement is delegated to FileGuard.Check — this function
// does not reject paths that fall outside state.Root.
func IsSafePath(state *plugin.State, filename string) bool {
	if state == nil {
		return false
	}

	// Expand ~ to home directory
	filename = common.ExpandHome(filename)

	var absPath string
	var err error

	if state.Root != nil {
		// Resolve relative to root for dangerous pattern matching
		rootName := state.Root.Name()
		if filepath.IsAbs(filename) {
			absPath, err = filepath.Abs(filename)
		} else {
			absPath = filepath.Join(rootName, filename)
		}
	} else {
		// Fallback to current directory
		absPath, err = filepath.Abs(filename)
	}

	if err != nil {
		return false
	}

	if state.Root == nil {
		return true
	}

	// Block dangerous file patterns
	dangerousPatterns := []string{
		"/etc/passwd",
		"/etc/shadow",
		"/etc/hosts",
		"/etc/ssh/",
		"/.git/",
		".ssh/",
	}

	// Append separator so directory patterns (e.g., "/etc/ssh/") match
	// paths that were cleaned of trailing slashes by filepath.Clean.
	checkPath := absPath + string(filepath.Separator)

	for _, pattern := range dangerousPatterns {
		if strings.Contains(checkPath, pattern) {
			return false
		}
	}

	return true
}

// NormalizePath normalizes a file path for use with the sandboxed file guard.
// If state.Root is nil, returns the original filename.
// If filename is absolute, converts it to a relative path from state.Root.Name().
// If filename is relative, returns it as-is.
// Expands ~ to the user's home directory before processing.
func NormalizePath(state *plugin.State, filename string) (string, error) {
	// Expand ~ to home directory
	filename = common.ExpandHome(filename)

	if state == nil || state.Root == nil {
		return filename, nil
	}

	if filepath.IsAbs(filename) {
		rootName := state.Root.Name()
		relPath, err := filepath.Rel(rootName, filename)
		if err != nil {
			return "", fmt.Errorf("failed to normalize path %q: %w", filename, err)
		}
		return relPath, nil
	}

	return filename, nil
}
