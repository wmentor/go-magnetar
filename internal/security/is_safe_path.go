package security

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// IsSafePath checks if the file path is safe to read/edit.
// It blocks dangerous system file patterns (e.g., /etc/passwd, .ssh/).
// Root boundary enforcement is delegated to FileGuard.Check — this function
// does not reject paths that fall outside the effective root.
// The effective root is resolved via state.RootFor(ctx), so a per-request
// guard installed with plugin.WithFileGuard takes precedence over state.Root.
func IsSafePath(ctx context.Context, state *plugin.State, filename string) bool {
	if state == nil {
		return false
	}

	root := state.RootFor(ctx)

	// Expand ~ to home directory
	filename = common.ExpandHome(filename)

	var absPath string
	var err error

	if root != nil {
		// Resolve relative to root for dangerous pattern matching
		rootName := root.Name()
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

	if root == nil {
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
// The effective root is resolved via state.RootFor(ctx), so a per-request
// guard installed with plugin.WithFileGuard takes precedence over state.Root.
// If the effective root is nil, returns the original filename.
// If filename is absolute, converts it to a relative path from the root's Name().
// If filename is relative, returns it as-is.
// Expands ~ to the user's home directory before processing.
func NormalizePath(ctx context.Context, state *plugin.State, filename string) (string, error) {
	// Expand ~ to home directory
	filename = common.ExpandHome(filename)

	if state == nil {
		return filename, nil
	}

	root := state.RootFor(ctx)
	if root == nil {
		return filename, nil
	}

	if filepath.IsAbs(filename) {
		rootName := root.Name()
		relPath, err := filepath.Rel(rootName, filename)
		if err != nil {
			return "", fmt.Errorf("failed to normalize path %q: %w", filename, err)
		}
		return relPath, nil
	}

	return filename, nil
}
