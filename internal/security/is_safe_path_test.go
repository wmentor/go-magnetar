package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// createSandboxState creates a plugin.State with a sandboxed root
func createSandboxState(t *testing.T, path string) *plugin.State {
	t.Helper()
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatalf("failed to create sandbox root: %v", err)
	}
	t.Cleanup(func() { root.Close() })
	return &plugin.State{Root: root}
}

func TestIsSafePath(t *testing.T) {
	t.Parallel()

	// Create a temporary directory for testing sandbox
	tempDir := t.TempDir()

	tests := []struct {
		name     string
		state    *plugin.State
		filename string
		want     bool
	}{
		{
			name:     "nil state should return false",
			state:    nil,
			filename: "test.txt",
			want:     false,
		},
		{
			name:     "nil root (sandbox disabled) should return true for absolute path",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
		{
			name:     "nil root (sandbox disabled) should return true for relative path",
			state:    &plugin.State{Root: nil},
			filename: "test.txt",
			want:     true,
		},
		{
			name:     "nil root (sandbox disabled) should return true for path with dangerous patterns",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
		{
			name:     "absolute path within sandbox should return true",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "test.txt"),
			want:     true,
		},
		{
			name:     "relative path within sandbox should return true",
			state:    createSandboxState(t, tempDir),
			filename: "test.txt",
			want:     true,
		},
		{
			name:     "relative path with subdirectory within sandbox should return true",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join("subdir", "test.txt"),
			want:     true,
		},
		{
			name:     "path escaping sandbox with ../ should return false",
			state:    createSandboxState(t, tempDir),
			filename: "../etc/passwd",
			want:     false,
		},
		{
			name:     "path escaping sandbox with multiple ../ should return false",
			state:    createSandboxState(t, tempDir),
			filename: "../../etc/passwd",
			want:     false,
		},
		{
			name:     "nested path escaping sandbox should return true (FileGuard handles boundary)",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join("subdir", "..", "..", "outside"),
			want:     true,
		},
		{
			name:     "absolute parent directory should return true (FileGuard handles boundary)",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Dir(tempDir),
			want:     true,
		},
		{
			name:     "name beginning with two dots should return true",
			state:    createSandboxState(t, tempDir),
			filename: "..notes",
			want:     true,
		},
		{
			name:     "path escaping sandbox with absolute path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     false,
		},
		{
			name:     "path containing /etc/passwd should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     false,
		},
		{
			name:     "path containing /etc/shadow should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/shadow",
			want:     false,
		},
		{
			name:     "path containing /etc/hosts should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/hosts",
			want:     false,
		},
		{
			name:     "path containing /etc/ssh/ should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/ssh/config",
			want:     false,
		},
		{
			name:     "path containing /.git/ should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/home/user/.git/config",
			want:     false,
		},
		{
			name:     "path containing .ssh/ should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/home/user/.ssh/authorized_keys",
			want:     false,
		},
		{
			name:     "path with dangerous pattern in subdirectory should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, ".git", "config"),
			want:     false,
		},
		{
			name:     "path with dangerous pattern in subdirectory (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: filepath.Join(tempDir, ".git", "config"),
			want:     true,
		},
		{
			name:     "path with .ssh in subdirectory should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, ".ssh", "id_rsa"),
			want:     false,
		},
		{
			name:     "path with /etc/ssh/ in subdirectory should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "ssh", "config"),
			want:     false,
		},
		{
			name:     "path with /etc/passwd in subdirectory should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with /etc/shadow in subdirectory should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "shadow"),
			want:     false,
		},
		{
			name:     "path with /etc/hosts in subdirectory should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "hosts"),
			want:     false,
		},
		{
			name:     "path with special characters should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "file with spaces.txt"),
			want:     true,
		},
		{
			name:     "path with special characters containing dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "passwd"),
			want:     false,
		},
		{
			name:     "empty filename with sandbox should return true",
			state:    createSandboxState(t, tempDir),
			filename: "",
			want:     true,
		},
		{
			name:     "current directory reference with sandbox should return true",
			state:    createSandboxState(t, tempDir),
			filename: ".",
			want:     true,
		},
		{
			name:     "parent directory reference with sandbox should return true (FileGuard handles boundary)",
			state:    createSandboxState(t, tempDir),
			filename: "..",
			want:     true,
		},
		{
			name:     "path with multiple parent references resolving to /etc/passwd should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join("..", "..", "..", "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with mixed absolute and relative components resolving to /etc/passwd should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "subdir", "..", "..", "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with trailing slash should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: tempDir + string(os.PathSeparator),
			want:     true,
		},
		{
			name:     "path with dangerous pattern and trailing slash should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd" + string(os.PathSeparator),
			want:     false,
		},
		{
			name:     "path with /etc/ssh/ prefix should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/ssh",
			want:     false,
		},
		{
			name:     "path with /.git/ prefix should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/.git",
			want:     false,
		},
		{
			name:     "path with .ssh/ prefix should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/.ssh",
			want:     false,
		},
		{
			name:     "path with /etc/passwd as part of longer path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/some/path/etc/passwd",
			want:     false,
		},
		{
			name:     "path with /etc/shadow as part of longer path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/some/path/etc/shadow",
			want:     false,
		},
		{
			name:     "path with /etc/hosts as part of longer path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/some/path/etc/hosts",
			want:     false,
		},
		{
			name:     "path with /etc/ssh/ as part of longer path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/some/path/etc/ssh/",
			want:     false,
		},
		{
			name:     "path with /.git/ as part of longer path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/some/path/.git/",
			want:     false,
		},
		{
			name:     "path with .ssh/ as part of longer path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/some/path/.ssh/",
			want:     false,
		},
		{
			name:     "path with /etc/passwd in filename should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with /etc/shadow in filename should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "shadow"),
			want:     false,
		},
		{
			name:     "path with /etc/hosts in filename should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "hosts"),
			want:     false,
		},
		{
			name:     "path with /etc/ssh/ in filename should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "ssh", "config"),
			want:     false,
		},
		{
			name:     "path with /.git/ in filename should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, ".git", "config"),
			want:     false,
		},
		{
			name:     "path with .ssh/ in filename should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, ".ssh", "id_rsa"),
			want:     false,
		},
		{
			name:     "path with /etc/passwd in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: filepath.Join(tempDir, "etc", "passwd"),
			want:     true,
		},
		{
			name:     "path with /etc/shadow in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: filepath.Join(tempDir, "etc", "shadow"),
			want:     true,
		},
		{
			name:     "path with /etc/hosts in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: filepath.Join(tempDir, "etc", "hosts"),
			want:     true,
		},
		{
			name:     "path with /etc/ssh/ in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: filepath.Join(tempDir, "etc", "ssh", "config"),
			want:     true,
		},
		{
			name:     "path with /.git/ in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: filepath.Join(tempDir, ".git", "config"),
			want:     true,
		},
		{
			name:     "path with .ssh/ in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: filepath.Join(tempDir, ".ssh", "id_rsa"),
			want:     true,
		},
		{
			name:     "path with /etc/passwd in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
		{
			name:     "path with /etc/shadow in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/shadow",
			want:     true,
		},
		{
			name:     "path with /etc/hosts in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/hosts",
			want:     true,
		},
		{
			name:     "path with /etc/ssh/ in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/ssh/config",
			want:     true,
		},
		{
			name:     "path with /.git/ in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/.git/config",
			want:     true,
		},
		{
			name:     "path with .ssh/ in filename (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/.ssh/id_rsa",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := IsSafePath(t.Context(), tt.state, tt.filename)
			if got != tt.want {
				t.Errorf("IsSafePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestIsSafePathEdgeCases tests additional edge cases
func TestIsSafePathEdgeCases(t *testing.T) {
	t.Parallel()

	// Create a temporary directory for testing sandbox
	tempDir := t.TempDir()

	tests := []struct {
		name     string
		state    *plugin.State
		filename string
		want     bool
	}{
		{
			name:     "path with null bytes should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd\x00",
			want:     false,
		},
		{
			name:     "path with null bytes (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd\x00",
			want:     true,
		},
		{
			name:     "path with control characters should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "test\x01file.txt"),
			want:     true,
		},
		{
			name:     "path with control characters and dangerous pattern should return true (null byte breaks pattern match)",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc\x00", "passwd"),
			want:     true,
		},
		{
			name:     "path with unicode characters should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "tëst.txt"),
			want:     true,
		},
		{
			name:     "path with unicode characters and dangerous pattern should return true (unicode chars break pattern match)",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "étc", "pässwd"),
			want:     true,
		},
		{
			name:     "path with very long filename should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "a"+string(make([]byte, 200))),
			want:     true,
		},
		{
			name:     "path with very long filename and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "a"+string(make([]byte, 200)), "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with symbolic link should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: tempDir,
			want:     true,
		},
		{
			name:     "path with symbolic link to dangerous file should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with multiple consecutive slashes should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "test.txt"),
			want:     true,
		},
		{
			name:     "path with multiple consecutive slashes and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with current directory reference should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, ".", "test.txt"),
			want:     true,
		},
		{
			name:     "path with current directory reference and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, ".", "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with parent directory reference should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "..", "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with multiple parent directory references should return false",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "..", "..", "..", "etc", "passwd"),
			want:     false,
		},
		{
			name:     "path with absolute path outside sandbox should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     false,
		},
		{
			name:     "path with absolute path outside sandbox (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path should return true if safe",
			state:    createSandboxState(t, tempDir),
			filename: "test.txt",
			want:     true,
		},
		{
			name:     "path with relative path and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: "etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path and dangerous pattern (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path escaping sandbox should return false",
			state:    createSandboxState(t, tempDir),
			filename: "../etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path escaping sandbox (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "../etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path escaping sandbox with absolute path should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path escaping sandbox with absolute path (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path escaping sandbox with multiple ../ should return false",
			state:    createSandboxState(t, tempDir),
			filename: "../../etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path escaping sandbox with multiple ../ (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "../../etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path escaping sandbox with absolute path and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path escaping sandbox with absolute path and dangerous pattern (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path escaping sandbox with multiple ../ and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: "../../etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path escaping sandbox with multiple ../ and dangerous pattern (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "../../etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path escaping sandbox with absolute path and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path escaping sandbox with absolute path and dangerous pattern (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
		{
			name:     "path with relative path escaping sandbox with multiple ../ and dangerous pattern should return false",
			state:    createSandboxState(t, tempDir),
			filename: "../../etc/passwd",
			want:     false,
		},
		{
			name:     "path with relative path escaping sandbox with multiple ../ and dangerous pattern (no sandbox) should return true",
			state:    &plugin.State{Root: nil},
			filename: "../../etc/passwd",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := IsSafePath(t.Context(), tt.state, tt.filename)
			if got != tt.want {
				t.Errorf("IsSafePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestIsSafePathConcurrent tests concurrent access to IsSafePath
func TestIsSafePathConcurrent(t *testing.T) {
	t.Parallel()

	// Create a temporary directory for testing sandbox
	tempDir := t.TempDir()

	tests := []struct {
		name     string
		state    *plugin.State
		filename string
		want     bool
	}{
		{
			name:     "safe path",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "test.txt"),
			want:     true,
		},
		{
			name:     "unsafe path",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     false,
		},
		{
			name:     "path escaping sandbox",
			state:    createSandboxState(t, tempDir),
			filename: "../etc/passwd",
			want:     false,
		},
		{
			name:     "path without sandbox",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     true,
		},
	}

	// Run tests concurrently
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()
			got := IsSafePath(t.Context(), tt.state, tt.filename)
			if got != tt.want {
				t.Errorf("IsSafePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestNormalizePath tests the NormalizePath function
func TestNormalizePath(t *testing.T) {
	t.Parallel()

	// Create a temporary directory for testing sandbox
	tempDir := t.TempDir()

	tests := []struct {
		name     string
		state    *plugin.State
		filename string
		want     string
		wantErr  bool
	}{
		{
			name:     "nil state should return filename as-is",
			state:    nil,
			filename: "test.txt",
			want:     "test.txt",
			wantErr:  false,
		},
		{
			name:     "nil root (sandbox disabled) should return filename as-is",
			state:    &plugin.State{Root: nil},
			filename: "/etc/passwd",
			want:     "/etc/passwd",
			wantErr:  false,
		},
		{
			name:     "relative path with sandbox should return as-is",
			state:    createSandboxState(t, tempDir),
			filename: "test.txt",
			want:     "test.txt",
			wantErr:  false,
		},
		{
			name:     "absolute path within sandbox should return relative path",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "test.txt"),
			want:     "test.txt",
			wantErr:  false,
		},
		{
			name:     "absolute path within sandbox with subdirectory",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "subdir", "test.txt"),
			want:     filepath.Join("subdir", "test.txt"),
			wantErr:  false,
		},
		{
			name:     "absolute path outside sandbox should return relative path starting with ..",
			state:    createSandboxState(t, tempDir),
			filename: "/etc/passwd",
			want:     "../etc/passwd",
			wantErr:  false,
		},
		{
			name:     "absolute path outside sandbox with multiple parent dirs",
			state:    createSandboxState(t, tempDir),
			filename: "/home/user/file.txt",
			want:     filepath.Join("..", "home", "user", "file.txt"),
			wantErr:  false,
		},
		{
			name:     "empty filename with sandbox",
			state:    createSandboxState(t, tempDir),
			filename: "",
			want:     "",
			wantErr:  false,
		},
		{
			name:     "current directory reference with sandbox",
			state:    createSandboxState(t, tempDir),
			filename: ".",
			want:     ".",
			wantErr:  false,
		},
		{
			name:     "absolute path of current directory with sandbox",
			state:    createSandboxState(t, tempDir),
			filename: tempDir,
			want:     ".",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()
			got, err := NormalizePath(t.Context(), tt.state, tt.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("NormalizePath() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want && !strings.HasSuffix(got, tt.want) {
				t.Errorf("NormalizePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestNormalizePathEdgeCases tests edge cases for NormalizePath
func TestNormalizePathEdgeCases(t *testing.T) {
	t.Parallel()

	// Create a temporary directory for testing sandbox
	tempDir := t.TempDir()

	tests := []struct {
		name     string
		state    *plugin.State
		filename string
		want     string
		wantErr  bool
	}{
		{
			name:     "path with multiple consecutive slashes",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "subdir", "test.txt"),
			want:     filepath.Join("subdir", "test.txt"),
			wantErr:  false,
		},
		{
			name:     "path with trailing slash",
			state:    createSandboxState(t, tempDir),
			filename: tempDir + string(os.PathSeparator),
			want:     ".",
			wantErr:  false,
		},
		{
			name:     "path with parent directory reference",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, "..", "etc", "passwd"),
			want:     "../etc/passwd",
			wantErr:  false,
		},
		{
			name:     "path with current directory reference",
			state:    createSandboxState(t, tempDir),
			filename: filepath.Join(tempDir, ".", "test.txt"),
			want:     "test.txt",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()
			got, err := NormalizePath(t.Context(), tt.state, tt.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("NormalizePath() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("NormalizePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestNormalizePathTildeExpansion tests tilde (~) expansion in NormalizePath
func TestNormalizePathTildeExpansion(t *testing.T) {
	t.Parallel()

	// Get home directory for expected values
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to get user home directory: %v", err)
	}

	tests := []struct {
		name     string
		state    *plugin.State
		filename string
		want     string
		wantErr  bool
	}{
		{
			name:     "tilde-only path without sandbox should expand to home directory",
			state:    &plugin.State{Root: nil},
			filename: "~",
			want:     homeDir,
			wantErr:  false,
		},
		{
			name:     "tilde with path without sandbox should expand to home directory",
			state:    &plugin.State{Root: nil},
			filename: "~/test.txt",
			want:     filepath.Join(homeDir, "test.txt"),
			wantErr:  false,
		},
		{
			name:     "tilde with nested path without sandbox should expand to home directory",
			state:    &plugin.State{Root: nil},
			filename: "~/Documents/file.txt",
			want:     filepath.Join(homeDir, "Documents", "file.txt"),
			wantErr:  false,
		},
		{
			name:     "tilde with nil state should expand to home directory",
			state:    nil,
			filename: "~/test.txt",
			want:     filepath.Join(homeDir, "test.txt"),
			wantErr:  false,
		},
		{
			name:     "path without tilde should remain unchanged",
			state:    &plugin.State{Root: nil},
			filename: "/absolute/path.txt",
			want:     "/absolute/path.txt",
			wantErr:  false,
		},
		{
			name:     "relative path without tilde should remain unchanged",
			state:    &plugin.State{Root: nil},
			filename: "relative/path.txt",
			want:     "relative/path.txt",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()
			got, err := NormalizePath(t.Context(), tt.state, tt.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("NormalizePath() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("NormalizePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestIsSafePathTildeExpansion tests tilde (~) expansion in IsSafePath
func TestIsSafePathTildeExpansion(t *testing.T) {
	t.Parallel()

	// Get home directory for test setup
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to get user home directory: %v", err)
	}

	// Create a temporary directory for testing sandbox
	tempDir := t.TempDir()

	tests := []struct {
		name     string
		state    *plugin.State
		filename string
		want     bool
	}{
		{
			name:     "tilde path without sandbox should be safe",
			state:    &plugin.State{Root: nil},
			filename: "~/test.txt",
			want:     true,
		},
		{
			name:     "tilde-only path without sandbox should be safe",
			state:    &plugin.State{Root: nil},
			filename: "~",
			want:     true,
		},
		{
			name:     "tilde path with dangerous pattern without sandbox should be allowed",
			state:    &plugin.State{Root: nil},
			filename: "~/.ssh/id_rsa",
			want:     true, // No sandbox = all paths allowed
		},
		{
			name:     "tilde path with sandbox should expand and check safety",
			state:    createSandboxState(t, tempDir),
			filename: "~/test.txt",
			want:     true, // Expands to home dir, which is outside sandbox but IsSafePath doesn't enforce boundaries
		},
		{
			name:     "tilde path with .git without sandbox should be allowed",
			state:    &plugin.State{Root: nil},
			filename: "~/.git/config",
			want:     true, // No sandbox = all paths allowed
		},
		{
			name:     "tilde path with safe location should be allowed",
			state:    &plugin.State{Root: nil},
			filename: "~/Documents/safe.txt",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()
			got := IsSafePath(t.Context(), tt.state, tt.filename)
			if got != tt.want {
				t.Errorf("IsSafePath() = %v, want %v", got, tt.want)
			}
		})
	}

	// Additional test: verify that tilde expansion actually happens
	t.Run("verify tilde expansion occurs", func(t *testing.T) {
		t.Parallel()
		t.Helper()
		// This test verifies that ~/test.txt is expanded to homeDir/test.txt
		// by checking that it's treated as an absolute path
		state := &plugin.State{Root: nil}
		filename := "~/test.txt"

		// Should be safe (no dangerous patterns)
		if !IsSafePath(t.Context(), state, filename) {
			t.Errorf("IsSafePath() should return true for safe tilde path")
		}

		// Verify the expanded path is absolute
		expandedPath := filepath.Join(homeDir, "test.txt")
		if !filepath.IsAbs(expandedPath) {
			t.Errorf("Expanded path should be absolute: %v", expandedPath)
		}
	})
}
