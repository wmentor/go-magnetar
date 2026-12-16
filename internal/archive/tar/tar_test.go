package tar

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/archive"
)

func TestArchive_Registration(t *testing.T) {
	for _, ext := range []string{".tar", ".tar.gz", ".tgz", ".tar.bz2", ".tbz2"} {
		if _, err := archive.GetArchive(ext); err != nil {
			t.Errorf("GetArchive(%q) error = %v", ext, err)
		}
	}

	for _, name := range []string{"bundle.tar", "bundle.tar.gz", "bundle.tgz", "bundle.tar.bz2", "bundle.tbz2"} {
		if _, _, err := archive.GetArchiveForPath(name); err != nil {
			t.Errorf("GetArchiveForPath(%q) error = %v", name, err)
		}
	}

	for _, mime := range []string{"application/x-tar", "application/gzip", "application/x-gzip", "application/x-bzip2"} {
		if _, err := archive.GetArchiveByMIME(mime); err != nil {
			t.Errorf("GetArchiveByMIME(%q) error = %v", mime, err)
		}
	}
}

func TestArchive_ListAndReadFile(t *testing.T) {
	t.Parallel()

	entries := map[string]string{
		"file1.txt":         "Hello, World!",
		"dir/file2.txt":     "Nested file content",
		"dir/sub/file3.txt": "Deeply nested file",
	}

	for _, tc := range []struct {
		name     string
		filename string
		gzipped  bool
	}{
		{name: "plain tar", filename: "test.tar", gzipped: false},
		{name: "tar.gz", filename: "test.tar.gz", gzipped: true},
		{name: "tgz", filename: "test.tgz", gzipped: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			archivePath := filepath.Join(t.TempDir(), tc.filename)
			createTestTar(t, archivePath, entries, tc.gzipped)

			a := &Archive{}
			files, err := a.List(archivePath)
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			if len(files) != len(entries) {
				t.Fatalf("List() returned %d files, want %d", len(files), len(entries))
			}

			for name, wantContent := range entries {
				data, err := a.ReadFile(archivePath, name)
				if err != nil {
					t.Fatalf("ReadFile(%q) error = %v", name, err)
				}
				if string(data) != wantContent {
					t.Errorf("ReadFile(%q) = %q, want %q", name, string(data), wantContent)
				}
			}

			// Case-insensitive fallback
			data, err := a.ReadFile(archivePath, "DIR/FILE2.TXT")
			if err != nil {
				t.Fatalf("ReadFile(case-insensitive) error = %v", err)
			}
			if string(data) != entries["dir/file2.txt"] {
				t.Errorf("ReadFile(case-insensitive) = %q, want %q", string(data), entries["dir/file2.txt"])
			}

			// Missing file
			_, err = a.ReadFile(archivePath, "missing.txt")
			if !errors.Is(err, archive.ErrFileNotFound) {
				t.Errorf("ReadFile(missing) error = %v, want %v", err, archive.ErrFileNotFound)
			}
		})
	}
}

func TestArchive_ReadFileSizeLimit(t *testing.T) {
	t.Parallel()

	archivePath := filepath.Join(t.TempDir(), "limits.tar")
	createTestTar(t, archivePath, map[string]string{
		"at-limit.txt":   strings.Repeat("a", maxFileSize),
		"over-limit.txt": strings.Repeat("b", maxFileSize+1),
	}, false)

	a := &Archive{}
	data, err := a.ReadFile(archivePath, "at-limit.txt")
	if err != nil {
		t.Fatalf("ReadFile(at-limit) error = %v", err)
	}
	if len(data) != maxFileSize {
		t.Fatalf("ReadFile(at-limit) returned %d bytes, want %d", len(data), maxFileSize)
	}

	data, err = a.ReadFile(archivePath, "over-limit.txt")
	if !errors.Is(err, ErrFileContentExceedsSizeLimit) {
		t.Fatalf("ReadFile(over-limit) error = %v, want %v", err, ErrFileContentExceedsSizeLimit)
	}
	if data != nil {
		t.Fatalf("ReadFile(over-limit) returned %d bytes, want nil", len(data))
	}
}

func TestArchive_EmptyList(t *testing.T) {
	t.Parallel()

	archivePath := filepath.Join(t.TempDir(), "empty.tar")
	createTestTar(t, archivePath, nil, false)

	a := &Archive{}
	files, err := a.List(archivePath)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if files == nil {
		t.Fatal("List() returned nil slice, want non-nil empty slice")
	}
	if len(files) != 0 {
		t.Fatalf("List() returned %d files, want 0", len(files))
	}
}

func TestArchive_NonExistentFile(t *testing.T) {
	t.Parallel()

	a := &Archive{}
	missing := filepath.Join(t.TempDir(), "does-not-exist.tar")

	if _, err := a.List(missing); err == nil {
		t.Error("List() expected error for non-existent file, got nil")
	}
	if _, err := a.ReadFile(missing, "file.txt"); err == nil {
		t.Error("ReadFile() expected error for non-existent file, got nil")
	}
}

func createTestTar(t *testing.T, archivePath string, files map[string]string, gzipped bool) {
	t.Helper()

	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("failed to create tar file: %v", err)
	}
	defer f.Close()

	var tw *tar.Writer
	if gzipped {
		gz := gzip.NewWriter(f)
		defer gz.Close()
		tw = tar.NewWriter(gz)
	} else {
		tw = tar.NewWriter(f)
	}
	defer tw.Close()

	now := time.Now().Truncate(time.Second)
	for name, content := range files {
		hdr := &tar.Header{
			Name:    name,
			Mode:    0o644,
			Size:    int64(len(content)),
			ModTime: now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("WriteHeader(%q) error = %v", name, err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("Write(%q) error = %v", name, err)
		}
	}
}
