package security

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// IsSafePath checks if the file path is safe to read/edit.
func IsSafePath(state *plugin.State, filename string) bool {
	if state == nil {
		return false
	}

	var absPath string
	var err error

	if state.Root != nil {
		// Resolve relative to root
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

	rootPath := state.Root.Name()
	relPath, err := filepath.Rel(rootPath, absPath)
	if err != nil {
		return false
	}

	if relPath == ".." || strings.HasPrefix(relPath, ".."+string(filepath.Separator)) {
		return false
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

	for _, pattern := range dangerousPatterns {
		if strings.Contains(absPath, pattern) {
			return false
		}
	}

	return true
}

// NormalizePath normalizes a file path for use with os.Root.
// If state.Root is nil, returns the original filename.
// If filename is absolute, converts it to a relative path from state.Root.Name().
// If filename is relative, returns it as-is.
func NormalizePath(state *plugin.State, filename string) (string, error) {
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
