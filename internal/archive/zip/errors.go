package zip

import "github.com/pkg/errors"

// ErrFileContentExceedsSizeLimit is returned when a ZIP entry is larger than
// the maximum size supported by ReadFile.
var ErrFileContentExceedsSizeLimit = errors.New("file content exceeds size limit")
