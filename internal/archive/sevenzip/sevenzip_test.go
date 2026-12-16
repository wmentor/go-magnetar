package sevenzip

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/archive"
)

var _ archive.Archive = (*Archive)(nil)

func TestRegistration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		lookup func() (archive.Archive, error)
	}{
		{name: "extension", lookup: func() (archive.Archive, error) { return archive.GetArchive(".7z") }},
		{name: "uppercase extension", lookup: func() (archive.Archive, error) { return archive.GetArchive(".7Z") }},
		{name: "MIME", lookup: func() (archive.Archive, error) { return archive.GetArchiveByMIME("application/x-7z-compressed") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			handler, err := tt.lookup()
			if err != nil {
				t.Fatalf("archive lookup failed: %v", err)
			}
			if _, ok := handler.(*Archive); !ok {
				t.Errorf("archive handler = %T, want *Archive", handler)
			}
		})
	}
}

func TestArchiveList(t *testing.T) {
	t.Parallel()

	invalidPath := filepath.Join(t.TempDir(), "invalid.7z")
	if err := os.WriteFile(invalidPath, []byte("not an archive"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{name: "valid archive", path: filepath.Join("testdata", "sample.7z")},
		{name: "missing archive", path: filepath.Join(t.TempDir(), "missing.7z"), wantErr: true},
		{name: "invalid archive", path: invalidPath, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			files, err := (&Archive{}).List(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("List() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			want := map[string]struct {
				size  int64
				isDir bool
			}{
				"dir/":           {isDir: true},
				"dir/nested.txt": {size: 14},
				"TestFile.txt":   {size: 12},
			}
			if len(files) != len(want) {
				t.Fatalf("List() returned %d entries, want %d", len(files), len(want))
			}
			for _, file := range files {
				expected, ok := want[file.Name]
				if !ok {
					t.Errorf("unexpected entry %q", file.Name)
					continue
				}
				if file.Size != expected.size || file.IsDir != expected.isDir || file.ModTime.IsZero() {
					t.Errorf("entry %q: size=%d isDir=%v modTime=%v", file.Name, file.Size, file.IsDir, file.ModTime)
				}
			}
		})
	}
}

func TestArchiveReadFile(t *testing.T) {
	t.Parallel()

	archivePath := filepath.Join("testdata", "sample.7z")
	invalidPath := filepath.Join(t.TempDir(), "invalid.7z")
	if err := os.WriteFile(invalidPath, []byte("not an archive"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		archivePath string
		filePath    string
		want        string
		wantErr     bool
		wantMissing bool
	}{
		{name: "exact match", archivePath: archivePath, filePath: "TestFile.txt", want: "Hello, 7zip!"},
		{name: "case-insensitive match", archivePath: archivePath, filePath: "testfile.TXT", want: "Hello, 7zip!"},
		{name: "nested file", archivePath: archivePath, filePath: "dir/nested.txt", want: "Nested content"},
		{name: "cleaned path", archivePath: archivePath, filePath: "dir/../TestFile.txt", want: "Hello, 7zip!"},
		{name: "missing file", archivePath: archivePath, filePath: "absent.txt", wantErr: true, wantMissing: true},
		{name: "missing archive", archivePath: filepath.Join(t.TempDir(), "missing.7z"), filePath: "TestFile.txt", wantErr: true},
		{name: "invalid archive", archivePath: invalidPath, filePath: "TestFile.txt", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			data, err := (&Archive{}).ReadFile(tt.archivePath, tt.filePath)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ReadFile() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantMissing && !errors.Is(err, archive.ErrFileNotFound) {
				t.Errorf("ReadFile() error = %v, want ErrFileNotFound", err)
			}
			if !tt.wantErr && string(data) != tt.want {
				t.Errorf("ReadFile() = %q, want %q", data, tt.want)
			}
		})
	}
}

// testdata/limits.7z holds empty.txt (0 bytes), at-limit.txt (maxFileSize bytes of "a"),
// over-limit.txt (maxFileSize+1 bytes of "b") and zeros-1mb.bin (1MB of zeros). The whole
// archive is 482 bytes, so the limit has to apply to the decompressed size.
func TestArchive_ReadFileSizeLimit(t *testing.T) {
	t.Parallel()

	archivePath := filepath.Join("testdata", "limits.7z")

	tests := []struct {
		name     string
		filePath string
		want     string
		tooLarge bool
	}{
		{name: "empty file", filePath: "empty.txt", want: ""},
		{name: "exactly the limit", filePath: "at-limit.txt", want: strings.Repeat("a", maxFileSize)},
		{name: "one byte over the limit", filePath: "over-limit.txt", tooLarge: true},
		{name: "1MB of zeros", filePath: "zeros-1mb.bin", tooLarge: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := (&Archive{}).ReadFile(archivePath, tt.filePath)
			if tt.tooLarge {
				if !errors.Is(err, ErrFileContentExceedsSizeLimit) {
					t.Fatalf("ReadFile() returned %d bytes, error = %v, want %v", len(data), err, ErrFileContentExceedsSizeLimit)
				}

				if data != nil {
					t.Errorf("ReadFile() returned %d bytes with the error, want nil", len(data))
				}

				return
			}

			if err != nil {
				t.Fatalf("ReadFile() error = %v", err)
			}

			if string(data) != tt.want {
				t.Errorf("ReadFile() returned %d bytes, want %d", len(data), len(tt.want))
			}
		})
	}
}
