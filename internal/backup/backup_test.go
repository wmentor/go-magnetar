package backup

import (
	"bytes"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// writeFiles creates files and their parent directories below dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		path := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// writeLinks creates symbolic links below dir.
func writeLinks(t *testing.T, dir string, links map[string]string) {
	t.Helper()

	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// readTree returns the mode of every path below dir, followed by the content for regular files.
func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()

	tree := make(map[string]string)
	fsys := os.DirFS(dir)

	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		tree[name] = info.Mode().String()

		if info.Mode().IsRegular() {
			content, err := fs.ReadFile(fsys, name)
			if err != nil {
				return err
			}

			tree[name] += " " + string(content)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}

	return tree
}

func TestCreateAndRestore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		linked bool
	}{
		{name: "config directory"},
		{name: "link to the config directory", linked: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmp := t.TempDir()
			src := filepath.Join(tmp, "src")
			dst := filepath.Join(tmp, "new", "dst")

			writeFiles(t, src, map[string]string{
				"config.yml":             "version: \"1.0\"\n",
				"plugins/rag.yml":        "enable: true\n",
				"skills/review/SKILL.md": "# Review\n",
				"store/index.bin":        "\x00\x01\xff",
			})

			if err := os.Mkdir(filepath.Join(src, "agents"), 0o755); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(src, "skills", "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}

			from, to := src, dst

			if tt.linked {
				if err := os.MkdirAll(dst, 0o700); err != nil {
					t.Fatal(err)
				}

				writeLinks(t, tmp, map[string]string{"from": src, "to": dst})
				from, to = filepath.Join(tmp, "from"), filepath.Join(tmp, "to")
			}

			var out bytes.Buffer

			p := printer.New(&out, false)
			target := filepath.Join(tmp, "backup.zip")

			path, err := Create(from, target, p)
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}

			if path != target {
				t.Errorf("Create() = %q, want %q", path, target)
			}

			info, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}

			if mode := info.Mode(); mode != 0o600 {
				t.Errorf("archive mode = %v, want %v", mode, fs.FileMode(0o600))
			}

			if err := Restore(to, target, p); err != nil {
				t.Fatalf("Restore() error = %v", err)
			}

			if got, want := readTree(t, dst), readTree(t, src); !maps.Equal(got, want) {
				t.Errorf("restored directory = %q, want %q", got, want)
			}

			if out.Len() > 0 {
				t.Errorf("unexpected output: %s", out.String())
			}
		})
	}
}

// The test isn't parallel because it changes the current directory.
func TestCreateAndRestore_RelativePaths(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		wantName string
	}{
		{name: "named archive", target: "backup.zip", wantName: `^backup\.zip$`},
		{name: "unnamed archive", target: "", wantName: `^go-magnetar-backup-\d{4}(-\d{2}){5}\.zip$`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			writeFiles(t, "src", map[string]string{"config.yml": "new"})

			p := printer.New(io.Discard, false)

			path, err := Create("src", tt.target, p)
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}

			name := filepath.Base(path)

			if !filepath.IsAbs(path) || !regexp.MustCompile(tt.wantName).MatchString(name) {
				t.Errorf("Create() = %q, want an absolute path with a name like %s", path, tt.wantName)
			}

			if err := Restore("dst", name, p); err != nil {
				t.Fatalf("Restore() error = %v", err)
			}

			if got, want := readTree(t, "dst"), readTree(t, "src"); !maps.Equal(got, want) {
				t.Errorf("restored directory = %q, want %q", got, want)
			}
		})
	}
}

func TestCreate_LinksAndOwnArchive(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	dir := filepath.Join(tmp, "cfg")

	writeFiles(t, tmp, map[string]string{"cfg/config.yml": "new", "shared/SKILL.md": "shared"})
	writeLinks(t, dir, map[string]string{
		"file":      "../shared/SKILL.md",
		"directory": "../shared",
		"broken":    "../missing",
	})

	var out bytes.Buffer

	p := printer.New(&out, false)

	path, err := Create(dir, filepath.Join(dir, "backup.zip"), p)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	dst := filepath.Join(tmp, "dst")
	if err := Restore(dst, path, p); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	want := map[string]string{"config.yml": "-rw------- new", "file": "-rw------- shared"}
	if got := readTree(t, dst); !maps.Equal(got, want) {
		t.Errorf("restored directory = %q, want %q", got, want)
	}

	for _, name := range []string{"directory", "broken"} {
		if !strings.Contains(out.String(), "path="+name) {
			t.Errorf("no warning about %q in %q", name, out.String())
		}
	}
}

func TestCreate_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		files   map[string]string
		target  string
		wantErr error
	}{
		{
			name:    "missing config directory",
			target:  "backup.zip",
			wantErr: ErrNoConfig,
		},
		{
			name:    "directory without config.yml",
			files:   map[string]string{"cfg/plugins/rag.yml": "enable: true"},
			target:  "backup.zip",
			wantErr: ErrNoConfig,
		},
		{
			name:    "existing archive",
			files:   map[string]string{"cfg/config.yml": "new", "backup.zip": "old"},
			target:  "backup.zip",
			wantErr: fs.ErrExist,
		},
		{
			name:    "missing parent directory",
			files:   map[string]string{"cfg/config.yml": "new"},
			target:  "missing/backup.zip",
			wantErr: fs.ErrNotExist,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmp := t.TempDir()
			writeFiles(t, tmp, tt.files)

			before := readTree(t, tmp)

			_, err := Create(filepath.Join(tmp, "cfg"), filepath.Join(tmp, tt.target), printer.New(io.Discard, false))
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Create() error = %v, want %v", err, tt.wantErr)
			}

			if after := readTree(t, tmp); !maps.Equal(after, before) {
				t.Errorf("files after the error = %q, want %q", after, before)
			}
		})
	}
}

func TestCreate_RemovesIncompleteArchive(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	writeFiles(t, tmp, map[string]string{"cfg/config.yml": "new", "cfg/locked.yml": "new"})

	locked := filepath.Join(tmp, "cfg", "locked.yml")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}

	if _, err := os.ReadFile(locked); err == nil {
		t.Skip("this user can read files without read permission")
	}

	target := filepath.Join(tmp, "backup.zip")

	if _, err := Create(filepath.Join(tmp, "cfg"), target, printer.New(io.Discard, false)); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Create() error = %v, want %v", err, fs.ErrPermission)
	}

	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("archive after the error: got %v, want %v", err, fs.ErrNotExist)
	}
}
