// Package backup saves the config directory to a ZIP archive and restores it from one.
package backup

import (
	"archive/zip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/printer"
)

const configFile = "config.yml"

// Create writes a ZIP archive of configDir to target and returns the absolute
// path of the archive. An empty target means a timestamped file in the current
// directory. An existing file is never overwritten, and a failed backup leaves
// no file behind.
func Create(configDir, target string, p printer.Printer) (string, error) {
	if _, err := os.Stat(filepath.Join(configDir, configFile)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = ErrNoConfig
		}

		return "", errors.Wrapf(err, "config directory %s", configDir)
	}

	if target == "" {
		target = "go-magnetar-backup-" + time.Now().Format("2006-01-02-15-04-05") + ".zip"
	}

	target, err := filepath.Abs(target)
	if err != nil {
		return "", errors.Wrap(err, "resolve archive path")
	}

	// The config directory can hold API keys, so only the owner gets access.
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", errors.Wrap(err, "create archive")
	}

	err = writeArchive(out, configDir, p)
	if closeErr := out.Close(); err == nil {
		err = errors.Wrap(closeErr, "close archive")
	}

	if err != nil {
		_ = os.Remove(target)

		return "", err
	}

	return target, nil
}

// writeArchive stores the content of configDir in out. Links to files are
// stored as the files they point to. Links to directories, broken links and
// special files are skipped with a warning.
func writeArchive(out *os.File, configDir string, p printer.Printer) error {
	self, err := out.Stat()
	if err != nil {
		return errors.Wrap(err, "stat archive")
	}

	zw := zip.NewWriter(out)
	fsys := os.DirFS(configDir)

	err = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}

		info, err := fs.Stat(fsys, name)
		if err != nil && d.Type() != fs.ModeSymlink {
			return err
		}

		if err != nil || (!d.IsDir() && !info.Mode().IsRegular()) {
			p.Warn("backup skips a link or special file", "path", name)

			return nil //nolint:nilerr // a link that can't be followed is skipped.
		}

		if os.SameFile(info, self) {
			return nil
		}

		return addEntry(zw, fsys, name, info)
	})
	if err != nil {
		return errors.Wrap(err, "back up config directory")
	}

	return errors.Wrap(zw.Close(), "finish archive")
}

func addEntry(zw *zip.Writer, fsys fs.FS, name string, info fs.FileInfo) error {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}

	header.Name = name
	header.Method = zip.Deflate

	if info.IsDir() {
		header.Name += "/"
	}

	w, err := zw.CreateHeader(header)
	if err != nil || info.IsDir() {
		return err
	}

	src, err := fsys.Open(name)
	if err != nil {
		return err
	}
	defer src.Close()

	_, err = io.Copy(w, src)

	return err
}
