package security

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// newSingleDirGuard creates a FileGuard whose only directory rule is workDir
// with "rw" access (the configuration pattern used for per-directory
// confinement, e.g. ACP session sandboxes).
func newSingleDirGuard(t *testing.T, workDir string) *FileGuard {
	t.Helper()

	cfg := &mockConfig{
		boolValues: map[string]bool{"guard.enable": true},
		mapValues: map[string]map[string]string{
			"guard.directories": {workDir: "rw"},
		},
	}

	fg, err := NewFileGuard(workDir, cfg)
	if err != nil {
		t.Fatalf("NewFileGuard() unexpected error: %v", err)
	}

	return fg
}

func TestFileGuard_SingleDirRule_ReadWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		op   func(t *testing.T, fg *FileGuard, dir string)
	}{
		{
			name: "write and read file inside the allowed directory",
			op: func(t *testing.T, fg *FileGuard, dir string) {
				t.Helper()

				if err := fg.WriteFile("a.txt", []byte("body"), 0o600); err != nil {
					t.Fatalf("WriteFile() unexpected error: %v", err)
				}

				data, err := fg.ReadFile("a.txt")
				if err != nil {
					t.Fatalf("ReadFile() unexpected error: %v", err)
				}

				if string(data) != "body" {
					t.Errorf("ReadFile() = %q, want %q", data, "body")
				}

				if _, err := os.Stat(filepath.Join(dir, "a.txt")); err != nil {
					t.Errorf("file not created inside the allowed directory: %v", err)
				}
			},
		},
		{
			name: "open file inside the allowed directory",
			op: func(t *testing.T, fg *FileGuard, _ string) {
				t.Helper()

				if err := fg.WriteFile("b.txt", []byte("x"), 0o600); err != nil {
					t.Fatalf("WriteFile() unexpected error: %v", err)
				}

				f, err := fg.Open("b.txt")
				if err != nil {
					t.Fatalf("Open() unexpected error: %v", err)
				}

				if err := f.Close(); err != nil {
					t.Fatalf("Close() unexpected error: %v", err)
				}
			},
		},
		{
			name: "mkdir inside the allowed directory",
			op: func(t *testing.T, fg *FileGuard, dir string) {
				t.Helper()

				if err := fg.MkdirAll("sub/deep", 0o755); err != nil {
					t.Fatalf("MkdirAll() unexpected error: %v", err)
				}

				if _, err := os.Stat(filepath.Join(dir, "sub", "deep")); err != nil {
					t.Errorf("directory not created inside the allowed directory: %v", err)
				}
			},
		},
		{
			name: "absolute path inside the allowed directory",
			op: func(t *testing.T, fg *FileGuard, dir string) {
				t.Helper()

				path := filepath.Join(dir, "abs.txt")
				if err := fg.WriteFile(path, []byte("abs"), 0o600); err != nil {
					t.Fatalf("WriteFile() unexpected error: %v", err)
				}

				data, err := fg.ReadFile(path)
				if err != nil {
					t.Fatalf("ReadFile() unexpected error: %v", err)
				}

				if string(data) != "abs" {
					t.Errorf("ReadFile() = %q, want %q", data, "abs")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			fg := newSingleDirGuard(t, dir)
			tt.op(t, fg, dir)
		})
	}
}

func TestFileGuard_SingleDirRule_OutsideDenied(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		op   func(t *testing.T, fg *FileGuard, cwd, outside string) error
	}{
		{
			name: "read outside via relative traversal",
			op: func(t *testing.T, fg *FileGuard, _, outside string) error {
				t.Helper()
				requireFile(t, filepath.Join(outside, "secret.txt"), "secret")

				_, err := fg.ReadFile("../outside/secret.txt")

				return err
			},
		},
		{
			name: "write outside via relative traversal",
			op: func(t *testing.T, fg *FileGuard, _, outside string) error {
				t.Helper()

				return fg.WriteFile("../outside/new.txt", []byte("pwned"), 0o600)
			},
		},
		{
			name: "read outside via absolute path",
			op: func(t *testing.T, fg *FileGuard, _, outside string) error {
				t.Helper()
				requireFile(t, filepath.Join(outside, "secret.txt"), "secret")

				_, err := fg.ReadFile(filepath.Join(outside, "secret.txt"))

				return err
			},
		},
		{
			name: "write outside via absolute path",
			op: func(t *testing.T, fg *FileGuard, _, outside string) error {
				t.Helper()

				return fg.WriteFile(filepath.Join(outside, "new.txt"), []byte("pwned"), 0o600)
			},
		},
		{
			name: "open outside denied",
			op: func(t *testing.T, fg *FileGuard, _, outside string) error {
				t.Helper()
				requireFile(t, filepath.Join(outside, "secret.txt"), "secret")

				_, err := fg.Open(filepath.Join(outside, "secret.txt"))

				return err
			},
		},
		{
			name: "mkdir outside denied",
			op: func(t *testing.T, fg *FileGuard, _, outside string) error {
				t.Helper()

				return fg.MkdirAll(filepath.Join(outside, "newdir"), 0o755)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base := t.TempDir()
			cwd := filepath.Join(base, "cwd")
			outside := filepath.Join(base, "outside")

			if err := os.Mkdir(cwd, 0o755); err != nil {
				t.Fatalf("Mkdir(cwd) unexpected error: %v", err)
			}

			if err := os.Mkdir(outside, 0o755); err != nil {
				t.Fatalf("Mkdir(outside) unexpected error: %v", err)
			}

			fg := newSingleDirGuard(t, cwd)

			err := tt.op(t, fg, cwd, outside)
			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("operation error = %v, want ErrForbidden", err)
			}

			// Nothing may be created or modified outside the allowed directory.
			entries, rerr := os.ReadDir(outside)
			if rerr != nil {
				t.Fatalf("ReadDir(outside) unexpected error: %v", rerr)
			}

			for _, e := range entries {
				if e.Name() != "secret.txt" {
					t.Errorf("unexpected entry created outside: %s", e.Name())

					continue
				}

				data, derr := os.ReadFile(filepath.Join(outside, e.Name()))
				if derr != nil {
					t.Fatalf("ReadFile(outside) unexpected error: %v", derr)
				}

				if string(data) != "secret" {
					t.Errorf("outside file modified: %q", data)
				}
			}
		})
	}
}

// requireFile creates a file with the given content, failing the test on error.
func requireFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%q) unexpected error: %v", path, err)
	}
}

func TestFileGuard_SingleDirRule_Close(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "close is a no-op and guard stays usable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			fg := newSingleDirGuard(t, dir)

			if err := fg.Close(); err != nil {
				t.Fatalf("Close() unexpected error: %v", err)
			}

			if err := fg.WriteFile("after.txt", []byte("ok"), 0o600); err != nil {
				t.Fatalf("WriteFile() after Close unexpected error: %v", err)
			}
		})
	}
}
