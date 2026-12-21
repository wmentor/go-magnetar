// Package session implements the ACP session manager bridging the chat agent
// to a plain-typed backend interface. It manages multiple concurrent sessions,
// each owning one chat agent instance, streams agent output to a notify
// callback and supports cancellation. The package does not depend on the ACP
// protocol core (internal/acp) and is independently compilable and testable.
package session

import "errors"

// ErrUnknownSession is returned when a prompt references a session that was not created via NewSession.
var ErrUnknownSession = errors.New("acp/session: unknown session")

// ErrNilState is returned when NewSession is called on a Manager without plugin state.
var ErrNilState = errors.New("acp/session: nil plugin state")
