package backup

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/printer"
)

type zipEntry struct {
	name    string
	content string
	mode    fs.FileMode // file type, regular by default
}

// writeZip creates an archive with uncompressed entries.
func writeZip(t *testing.T, path string, entries ...zipEntry) {
	t.Helper()

	var buf bytes.Buffer

	zw := zip.NewWriter(&buf)

	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Store}
		header.SetMode(e.mode | 0o600)

		w, err := zw.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := io.WriteString(w, e.content); err != nil {
			t.Fatal(err)
		}
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRestore_InvalidArchive(t *testing.T) {
	t.Parallel()

	config := zipEntry{name: "config.yml", content: "new"}

	tests := []struct {
		name    string
		entries []zipEntry
		damage  func(data []byte) []byte
		wantErr error
	}{
		{
			name:    "not a ZIP file",
			damage:  func([]byte) []byte { return []byte("plain text") },
			wantErr: zip.ErrFormat,
		},
		{
			name:    "incomplete file",
			entries: []zipEntry{config},
			damage:  func(data []byte) []byte { return data[:len(data)/2] },
			wantErr: zip.ErrFormat,
		},
		{
			name:    "wrong checksum",
			entries: []zipEntry{config, {name: "last.yml", content: "intact"}},
			damage:  func(data []byte) []byte { return bytes.Replace(data, []byte("intact"), []byte("broken"), 1) },
			wantErr: zip.ErrChecksum,
		},
		{
			name:    "no config.yml",
			entries: []zipEntry{{name: "plugins/rag.yml"}},
			wantErr: ErrNoConfig,
		},
		{
			name:    "config.yml in a subdirectory",
			entries: []zipEntry{{name: "cfg/"}, {name: "cfg/config.yml"}},
			wantErr: ErrNoConfig,
		},
		{
			name:    "path to the parent directory",
			entries: []zipEntry{config, {name: "../evil"}},
			wantErr: ErrInvalidPath,
		},
		{
			name:    "hidden path to the parent directory",
			entries: []zipEntry{config, {name: "plugins/../../evil"}},
			wantErr: ErrInvalidPath,
		},
		{
			name:    "absolute path",
			entries: []zipEntry{config, {name: "/evil"}},
			wantErr: ErrInvalidPath,
		},
		{
			name:    "symbolic link",
			entries: []zipEntry{config, {name: "link", content: "..", mode: fs.ModeSymlink}},
			wantErr: ErrUnsupportedType,
		},
		{
			name:    "duplicate file",
			entries: []zipEntry{config, config},
			wantErr: ErrDuplicatePath,
		},
		{
			name:    "file used as a directory",
			entries: []zipEntry{config, {name: "skills"}, {name: "skills/SKILL.md"}},
			wantErr: ErrDuplicatePath,
		},
		{
			name:    "directory used as a file",
			entries: []zipEntry{config, {name: "skills/SKILL.md"}, {name: "skills"}},
			wantErr: ErrDuplicatePath,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmp := t.TempDir()
			archive := filepath.Join(tmp, "backup.zip")

			writeFiles(t, tmp, map[string]string{"cfg/config.yml": "old"})
			writeZip(t, archive, tt.entries...)

			if tt.damage != nil {
				data, err := os.ReadFile(archive)
				if err != nil {
					t.Fatal(err)
				}

				writeFiles(t, tmp, map[string]string{"backup.zip": string(tt.damage(data))})
			}

			before := readTree(t, tmp)

			err := Restore(filepath.Join(tmp, "cfg"), archive, printer.New(io.Discard, false))
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Restore() error = %v, want %v", err, tt.wantErr)
			}

			if after := readTree(t, tmp); !maps.Equal(after, before) {
				t.Errorf("files after the error = %q, want %q", after, before)
			}
		})
	}
}

func TestRestore_ExistingFiles(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	dir := filepath.Join(tmp, "cfg")
	archive := filepath.Join(tmp, "backup.zip")

	writeFiles(t, dir, map[string]string{"config.yml": "old", "plugins/own.yml": "own"})
	writeZip(t, archive, zipEntry{name: "config.yml", content: "new"}, zipEntry{name: "plugins/rag.yml", content: "new"})

	var out bytes.Buffer

	if err := Restore(dir, archive, printer.New(&out, false)); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	want := map[string]string{
		"config.yml":      "-rw------- new",
		"plugins":         "drwx------",
		"plugins/own.yml": "-rw------- own",
		"plugins/rag.yml": "-rw------- new",
	}
	if got := readTree(t, dir); !maps.Equal(got, want) {
		t.Errorf("restored directory = %q, want %q", got, want)
	}

	if want := "restore overwrites existing files in " + dir + " (1):\n  config.yml\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("warning = %q, want %q at the end", out.String(), want)
	}
}

func TestRestore_LinksAndTypeConflicts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		links map[string]string
		want  map[string]string // some of the restored files, nil if nothing may change
	}{
		{
			name:  "link to a file is replaced",
			files: map[string]string{"cfg/plugins/own.yml": "own", "outside/config.yml": "old"},
			links: map[string]string{"cfg/config.yml": "../outside/config.yml"},
			want:  map[string]string{"cfg/config.yml": "-rw------- new", "outside/config.yml": "-rw------- old"},
		},
		{
			name:  "link to a directory inside the config directory is followed",
			files: map[string]string{"cfg/shared/own.md": "own"},
			links: map[string]string{"cfg/skills": "shared"},
			want:  map[string]string{"cfg/shared/SKILL.md": "-rw------- new", "cfg/shared/own.md": "-rw------- own"},
		},
		{
			name:  "link to a directory outside the config directory",
			files: map[string]string{"cfg/config.yml": "old", "outside/SKILL.md": "old"},
			links: map[string]string{"cfg/skills": "../outside"},
		},
		{
			name:  "broken link in place of a directory",
			files: map[string]string{"cfg/config.yml": "old"},
			links: map[string]string{"cfg/skills": "missing"},
		},
		{
			name:  "directory in place of a file",
			files: map[string]string{"cfg/config.yml": "old", "cfg/skills/SKILL.md/own.md": "own"},
		},
		{
			name:  "file in place of a directory",
			files: map[string]string{"cfg/config.yml": "old", "cfg/skills": "own"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmp := t.TempDir()
			archive := filepath.Join(tmp, "backup.zip")

			writeFiles(t, tmp, tt.files)
			writeLinks(t, tmp, tt.links)
			writeZip(t, archive,
				zipEntry{name: "config.yml", content: "new"},
				zipEntry{name: "skills/"},
				zipEntry{name: "skills/SKILL.md", content: "new"},
			)

			before := readTree(t, tmp)
			err := Restore(filepath.Join(tmp, "cfg"), archive, printer.New(io.Discard, false))
			after := readTree(t, tmp)

			if tt.want == nil {
				if err == nil {
					t.Error("Restore() succeeded, want an error")
				}

				if !maps.Equal(after, before) {
					t.Errorf("files after the error = %q, want %q", after, before)
				}

				return
			}

			if err != nil {
				t.Fatalf("Restore() error = %v", err)
			}

			for name, want := range tt.want {
				if after[name] != want {
					t.Errorf("%s = %q, want %q", name, after[name], want)
				}
			}
		})
	}
}
