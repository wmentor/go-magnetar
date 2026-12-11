// Package testutil has helpers for the tests of the codec packages.
package testutil

import (
	"os"
	"strings"
)

// Normalize drops the carriage returns of s.
//
// A golden file checked out on Windows with core.autocrlf=true has CRLF line endings, while the
// codec writes LF, so a byte-for-byte comparison would fail there even though the text is the
// same (#687).
func Normalize(s string) string {
	return strings.ReplaceAll(s, "\r", "")
}

// ReadFile reads the golden file at path and returns its content without carriage returns.
func ReadFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	return Normalize(string(content)), nil
}
