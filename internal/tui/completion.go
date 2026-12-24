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

// completeName returns names that match the given prefix (case-insensitive).
// Used for both profile name and skill name tab completion.
func completeName(prefix string, names []string) []string {
	if len(names) == 0 {
		return nil
	}

	lowerPrefix := strings.ToLower(prefix)

	var completions []string
	for _, n := range names {
		if strings.HasPrefix(strings.ToLower(n), lowerPrefix) {
			completions = append(completions, n)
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

// wordIndexAtPosition returns the index of the word at the given cursor position.
// Words are separated by spaces and newlines. The index is 0-based.
// If the cursor is on a space between words, returns the index of the word
// the cursor is adjacent to (the word before the space if cursor is right after it,
// or the word at that position if cursor is right before it).
// cursorPos is rune-based position.
func wordIndexAtPosition(text string, cursorPos int) int {
	runes := []rune(text)
	if cursorPos > len(runes) {
		cursorPos = len(runes)
	}

	wordIdx := 0
	inWord := false

	for i := 0; i < cursorPos; i++ {
		if runes[i] == ' ' || runes[i] == '\n' {
			if inWord {
				wordIdx++
				inWord = false
			}
		} else {
			inWord = true
		}
	}

	return wordIdx
}

// findWordAtCursor finds the word boundaries at the given absolute cursor position.
// Returns wordStart and wordEnd indices in runes.
// cursorPos is rune-based position.
func findWordAtCursor(text string, cursorPos int) (int, int) {
	runes := []rune(text)
	// Clamp to text length
	if cursorPos > len(runes) {
		cursorPos = len(runes)
	}

	// Find word start (scan backwards from cursor)
	wordStart := cursorPos
	for wordStart > 0 && runes[wordStart-1] != ' ' && runes[wordStart-1] != '\n' {
		wordStart--
	}

	// Find word end (scan forwards from cursor)
	wordEnd := cursorPos
	for wordEnd < len(runes) && runes[wordEnd] != ' ' && runes[wordEnd] != '\n' {
		wordEnd++
	}

	return wordStart, wordEnd
}
