// Package acp implements a transport-agnostic ACP (Agent Client Protocol)
// server speaking JSON-RPC 2.0 over newline-delimited JSON.
package acp

import "errors"

// ErrNilBackend is returned when Serve is called without a session backend.
var ErrNilBackend = errors.New("acp: nil session backend")

// ErrNilStream is returned when Serve is called with a nil input or output stream.
var ErrNilStream = errors.New("acp: nil input or output stream")

// ErrInvalidParams is returned when request parameters are missing or malformed.
var ErrInvalidParams = errors.New("acp: invalid params")

// ErrUnknownSession is returned when a request references a session that was not created via session/new.
var ErrUnknownSession = errors.New("acp: unknown session")

// ErrPathOutsideCwd is returned when a filesystem request targets a path outside the session working directory.
var ErrPathOutsideCwd = errors.New("acp: path outside session cwd")

// ErrInvalidSessionID is returned when session/load receives a session ID that is not a canonical UUID.
var ErrInvalidSessionID = errors.New("acp: invalid session id")

// ErrSessionBusy is returned when session/load targets a session that is already registered on this connection.
var ErrSessionBusy = errors.New("acp: session already loaded")

// ErrAuthRequired is reported (as the ACP AUTH_REQUIRED error, code -32000)
// when session creation is attempted while the backend requires
// authentication. The error data carries the available auth methods.
var ErrAuthRequired = errors.New("acp: authentication required")
