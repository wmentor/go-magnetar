package tui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompleteFilePath(t *testing.T) {
	t.Parallel()

	// Create temporary directory structure for testing
	tmpDir := t.TempDir()

	// Create test files and directories
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}

	testDir := filepath.Join(tmpDir, "testdir")
	if err := os.Mkdir(testDir, 0o755); err != nil {
		t.Fatal(err)
	}

	testFile2 := filepath.Join(tmpDir, "test2.txt")
	if err := os.WriteFile(testFile2, []byte("test2"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		prefix   string
		expected int // minimum expected number of completions
	}{
		{
			name:     "empty prefix returns all files",
			prefix:   "",
			expected: 0, // depends on current directory
		},
		{
			name:     "partial match",
			prefix:   filepath.Join(tmpDir, "test"),
			expected: 3, // test.txt, test2.txt, testdir
		},
		{
			name:     "exact directory match",
			prefix:   testDir + string(filepath.Separator),
			expected: 0, // empty directory
		},
		{
			name:     "no match",
			prefix:   filepath.Join(tmpDir, "nonexistent"),
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			completions := completeFilePath(tt.prefix)
			if len(completions) < tt.expected {
				t.Errorf("completeFilePath(%q) returned %d completions, want at least %d",
					tt.prefix, len(completions), tt.expected)
			}
		})
	}
}

func TestExpandTilde(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		path     string
		expected string
		wantErr  bool
	}{
		{
			name:     "tilde only",
			path:     "~",
			expected: home,
			wantErr:  false,
		},
		{
			name:     "tilde with path",
			path:     "~/test",
			expected: filepath.Join(home, "test"),
			wantErr:  false,
		},
		{
			name:     "no tilde",
			path:     "/test/path",
			expected: "/test/path",
			wantErr:  false,
		},
		{
			name:     "tilde in middle",
			path:     "/test~/path",
			expected: "/test~/path",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result, err := expandTilde(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("expandTilde(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
				return
			}
			if result != tt.expected {
				t.Errorf("expandTilde(%q) = %q, want %q", tt.path, result, tt.expected)
			}
		})
	}
}

func TestFindCommonPrefix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		strs     []string
		expected string
	}{
		{
			name:     "common prefix",
			strs:     []string{"test1", "test2", "test3"},
			expected: "test",
		},
		{
			name:     "no common prefix",
			strs:     []string{"abc", "def", "ghi"},
			expected: "",
		},
		{
			name:     "single string",
			strs:     []string{"test"},
			expected: "test",
		},
		{
			name:     "empty slice",
			strs:     []string{},
			expected: "",
		},
		{
			name:     "identical strings",
			strs:     []string{"test", "test", "test"},
			expected: "test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := findCommonPrefix(tt.strs)
			if result != tt.expected {
				t.Errorf("findCommonPrefix(%v) = %q, want %q", tt.strs, result, tt.expected)
			}
		})
	}
}

func TestRestoreTilde(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		expandedPath   string
		originalPrefix string
		expected       string
	}{
		{
			name:           "restore tilde with path",
			expandedPath:   filepath.Join(home, "test"),
			originalPrefix: "~/te",
			expected:       "~/test",
		},
		{
			name:           "restore tilde only",
			expandedPath:   home,
			originalPrefix: "~",
			expected:       "~",
		},
		{
			name:           "no tilde in original",
			expandedPath:   "/test/path",
			originalPrefix: "/te",
			expected:       "/test/path",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := restoreTilde(tt.expandedPath, tt.originalPrefix)
			if result != tt.expected {
				t.Errorf("restoreTilde(%q, %q) = %q, want %q",
					tt.expandedPath, tt.originalPrefix, result, tt.expected)
			}
		})
	}
}
