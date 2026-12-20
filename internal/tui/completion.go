package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// completeFilePath returns file paths that match the given prefix.
func completeFilePath(prefix string) []string {
	if prefix == "" {
		// List all files in current directory
		entries, err := os.ReadDir(".")
		if err != nil {
			return nil
		}

		var completions []string
		for _, entry := range entries {
			completions = append(completions, entry.Name())
		}

		slices.Sort(completions)
		return completions
	}

	// Handle ~ expansion
	hasTilde := strings.HasPrefix(prefix, "~")
	expandedPrefix := prefix
	if hasTilde {
		var err error
		expandedPrefix, err = expandTilde(prefix)
		if err != nil {
			return nil
		}
	}

	// Check if prefix ends with separator (completing inside a directory)
	if strings.HasSuffix(expandedPrefix, string(filepath.Separator)) {
		entries, err := os.ReadDir(expandedPrefix)
		if err != nil {
			return nil
		}

		var completions []string
		for _, entry := range entries {
			completion := expandedPrefix + entry.Name()
			// Restore ~ in the completion if it was in the prefix
			if hasTilde {
				completion = restoreTilde(completion, prefix)
			}
			completions = append(completions, completion)
		}

		slices.Sort(completions)
		return completions
	}

	// Complete the last component of the path
	dir := filepath.Dir(expandedPrefix)
	base := filepath.Base(expandedPrefix)

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var completions []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, base) {
			fullPath := filepath.Join(dir, name)
			// Restore ~ in the completion if it was in the prefix
			if hasTilde {
				fullPath = restoreTilde(fullPath, prefix)
			}
			completions = append(completions, fullPath)
		}
	}

	slices.Sort(completions)
	return completions
}

// expandTilde replaces ~ with the user's home directory.
func expandTilde(path string) (string, error) {
	if !strings.HasPrefix(path, "~") {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	if path == "~" {
		return home, nil
	}

	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:]), nil
	}

	return path, nil
}

// restoreTilde replaces the home directory prefix with ~ if the original prefix had it.
func restoreTilde(expandedPath, originalPrefix string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return expandedPath
	}

	// Check if the original prefix started with ~/
	if strings.HasPrefix(originalPrefix, "~/") {
		if strings.HasPrefix(expandedPath, home) {
			return "~" + expandedPath[len(home):]
		}
	} else if originalPrefix == "~" {
		if expandedPath == home {
			return "~"
		}
	}

	return expandedPath
}

// completeProfileName returns profile names that match the given prefix (case-insensitive).
func completeProfileName(prefix string, profiles []string) []string {
	if len(profiles) == 0 {
		return nil
	}

	lowerPrefix := strings.ToLower(prefix)

	var completions []string
	for _, p := range profiles {
		if strings.HasPrefix(strings.ToLower(p), lowerPrefix) {
			completions = append(completions, p)
		}
	}

	slices.Sort(completions)
	return completions
}

// findCommonPrefix finds the longest common prefix among the given strings.
func findCommonPrefix(strs []string) string {
	if len(strs) == 0 {
		return ""
	}

	prefix := strs[0]
	for _, s := range strs[1:] {
		for !strings.HasPrefix(s, prefix) {
			prefix = prefix[:len(prefix)-1]
			if prefix == "" {
				return ""
			}
		}
	}

	return prefix
}
