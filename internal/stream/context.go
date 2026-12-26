package stream

import "context"

// handlerKey is the context key carrying the per-request stream handler.
type handlerKey struct{}

// WithHandler returns a context carrying h as the stream handler for this
// request. Agents resolve the effective handler via HandlerFromContext, so
// nested agents (agent_* tools, flow steps) stream into the same connection
// as the top-level prompt instead of relying on a global state handler.
func WithHandler(ctx context.Context, h Handler) context.Context {
	return context.WithValue(ctx, handlerKey{}, h)
}

// HandlerFromContext extracts the per-request stream handler installed via
// WithHandler, or nil when none is present.
func HandlerFromContext(ctx context.Context) Handler {
	h, _ := ctx.Value(handlerKey{}).(Handler)

	return h
}
