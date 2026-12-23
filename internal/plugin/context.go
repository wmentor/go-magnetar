package plugin

import "context"

// fileGuardKey is the context key for a per-request FileGuard override.
type fileGuardKey struct{}

// WithFileGuard returns a context carrying guard as the filesystem sandbox
// for this request. Tools resolve the effective guard via State.RootFor,
// which prefers this override over State.Root. It is used by the ACP session
// manager to root each session's agent tools at the session cwd without
// re-initializing plugins per session.
func WithFileGuard(ctx context.Context, guard FileGuard) context.Context {
	return context.WithValue(ctx, fileGuardKey{}, guard)
}

// FileGuardFromContext returns the FileGuard override carried by ctx, or nil
// when no override is set.
func FileGuardFromContext(ctx context.Context) FileGuard {
	guard, _ := ctx.Value(fileGuardKey{}).(FileGuard)
	return guard
}

// RootFor returns the effective filesystem sandbox for ctx: the per-request
// guard installed via WithFileGuard when present, otherwise s.Root.
// Returns nil when neither is set (indexer context).
func (s *State) RootFor(ctx context.Context) FileGuard {
	if guard := FileGuardFromContext(ctx); guard != nil {
		return guard
	}
	if s == nil {
		return nil
	}
	return s.Root
}
