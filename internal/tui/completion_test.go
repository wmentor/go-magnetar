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

func TestCompleteProfileName(t *testing.T) {
	t.Parallel()

	profiles := []string{"default", "development", "production", "staging"}

	tests := []struct {
		name     string
		prefix   string
		profiles []string
		expected []string
	}{
		{
			name:     "empty prefix returns all profiles",
			prefix:   "",
			profiles: profiles,
			expected: []string{"default", "development", "production", "staging"},
		},
		{
			name:     "partial match",
			prefix:   "de",
			profiles: profiles,
			expected: []string{"default", "development"},
		},
		{
			name:     "exact match",
			prefix:   "default",
			profiles: profiles,
			expected: []string{"default"},
		},
		{
			name:     "no match",
			prefix:   "xyz",
			profiles: profiles,
			expected: nil,
		},
		{
			name:     "case-insensitive match",
			prefix:   "DE",
			profiles: profiles,
			expected: []string{"default", "development"},
		},
		{
			name:     "case-insensitive mixed",
			prefix:   "Pr",
			profiles: profiles,
			expected: []string{"production"},
		},
		{
			name:     "empty profiles list",
			prefix:   "test",
			profiles: nil,
			expected: nil,
		},
		{
			name:     "single profile match",
			prefix:   "s",
			profiles: profiles,
			expected: []string{"staging"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := completeProfileName(tt.prefix, tt.profiles)
			if len(result) != len(tt.expected) {
				t.Errorf("completeProfileName(%q, ...) = %v, want %v",
					tt.prefix, result, tt.expected)
				return
			}
			for i := range result {
				if result[i] != tt.expected[i] {
					t.Errorf("completeProfileName(%q, ...)[%d] = %q, want %q",
						tt.prefix, i, result[i], tt.expected[i])
				}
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

func TestWordIndexAtPosition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		text      string
		cursorPos int
		expected  int
	}{
		{
			name:      "cursor on first word",
			text:      "hello world",
			cursorPos: 3,
			expected:  0,
		},
		{
			name:      "cursor on second word",
			text:      "hello world",
			cursorPos: 8,
			expected:  1,
		},
		{
			name:      "cursor on third word",
			text:      "text1 completionText text2",
			cursorPos: 22,
			expected:  2,
		},
		{
			name:      "cursor at end of first word",
			text:      "hello world",
			cursorPos: 5,
			expected:  0,
		},
		{
			name:      "cursor at start of second word",
			text:      "hello world",
			cursorPos: 6,
			expected:  1,
		},
		{
			name:      "cursor on space between words",
			text:      "hello world",
			cursorPos: 5,
			expected:  0,
		},
		{
			name:      "cursor on profile name with text after",
			text:      "/profile default text2",
			cursorPos: 15,
			expected:  1,
		},
		{
			name:      "cursor on profile name at end",
			text:      "/profile default",
			cursorPos: 15,
			expected:  1,
		},
		{
			name:      "cursor beyond text length",
			text:      "hello",
			cursorPos: 100,
			expected:  0,
		},
		{
			name:      "cursor at start of text",
			text:      "hello",
			cursorPos: 0,
			expected:  0,
		},
		{
			name:      "cursor on newline",
			text:      "hello\nworld",
			cursorPos: 6,
			expected:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := wordIndexAtPosition(tt.text, tt.cursorPos)
			if result != tt.expected {
				t.Errorf("wordIndexAtPosition(%q, %d) = %d, want %d",
					tt.text, tt.cursorPos, result, tt.expected)
			}
		})
	}
}

func TestFindWordAtCursor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		text          string
		cursorPos     int
		expectedStart int
		expectedEnd   int
	}{
		{
			name:          "cursor at end of word",
			text:          "hello world",
			cursorPos:     5,
			expectedStart: 0,
			expectedEnd:   5,
		},
		{
			name:          "cursor in middle of word",
			text:          "hello world",
			cursorPos:     3,
			expectedStart: 0,
			expectedEnd:   5,
		},
		{
			name:          "cursor at start of word",
			text:          "hello world",
			cursorPos:     6,
			expectedStart: 6,
			expectedEnd:   11,
		},
		{
			name:          "cursor in middle of second word",
			text:          "text1 completionText text2",
			cursorPos:     18,
			expectedStart: 6,
			expectedEnd:   20,
		},
		{
			name:          "cursor at end of middle word",
			text:          "text1 completionText text2",
			cursorPos:     20,
			expectedStart: 6,
			expectedEnd:   20,
		},
		{
			name:          "cursor at end of text",
			text:          "hello",
			cursorPos:     5,
			expectedStart: 0,
			expectedEnd:   5,
		},
		{
			name:          "cursor at start of text",
			text:          "hello",
			cursorPos:     0,
			expectedStart: 0,
			expectedEnd:   5,
		},
		{
			name:          "cursor beyond text length",
			text:          "hello",
			cursorPos:     100,
			expectedStart: 0,
			expectedEnd:   5,
		},
		{
			name:          "cursor on space",
			text:          "hello world",
			cursorPos:     5,
			expectedStart: 0,
			expectedEnd:   5,
		},
		{
			name:          "cursor on newline",
			text:          "hello\nworld",
			cursorPos:     5,
			expectedStart: 0,
			expectedEnd:   5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			start, end := findWordAtCursor(tt.text, tt.cursorPos)
			if start != tt.expectedStart {
				t.Errorf("findWordAtCursor(%q, %d) start = %d, want %d",
					tt.text, tt.cursorPos, start, tt.expectedStart)
			}
			if end != tt.expectedEnd {
				t.Errorf("findWordAtCursor(%q, %d) end = %d, want %d",
					tt.text, tt.cursorPos, end, tt.expectedEnd)
			}
		})
	}
}

func TestReplaceWordAt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		text        string
		wordStart   int
		wordEnd     int
		replacement string
		expected    string
	}{
		{
			name:        "replace first word",
			text:        "hello world",
			wordStart:   0,
			wordEnd:     5,
			replacement: "hi",
			expected:    "hi world",
		},
		{
			name:        "replace second word",
			text:        "hello world",
			wordStart:   6,
			wordEnd:     11,
			replacement: "earth",
			expected:    "hello earth",
		},
		{
			name:        "replace middle word",
			text:        "text1 completionText text2",
			wordStart:   6,
			wordEnd:     20,
			replacement: "completed",
			expected:    "text1 completed text2",
		},
		{
			name:        "replace with longer word",
			text:        "hi world",
			wordStart:   0,
			wordEnd:     2,
			replacement: "hello",
			expected:    "hello world",
		},
		{
			name:        "replace with shorter word",
			text:        "hello world",
			wordStart:   0,
			wordEnd:     5,
			replacement: "hi",
			expected:    "hi world",
		},
		{
			name:        "invalid wordStart",
			text:        "hello",
			wordStart:   -1,
			wordEnd:     5,
			replacement: "test",
			expected:    "hello",
		},
		{
			name:        "invalid wordEnd",
			text:        "hello",
			wordStart:   0,
			wordEnd:     100,
			replacement: "test",
			expected:    "hello",
		},
		{
			name:        "invalid wordStart > wordEnd",
			text:        "hello",
			wordStart:   5,
			wordEnd:     0,
			replacement: "test",
			expected:    "hello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := replaceWordAt(tt.text, tt.wordStart, tt.wordEnd, tt.replacement)
			if result != tt.expected {
				t.Errorf("replaceWordAt(%q, %d, %d, %q) = %q, want %q",
					tt.text, tt.wordStart, tt.wordEnd, tt.replacement, result, tt.expected)
			}
		})
	}
}
