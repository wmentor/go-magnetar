package plugin

import (
	"context"
	"io/fs"
	"os"
	"testing"
)

// stubGuard is a minimal FileGuard identified by its root name.
type stubGuard struct {
	name string
}

func (g *stubGuard) Name() string                                { return g.name }
func (g *stubGuard) Open(string) (*os.File, error)               { return nil, nil }
func (g *stubGuard) ReadFile(string) ([]byte, error)             { return nil, nil }
func (g *stubGuard) WriteFile(string, []byte, fs.FileMode) error { return nil }
func (g *stubGuard) MkdirAll(string, fs.FileMode) error          { return nil }
func (g *stubGuard) Close() error                                { return nil }

func TestWithFileGuard(t *testing.T) {
	t.Parallel()

	base := &stubGuard{name: "/base"}
	override := &stubGuard{name: "/override"}

	tests := []struct {
		name string
		ctx  context.Context
		want FileGuard
	}{
		{name: "no override", ctx: context.Background(), want: nil},
		{name: "with override", ctx: WithFileGuard(context.Background(), override), want: override},
		{
			name: "nested override wins",
			ctx:  WithFileGuard(WithFileGuard(context.Background(), base), override),
			want: override,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			got := FileGuardFromContext(tt.ctx)
			if got != tt.want {
				t.Errorf("FileGuardFromContext() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStateRootFor(t *testing.T) {
	t.Parallel()

	base := &stubGuard{name: "/base"}
	override := &stubGuard{name: "/override"}

	tests := []struct {
		name  string
		state *State
		ctx   context.Context
		want  FileGuard
	}{
		{
			name:  "nil state without override",
			state: nil,
			ctx:   context.Background(),
			want:  nil,
		},
		{
			name:  "nil state with override",
			state: nil,
			ctx:   WithFileGuard(context.Background(), override),
			want:  override,
		},
		{
			name:  "state root without override",
			state: &State{Root: base},
			ctx:   context.Background(),
			want:  base,
		},
		{
			name:  "override takes precedence over state root",
			state: &State{Root: base},
			ctx:   WithFileGuard(context.Background(), override),
			want:  override,
		},
		{
			name:  "nil state root without override",
			state: &State{},
			ctx:   context.Background(),
			want:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			got := tt.state.RootFor(tt.ctx)
			if got != tt.want {
				t.Errorf("RootFor() = %v, want %v", got, tt.want)
			}
		})
	}
}
