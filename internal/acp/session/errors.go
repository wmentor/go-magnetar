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

// ErrInvalidSessionID is returned when LoadSession receives a session ID that is not a canonical UUID.
var ErrInvalidSessionID = errors.New("acp/session: invalid session id")

// ErrSessionExists is returned when LoadSession is called with an ID already registered in the manager.
var ErrSessionExists = errors.New("acp/session: session already exists")

// ErrSessionNotFound is returned when LoadSession cannot find a persisted session file.
var ErrSessionNotFound = errors.New("acp/session: persisted session not found")

// ErrSessionCwdMismatch is returned when the requested cwd does not match the cwd stored in the session file.
var ErrSessionCwdMismatch = errors.New("acp/session: session cwd mismatch")

// ErrNoStore is returned when LoadSession is called on a Manager created without a persistence store.
var ErrNoStore = errors.New("acp/session: persistence store not configured")

// ErrUnsupportedVersion is returned when a persisted session envelope has a format version this build cannot read.
var ErrUnsupportedVersion = errors.New("acp/session: unsupported session format version")

// ErrInvalidSessionData is returned when a persisted session payload is structurally invalid (e.g. an envelope without messages).
var ErrInvalidSessionData = errors.New("acp/session: invalid session payload")

// ErrSessionBusy is returned when CloseSession or DeleteSession targets a session with an in-flight prompt.
var ErrSessionBusy = errors.New("acp/session: session busy")
