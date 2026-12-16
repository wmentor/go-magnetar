package tar

import (
	"archive/tar"
	"compress/bzip2"
	"compress/gzip"
	"io"
	"os"
	"path"
	"strings"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/archive"
)

const maxFileSize = 128 * 1024

func init() {
	// Register the TAR archive handler
	archive.Register(
		&Archive{},
		[]string{".tar", ".tar.gz", ".tgz", ".tar.bz2", ".tbz2"},
		[]string{"application/x-tar", "application/gzip", "application/x-gzip", "application/x-bzip2"},
	)
}

// Archive implements the archive.Archive interface for TAR and compressed TAR files.
type Archive struct{}

// List returns information about all files in the TAR archive.
func (a *Archive) List(filename string) ([]archive.FileInfo, error) {
	tr, closeFn, err := openTarReader(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = closeFn() }()

	files := make([]archive.FileInfo, 0)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.Wrap(err, "failed to read tar header")
		}

		files = append(files, archive.FileInfo{
			Name:    hdr.Name,
			Size:    hdr.Size,
			IsDir:   hdr.Typeflag == tar.TypeDir,
			ModTime: hdr.ModTime,
		})
	}

	return files, nil
}

// ReadFile reads the entire contents of a file within the TAR archive.
func (a *Archive) ReadFile(archivePath, filePath string) ([]byte, error) {
	target := path.Clean(filePath)

	data, err := readTarEntry(archivePath, target, false)
	if err == nil || !errors.Is(err, archive.ErrFileNotFound) {
		return data, err
	}

	return readTarEntry(archivePath, target, true)
}

func readTarEntry(archivePath, target string, caseInsensitive bool) ([]byte, error) {
	tr, closeFn, err := openTarReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = closeFn() }()

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.Wrap(err, "failed to read tar header")
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}

		cleaned := path.Clean(hdr.Name)
		matched := cleaned == target
		if caseInsensitive {
			matched = strings.EqualFold(cleaned, target)
		}
		if !matched {
			continue
		}

		data, err := io.ReadAll(io.LimitReader(tr, maxFileSize+1))
		if err != nil {
			return nil, errors.Wrap(err, "failed to read file from archive")
		}
		if int64(len(data)) > maxFileSize {
			return nil, ErrFileContentExceedsSizeLimit
		}
		return data, nil
	}

	return nil, archive.ErrFileNotFound
}

func openTarReader(filename string) (*tar.Reader, func() error, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, nil, errors.Wrap(err, "failed to open tar archive")
	}

	lower := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		gz, err := gzip.NewReader(f)
		if err != nil {
			_ = f.Close()
			return nil, nil, errors.Wrap(err, "failed to open gzip tar archive")
		}
		closeFn := func() error {
			gzErr := gz.Close()
			fErr := f.Close()
			if gzErr != nil {
				return gzErr
			}
			return fErr
		}
		return tar.NewReader(gz), closeFn, nil

	case strings.HasSuffix(lower, ".tar.bz2") || strings.HasSuffix(lower, ".tbz2"):
		return tar.NewReader(bzip2.NewReader(f)), f.Close, nil

	default:
		return tar.NewReader(f), f.Close, nil
	}
}
