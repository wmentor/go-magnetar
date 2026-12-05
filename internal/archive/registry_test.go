package archive

import (
	"errors"
	"testing"
)

type registryTestArchive struct {
	name string
}

func (a *registryTestArchive) List(string) ([]FileInfo, error) {
	return nil, nil
}

func (a *registryTestArchive) ReadFile(string, string) ([]byte, error) {
	return nil, nil
}

func isolateArchiveRegistry(t *testing.T) {
	t.Helper()

	// These tests replace the package-level registry, so they cannot run in
	// parallel with each other or with the existing registry tests.
	originalArchives := archives
	archives = make(map[string]Archive)
	t.Cleanup(func() {
		archives = originalArchives
	})
}

func TestGetArchiveForPathSupportedExtensions(t *testing.T) {
	isolateArchiveRegistry(t)

	tarArchive := &registryTestArchive{name: "tar"}
	zipArchive := &registryTestArchive{name: "zip"}
	Register(tarArchive, []string{".tar", ".tar.gz", ".tgz", ".tar.bz2", ".tbz2"}, nil)
	Register(zipArchive, []string{".zip"}, nil)

	tests := []struct {
		name          string
		filename      string
		wantArchive   Archive
		wantExtension string
	}{
		{name: "tar filename", filename: "archive.tar", wantArchive: tarArchive, wantExtension: ".tar"},
		{name: "tar gzip filename", filename: "archive.tar.gz", wantArchive: tarArchive, wantExtension: ".tar.gz"},
		{name: "tgz filename", filename: "archive.tgz", wantArchive: tarArchive, wantExtension: ".tgz"},
		{name: "tar bzip2 filename", filename: "archive.tar.bz2", wantArchive: tarArchive, wantExtension: ".tar.bz2"},
		{name: "tbz2 filename", filename: "archive.tbz2", wantArchive: tarArchive, wantExtension: ".tbz2"},
		{name: "zip filename", filename: "archive.zip", wantArchive: zipArchive, wantExtension: ".zip"},
		{name: "full path", filename: "/home/user/archive.tar.gz", wantArchive: tarArchive, wantExtension: ".tar.gz"},
		{name: "relative path", filename: "./archive.zip", wantArchive: zipArchive, wantExtension: ".zip"},
		{name: "multiple dots before extension", filename: "archive.v2.final.tar.gz", wantArchive: tarArchive, wantExtension: ".tar.gz"},
		{name: "uppercase tar", filename: "ARCHIVE.TAR", wantArchive: tarArchive, wantExtension: ".tar"},
		{name: "uppercase zip", filename: "ARCHIVE.ZIP", wantArchive: zipArchive, wantExtension: ".zip"},
		{name: "mixed case compound extension", filename: "Archive.Tar.Gz", wantArchive: tarArchive, wantExtension: ".tar.gz"},
		{name: "unsupported extension", filename: "archive.rar"},
		{name: "multiple dots after compound extension", filename: "archive.tar.gz.bak"},
		{name: "no extension", filename: "README"},
		{name: "empty path", filename: ""},
		{name: "only dots", filename: "..."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotArchive, gotExtension, err := GetArchiveForPath(tc.filename)
			if tc.wantExtension == "" {
				if !errors.Is(err, ErrArchiveNotFound) {
					t.Fatalf("GetArchiveForPath(%q) error = %v, want %v", tc.filename, err, ErrArchiveNotFound)
				}
				if gotArchive != nil {
					t.Errorf("GetArchiveForPath(%q) archive = %#v, want nil", tc.filename, gotArchive)
				}
				if gotExtension != "" {
					t.Errorf("GetArchiveForPath(%q) extension = %q, want empty", tc.filename, gotExtension)
				}
				return
			}

			if err != nil {
				t.Fatalf("GetArchiveForPath(%q) unexpected error = %v", tc.filename, err)
			}
			if gotArchive != tc.wantArchive {
				t.Errorf("GetArchiveForPath(%q) archive = %#v, want %#v", tc.filename, gotArchive, tc.wantArchive)
			}
			if gotExtension != tc.wantExtension {
				t.Errorf("GetArchiveForPath(%q) extension = %q, want %q", tc.filename, gotExtension, tc.wantExtension)
			}
		})
	}
}

func TestGetArchiveForPathPrefersCompoundExtension(t *testing.T) {
	isolateArchiveRegistry(t)

	tarArchive := &registryTestArchive{name: "tar"}
	gzipArchive := &registryTestArchive{name: "gzip"}
	bzip2Archive := &registryTestArchive{name: "bzip2"}
	Register(tarArchive, []string{".tar.gz", ".tar.bz2"}, nil)
	Register(gzipArchive, []string{".gz"}, nil)
	Register(bzip2Archive, []string{".bz2"}, nil)

	tests := []struct {
		name          string
		filename      string
		wantArchive   Archive
		wantExtension string
	}{
		{name: "tar.gz beats gz", filename: "archive.tar.gz", wantArchive: tarArchive, wantExtension: ".tar.gz"},
		{name: "tar.bz2 beats bz2", filename: "archive.tar.bz2", wantArchive: tarArchive, wantExtension: ".tar.bz2"},
		{name: "gz remains usable", filename: "archive.gz", wantArchive: gzipArchive, wantExtension: ".gz"},
		{name: "bz2 remains usable", filename: "archive.bz2", wantArchive: bzip2Archive, wantExtension: ".bz2"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotArchive, gotExtension, err := GetArchiveForPath(tc.filename)
			if err != nil {
				t.Fatalf("GetArchiveForPath(%q) unexpected error = %v", tc.filename, err)
			}
			if gotArchive != tc.wantArchive {
				t.Errorf("GetArchiveForPath(%q) archive = %#v, want %#v", tc.filename, gotArchive, tc.wantArchive)
			}
			if gotExtension != tc.wantExtension {
				t.Errorf("GetArchiveForPath(%q) extension = %q, want %q", tc.filename, gotExtension, tc.wantExtension)
			}
		})
	}
}
