package acp

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
)

// defaultListPageSize is the internal page size enforced by session/list,
// per the spec recommendation that agents enforce reasonable page sizes.
const defaultListPageSize = 50

// SessionInfo describes one agent session in a session/list response. It
// uses only plain types so the protocol core stays decoupled from agent
// internals (the backend adapter, e.g. session.Manager.ListSessions, fills
// it in).
//
// SessionID is the canonical UUID of the session. Cwd is the session working
// directory (absolute path; empty only for legacy persisted files without a
// stored cwd — such entries are skipped by the protocol layer, which must
// always report a cwd). Title is an optional human-readable title.
// UpdatedAt is an RFC3339 timestamp of the last session activity.
// Live reports whether the session is currently registered in the backend;
// Busy reports whether a prompt is in flight or queued; Persisted reports
// whether a history file exists (the session can be restored via
// session/load). Live/Busy/Persisted are reported in _meta.
type SessionInfo struct {
	SessionID string
	Cwd       string
	Title     string
	UpdatedAt string
	Live      bool
	Busy      bool
	Persisted bool
}

// SessionLister is an optional SessionBackend extension, following the
// SessionLoader/PermissionBinder pattern. When the backend implements it,
// the server advertises agentCapabilities.sessionCapabilities.list and
// accepts "session/list" requests.
//
// Contract for implementers (e.g. session.Manager):
//   - ListSessions returns the sessions the agent knows about (live and
//     persisted) in a stable order.
//   - The call must be safe concurrently with prompts, loads and closes.
type SessionLister interface {
	ListSessions() ([]SessionInfo, error)
}

// SessionDeleter is an optional SessionBackend extension. When the backend
// implements it, the server advertises
// agentCapabilities.sessionCapabilities.delete and accepts "session/delete"
// requests.
//
// Contract for implementers (e.g. session.Manager):
//   - DeleteSession removes the session from history (listing) and any
//     persisted state. Deleting an unknown or already-deleted session must
//     succeed silently (idempotent), per the ACP spec.
//   - Deleting a session with an in-flight prompt may be refused with an
//     error wrapping ErrSessionBusy.
type SessionDeleter interface {
	DeleteSession(sessionID string) error
}

// SessionTitler is an optional SessionBackend extension. When the backend
// implements it, the server advertises
// agentCapabilities.sessionCapabilities.title={} and accepts
// "session/set_title" requests, per the ACP v1 session titles method.
//
// Contract for implementers (e.g. session.Manager):
//   - SetTitle sets a manual title overriding the auto-generated one; an
//     empty title clears the override.
//   - Unknown sessions return an error wrapping ErrUnknownSession; invalid
//     IDs wrap ErrInvalidSessionID.
type SessionTitler interface {
	SetTitle(sessionID, title string) error
}

// listCursor is the opaque pagination token of session/list. Clients must
// treat it as opaque; internally it carries the sort position after which
// the next page starts.
type listCursor struct {
	UpdatedAt string `json:"u"`
	SessionID string `json:"s"`
}

// encodeCursor encodes the position after item as an opaque base64 token.
func encodeCursor(item sessionListItem) string {
	data, err := json.Marshal(listCursor{UpdatedAt: item.UpdatedAt, SessionID: item.SessionID})
	if err != nil {
		return ""
	}

	return base64.RawURLEncoding.EncodeToString(data)
}

// decodeCursor decodes an opaque cursor token. Invalid tokens yield an
// error the handler maps to -32602, per the spec recommendation.
func decodeCursor(token string) (listCursor, error) {
	data, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return listCursor{}, fmt.Errorf("decode cursor: %w", err)
	}

	var c listCursor
	if err := json.Unmarshal(data, &c); err != nil {
		return listCursor{}, fmt.Errorf("decode cursor payload: %w", err)
	}

	if c.SessionID == "" {
		return listCursor{}, errors.New("cursor has no session id")
	}

	return c, nil
}

// listLess orders sessions by last activity, most recent first; sessions
// without a timestamp sort last, ties are broken by session ID.
func listLess(a, b sessionListItem) bool {
	if a.UpdatedAt != b.UpdatedAt {
		if a.UpdatedAt == "" {
			return false
		}
		if b.UpdatedAt == "" {
			return true
		}

		return a.UpdatedAt > b.UpdatedAt
	}

	return a.SessionID < b.SessionID
}

// handleSessionList implements the ACP session/list method: it returns the
// sessions the backend knows about, most recently updated first, optionally
// filtered by cwd, with opaque-cursor pagination.
func (s *server) handleSessionList(raw json.RawMessage) (any, *rpcError) {
	lister, ok := s.backend.(SessionLister)
	if !ok {
		return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: session/list"}
	}

	var params sessionListParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, invalidParams(err)
		}
	}

	filterCwd := ""
	if params.Cwd != "" {
		if !filepath.IsAbs(params.Cwd) {
			return nil, invalidParams(errors.New("cwd must be an absolute path"))
		}

		abs, err := filepath.Abs(params.Cwd)
		if err != nil {
			return nil, invalidParams(fmt.Errorf("resolve cwd: %w", err))
		}

		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, invalidParams(fmt.Errorf("resolve cwd symlinks: %w", err))
		}

		filterCwd = resolved
	}

	var after *listCursor
	if params.Cursor != "" {
		c, err := decodeCursor(params.Cursor)
		if err != nil {
			return nil, invalidParams(err)
		}

		after = &c
	}

	infos, err := lister.ListSessions()
	if err != nil {
		return nil, internalError(fmt.Errorf("list sessions failed: %w", err))
	}

	items := make([]sessionListItem, 0, len(infos))

	for _, info := range infos {
		// The spec requires cwd on every entry; legacy persisted files
		// without a stored cwd cannot be represented and are skipped.
		if info.Cwd == "" {
			continue
		}

		if filterCwd != "" && info.Cwd != filterCwd {
			continue
		}

		items = append(items, sessionListItem{
			SessionID: info.SessionID,
			Cwd:       info.Cwd,
			Title:     info.Title,
			UpdatedAt: info.UpdatedAt,
			Meta: map[string]any{
				"live":      info.Live,
				"busy":      info.Busy,
				"persisted": info.Persisted,
			},
		})
	}

	sort.Slice(items, func(i, j int) bool { return listLess(items[i], items[j]) })

	// Cursor pagination: skip everything up to and including the cursor
	// position in the sorted order.
	start := 0
	if after != nil {
		pos := sessionListItem{SessionID: after.SessionID, UpdatedAt: after.UpdatedAt}
		start = sort.Search(len(items), func(i int) bool { return listLess(pos, items[i]) })
	}

	page := items[start:]

	nextCursor := ""
	if len(page) > defaultListPageSize {
		page = page[:defaultListPageSize]
		nextCursor = encodeCursor(page[len(page)-1])
	}

	return &sessionListResult{Sessions: page, NextCursor: nextCursor}, nil
}

// handleSessionDelete implements the ACP session/delete method: it removes
// the session from the backend's history (and persisted state) and drops
// the protocol-layer registration. Deleting an unknown or already-deleted
// session succeeds silently, per the spec.
func (s *server) handleSessionDelete(raw json.RawMessage) (any, *rpcError) {
	deleter, ok := s.backend.(SessionDeleter)
	if !ok {
		return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: session/delete"}
	}

	var params sessionDeleteParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	if params.SessionID == "" {
		return nil, invalidParams(errors.New("sessionId is required"))
	}

	if err := deleter.DeleteSession(params.SessionID); err != nil {
		if errors.Is(err, ErrSessionBusy) || errors.Is(err, ErrInvalidSessionID) {
			return nil, invalidParams(fmt.Errorf("delete session failed: %w", err))
		}

		return nil, internalError(fmt.Errorf("delete session failed: %w", err))
	}

	// Drop the protocol-layer guard registration so fs/* and prompts on
	// the deleted ID are rejected as unknown. Close is idempotent.
	s.sessions.Close(params.SessionID)

	return struct{}{}, nil
}

// handleSessionSetTitle implements the ACP session/set_title method: it
// sets a manual session title overriding the auto-generated one and
// announces the change as a session_info_update notification.
func (s *server) handleSessionSetTitle(raw json.RawMessage) (any, *rpcError) {
	titler, ok := s.backend.(SessionTitler)
	if !ok {
		return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: session/set_title"}
	}

	var params sessionSetTitleParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, invalidParams(err)
	}

	if params.SessionID == "" {
		return nil, invalidParams(errors.New("sessionId is required"))
	}

	if err := titler.SetTitle(params.SessionID, params.Title); err != nil {
		if errors.Is(err, ErrUnknownSession) || errors.Is(err, ErrInvalidSessionID) {
			return nil, invalidParams(fmt.Errorf("set title failed: %w", err))
		}

		return nil, internalError(fmt.Errorf("set title failed: %w", err))
	}

	// Announce the change so clients update their session lists without
	// polling. An empty title clears the override; the effective title may
	// fall back to the auto one, which the next session/list reflects.
	s.sendUpdate(params.SessionID, NotifyEvent{Kind: KindSessionInfoUpdate, Title: params.Title})

	return struct{}{}, nil
}
