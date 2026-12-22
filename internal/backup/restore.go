package backup

import (
	"archive/zip"
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// dirMode is the minimum mode of restored directories, so that files can be
// written into them.
const dirMode = 0o700

// entry is an archive member that passed the checks.
type entry struct {
	file *zip.File
	path string // relative to the config directory
	dir  bool
}

// Restore extracts an archive made by Create into configDir, which is created
// if it doesn't exist. The archive and the destination are checked before
// anything is written. Existing files are overwritten after a warning, and
// files that aren't in the archive are kept.
func Restore(configDir, archive string, p printer.Printer) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return errors.Wrapf(err, "archive %s", archive)
	}
	defer r.Close()

	entries, err := checkArchive(r.File)
	if err != nil {
		return errors.Wrapf(err, "archive %s", archive)
	}

	if err := os.MkdirAll(configDir, dirMode); err != nil {
		return errors.Wrap(err, "create config directory")
	}

	root, err := os.OpenRoot(configDir)
	if err != nil {
		return errors.Wrap(err, "open config directory")
	}
	defer root.Close()

	existing, err := checkDestination(root, entries)
	if err != nil {
		return errors.Wrapf(err, "config directory %s", configDir)
	}

	if len(existing) > 0 {
		p.Warn(fmt.Sprintf("restore overwrites existing files in %s (%d):\n  %s",
			configDir, len(existing), strings.Join(existing, "\n  ")))
	}

	for _, e := range entries {
		if err := extract(root, e); err != nil {
			return errors.Wrapf(err, "incomplete restore, stopped at %s", e.path)
		}
	}

	return nil
}

// checkArchive returns the archive members with their destination paths. It
// reads every file to the end, which verifies its size and checksum.
func checkArchive(files []*zip.File) ([]entry, error) {
	entries := make([]entry, 0, len(files))
	isDir := make(map[string]bool) // all paths of the archive, including parent directories

	for _, f := range files {
		path, err := filepath.Localize(strings.TrimSuffix(f.Name, "/"))
		if err != nil || path == "." {
			return nil, errors.Wrapf(ErrInvalidPath, "entry %q", f.Name)
		}

		e := entry{file: f, path: path, dir: strings.HasSuffix(f.Name, "/")}

		if !e.dir && !f.Mode().IsRegular() {
			return nil, errors.Wrapf(ErrUnsupportedType, "entry %q", f.Name)
		}

		for path, dir := e.path, e.dir; path != "."; path, dir = filepath.Dir(path), true {
			if usedAsDir, used := isDir[path]; used && (!usedAsDir || !dir) {
				return nil, errors.Wrapf(ErrDuplicatePath, "entry %q", f.Name)
			}

			isDir[path] = dir
		}

		if err := copyEntry(io.Discard, f); err != nil {
			return nil, err
		}

		entries = append(entries, e)
	}

	if dir, ok := isDir[configFile]; !ok || dir {
		return nil, ErrNoConfig
	}

	return entries, nil
}

// checkDestination returns the files that will be overwritten. It fails if an
// entry can't be written, for example because a link leads out of the config
// directory.
func checkDestination(root *os.Root, entries []entry) ([]string, error) {
	var existing []string

	for _, e := range entries {
		info, err := root.Lstat(e.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err == nil && e.dir {
			info, err = root.Stat(e.path)
		}

		if err != nil {
			return nil, err
		}

		if info.IsDir() != e.dir {
			return nil, errors.Wrap(ErrTypeMismatch, e.path)
		}

		if !e.dir {
			existing = append(existing, e.path)
		}
	}

	return existing, nil
}

// extract writes one entry. Files are written under a temporary name and then
// renamed, so a failure keeps the old file and a link is replaced, not followed.
func extract(root *os.Root, e entry) error {
	if e.dir {
		return root.MkdirAll(e.path, e.file.Mode().Perm()|dirMode)
	}

	parent := filepath.Dir(e.path)
	if err := root.MkdirAll(parent, dirMode); err != nil {
		return err
	}

	tmp := filepath.Join(parent, ".restore-"+rand.Text())

	out, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, e.file.Mode().Perm())
	if err != nil {
		return err
	}

	err = copyEntry(out, e.file)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = root.Rename(tmp, e.path)
	}

	if err != nil {
		_ = root.Remove(tmp)
	}

	return err
}

func copyEntry(dst io.Writer, f *zip.File) error {
	src, err := f.Open()
	if err != nil {
		return errors.Wrapf(err, "entry %q", f.Name)
	}
	defer src.Close()

	if _, err := io.Copy(dst, src); err != nil { //nolint:gosec // the user picks the archive, and a size limit could reject a large backup.
		return errors.Wrapf(err, "entry %q", f.Name)
	}

	return nil
}
