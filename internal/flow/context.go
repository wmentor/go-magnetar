package flow

import "context"

type contextKey string

const (
	engineContextKey contextKey = "flow_engine"
	taskIDContextKey contextKey = "flow_task_id"
)

// ContextWithEngine adds the engine and taskID to the context.
// This allows the task_state tool to access the engine during flow execution.
func ContextWithEngine(ctx context.Context, engine *Engine, taskID string) context.Context {
	ctx = context.WithValue(ctx, engineContextKey, engine)
	ctx = context.WithValue(ctx, taskIDContextKey, taskID)
	return ctx
}

// EngineFromContext extracts the engine from the context.
func EngineFromContext(ctx context.Context) *Engine {
	if engine, ok := ctx.Value(engineContextKey).(*Engine); ok {
		return engine
	}
	return nil
}

// TaskIDFromContext extracts the taskID from the context.
func TaskIDFromContext(ctx context.Context) string {
	if taskID, ok := ctx.Value(taskIDContextKey).(string); ok {
		return taskID
	}
	return ""
}
