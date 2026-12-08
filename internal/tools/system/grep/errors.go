package grep

import "errors"

// ErrInvalidParams is returned when invalid parameters are provided to the tool.
var ErrInvalidParams = errors.New("invalid params")

// ErrEmptyPattern is returned when an empty search pattern is provided to the tool.
var ErrEmptyPattern = errors.New("pattern is required")
