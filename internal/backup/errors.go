package backup

import "github.com/pkg/errors"

var (
	// ErrNoConfig is returned when a config directory or an archive has no config.yml at its top level.
	ErrNoConfig = errors.New("config.yml not found")

	// ErrInvalidPath is returned when an archive entry has an absolute path or one that leaves the config directory.
	ErrInvalidPath = errors.New("invalid path")

	// ErrUnsupportedType is returned when an archive entry is a link or a special file.
	ErrUnsupportedType = errors.New("not a regular file or directory")

	// ErrDuplicatePath is returned when two archive entries need the same path.
	ErrDuplicatePath = errors.New("path is used by another entry")

	// ErrTypeMismatch is returned when a path is a file in the archive and a directory on disk, or the reverse.
	ErrTypeMismatch = errors.New("already exists with a different type")
)
