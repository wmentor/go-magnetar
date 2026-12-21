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
