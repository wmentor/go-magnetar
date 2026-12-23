package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sashabaranov/go-openai"
)

const (
	// sessionsDirName is the subdirectory of the config directory holding
	// persisted ACP sessions. It lives outside any session cwd sandbox.
	sessionsDirName = "acp-sessions"

	// storeVersion is the on-disk envelope format version.
	storeVersion = 1

	// sessionFileMode restricts persisted history to the owning user.
	sessionFileMode os.FileMode = 0o600

	// sessionsDirMode restricts the sessions directory to the owning user.
	sessionsDirMode os.FileMode = 0o700
)

// sessionEnvelope is the versioned on-disk format of a persisted session.
// Files produced by the /session.save chat command are bare JSON arrays of
// messages; parseSessionData accepts both formats.
type sessionEnvelope struct {
	Version  int                            `json:"version"`
	Cwd      string                         `json:"cwd"`
	Messages []openai.ChatCompletionMessage `json:"messages"`
}

// store persists session message histories under a fixed directory.
// The directory is derived from the config directory and is never inside a
// session cwd sandbox.
type store struct {
	dir string
}

// newStore creates a store rooted at dir. The directory is created lazily on
// the first save.
func newStore(dir string) *store {
	return &store{dir: dir}
}

// path returns the file path for the given session ID. Callers must validate
// the ID as a canonical UUID before calling path so it cannot escape dir.
func (st *store) path(sessionID string) string {
	return filepath.Join(st.dir, sessionID+".json")
}

// save atomically persists the session history: the payload is written to a
// temporary file in the same directory and renamed over the target, so a
// crash or write failure never corrupts an existing file.
func (st *store) save(sessionID, cwd string, msgs []openai.ChatCompletionMessage) error {
	data, err := json.MarshalIndent(sessionEnvelope{
		Version:  storeVersion,
		Cwd:      cwd,
		Messages: msgs,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("acp/session: marshal session %q: %w", sessionID, err)
	}

	if err := os.MkdirAll(st.dir, sessionsDirMode); err != nil {
		return fmt.Errorf("acp/session: create sessions dir %q: %w", st.dir, err)
	}

	tmp, err := os.CreateTemp(st.dir, sessionID+".tmp-*")
	if err != nil {
		return fmt.Errorf("acp/session: create temp file for session %q: %w", sessionID, err)
	}
	tmpName := tmp.Name()

	// Best-effort cleanup: on any failure below the temp file is removed so
	// no partial payload is left behind.
	defer func() { _ = os.Remove(tmpName) }()

	if err := tmp.Chmod(sessionFileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("acp/session: chmod temp file for session %q: %w", sessionID, err)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("acp/session: write session %q: %w", sessionID, err)
	}

	// Flush to disk before the rename so a crash cannot leave a renamed
	// file with unflushed contents.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("acp/session: sync temp file for session %q: %w", sessionID, err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("acp/session: close temp file for session %q: %w", sessionID, err)
	}

	if err := os.Rename(tmpName, st.path(sessionID)); err != nil {
		return fmt.Errorf("acp/session: rename session file %q: %w", sessionID, err)
	}

	return nil
}

// load reads the persisted history for sessionID. It returns the messages
// and the stored cwd (empty for legacy bare-array files produced by
// /session.save). A missing file maps to ErrSessionNotFound.
func (st *store) load(sessionID string) ([]openai.ChatCompletionMessage, string, error) {
	data, err := os.ReadFile(st.path(sessionID))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, "", fmt.Errorf("acp/session: load session %q: %w", sessionID, ErrSessionNotFound)
		}
		return nil, "", fmt.Errorf("acp/session: read session %q: %w", sessionID, err)
	}

	msgs, cwd, err := parseSessionData(data)
	if err != nil {
		return nil, "", fmt.Errorf("acp/session: parse session %q: %w", sessionID, err)
	}

	return msgs, cwd, nil
}

// parseSessionData decodes a persisted session payload. It accepts the
// versioned envelope object and, for backward compatibility with
// /session.save, a bare JSON array of chat messages. Envelope files are
// validated strictly: the version must match storeVersion and the messages
// field must be present (a null messages array is rejected instead of being
// misinterpreted as a legacy bare array).
func parseSessionData(data []byte) ([]openai.ChatCompletionMessage, string, error) {
	trimmed := bytes.TrimSpace(data)

	if len(trimmed) > 0 && trimmed[0] == '{' {
		var env sessionEnvelope
		if err := json.Unmarshal(trimmed, &env); err != nil {
			return nil, "", fmt.Errorf("acp/session: decode session envelope: %w", err)
		}
		if env.Version != storeVersion {
			return nil, "", fmt.Errorf("acp/session: unsupported session format version %d (want %d): %w",
				env.Version, storeVersion, ErrUnsupportedVersion)
		}
		if env.Messages == nil {
			return nil, "", fmt.Errorf("acp/session: session envelope has no messages: %w", ErrInvalidSessionData)
		}
		return env.Messages, env.Cwd, nil
	}

	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, "", fmt.Errorf("acp/session: session payload is neither an envelope nor a message array: %w",
			ErrInvalidSessionData)
	}

	var msgs []openai.ChatCompletionMessage
	if err := json.Unmarshal(trimmed, &msgs); err != nil {
		return nil, "", fmt.Errorf("acp/session: decode session payload: %w", err)
	}

	return msgs, "", nil
}
