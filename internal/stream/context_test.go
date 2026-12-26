package stream

import (
	"context"
	"testing"

	"github.com/sashabaranov/go-openai"
)

// ctxMockHandler is a minimal Handler used to verify context propagation.
type ctxMockHandler struct{}

func (m *ctxMockHandler) OnContent(context.Context, string) error   { return nil }
func (m *ctxMockHandler) OnReasoning(context.Context, string) error { return nil }
func (m *ctxMockHandler) OnToolCall(context.Context, openai.ToolCall) error {
	return nil
}
func (m *ctxMockHandler) OnComplete(context.Context) error { return nil }
func (m *ctxMockHandler) OnError(context.Context, error)   {}

func TestWithHandler(t *testing.T) {
	t.Parallel()

	h := &ctxMockHandler{}

	tests := []struct {
		name string
		ctx  context.Context
		want Handler
	}{
		{
			name: "no handler",
			ctx:  context.Background(),
			want: nil,
		},
		{
			name: "installed handler",
			ctx:  WithHandler(context.Background(), h),
			want: h,
		},
		{
			name: "innermost handler wins",
			ctx:  WithHandler(WithHandler(context.Background(), &ctxMockHandler{}), h),
			want: h,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			got := HandlerFromContext(tt.ctx)
			if got != tt.want {
				t.Errorf("HandlerFromContext() = %v, want %v", got, tt.want)
			}
		})
	}
}
