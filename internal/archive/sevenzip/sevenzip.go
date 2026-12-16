package sevenzip

import (
	"io"
	"path"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/archive"
)

// maxFileSize is the largest file ReadFile returns from a 7zip archive (128KB),
// so a single file cannot overwhelm the agent's context window.
const maxFileSize = 128 * 1024

func init() {
	archive.Register(&Archive{}, []string{".7z"}, []string{"application/x-7z-compressed"})
}

// Archive implements archive.Archive for 7zip files.
type Archive struct{}

// List returns information about all files in a 7zip archive.
func (a *Archive) List(filename string) ([]archive.FileInfo, error) {
	r, err := sevenzip.OpenReader(filename)
	if err != nil {
		return nil, errors.Wrap(err, "failed to open 7zip archive")
	}
	defer r.Close()

	files := make([]archive.FileInfo, 0, len(r.File))
	for _, f := range r.File {
		files = append(files, archive.FileInfo{
			Name:    f.Name,
			Size:    int64(f.UncompressedSize),
			IsDir:   f.FileInfo().IsDir(),
			ModTime: f.Modified,
		})
	}

	return files, nil
}

// ReadFile reads the entire contents of a file in a 7zip archive.
// Files larger than maxFileSize once decompressed are refused with an error.
func (a *Archive) ReadFile(archivePath, filePath string) ([]byte, error) {
	r, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return nil, errors.Wrap(err, "failed to open 7zip archive")
	}
	defer r.Close()

	f := findFile(r.File, filePath)
	if f == nil {
		return nil, archive.ErrFileNotFound
	}

	rc, err := f.Open()
	if err != nil {
		return nil, errors.Wrap(err, "failed to open file in archive")
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, maxFileSize+1))
	if err != nil {
		return nil, errors.Wrap(err, "failed to read file from archive")
	}
	if int64(len(data)) > maxFileSize {
		return nil, ErrFileContentExceedsSizeLimit
	}

	return data, nil
}

func findFile(files []*sevenzip.File, target string) *sevenzip.File {
	target = path.Clean(target)

	for _, f := range files {
		if path.Clean(f.Name) == target {
			return f
		}
	}

	lowerTarget := strings.ToLower(target)
	for _, f := range files {
		if strings.ToLower(path.Clean(f.Name)) == lowerTarget {
			return f
		}
	}

	return nil
}
