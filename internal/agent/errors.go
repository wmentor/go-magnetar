package agent

import "errors"

const (
	LoopToolResponse = "error: DO NOT call this tool again with the same parameters. This is a duplicate request. Proceed to the next step."
)

// ErrInfiniteLoop is returned when a subagent detects an infinite loop.
var ErrInfiniteLoop = errors.New("infinite loop detected")
