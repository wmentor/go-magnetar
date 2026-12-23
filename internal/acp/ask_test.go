package acp

import (
	"context"
	"testing"
)

func TestAskServiceAsk(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		bound     bool
		withSess  bool
		fnAllow   bool
		want      bool
		wantCalls int
	}{
		{
			name:      "bound and session approves",
			bound:     true,
			withSess:  true,
			fnAllow:   true,
			want:      true,
			wantCalls: 1,
		},
		{
			name:      "bound and session rejects",
			bound:     true,
			withSess:  true,
			fnAllow:   false,
			want:      false,
			wantCalls: 1,
		},
		{
			name:     "unbound denies",
			bound:    false,
			withSess: true,
			want:     false,
		},
		{
			name:     "missing session denies",
			bound:    true,
			withSess: false,
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := NewAskService()

			calls := 0

			if tt.bound {
				svc.BindPermissions(func(_ context.Context, sessionID, message string) bool {
					calls++

					if sessionID != "sess-1" {
						t.Errorf("sessionID = %q, want sess-1", sessionID)
					}

					if message == "" {
						t.Error("message must not be empty")
					}

					return tt.fnAllow
				})
			}

			ctx := context.Background()
			if tt.withSess {
				ctx = WithSessionID(ctx, "sess-1")
			}

			if got := svc.Ask(ctx, "approve command"); got != tt.want {
				t.Errorf("Ask() = %v, want %v", got, tt.want)
			}

			if calls != tt.wantCalls {
				t.Errorf("permission calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

func TestAskServiceUnbind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "unbind restores deny"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := NewAskService()
			svc.BindPermissions(func(context.Context, string, string) bool { return true })

			ctx := WithSessionID(context.Background(), "s")
			if !svc.Ask(ctx, "m") {
				t.Fatal("bound service must approve")
			}

			svc.BindPermissions(nil)

			if svc.Ask(ctx, "m") {
				t.Fatal("unbound service must deny")
			}
		})
	}
}

func TestSessionIDContext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		inject string
		want   string
	}{
		{name: "injected id extracted", inject: "abc", want: "abc"},
		{name: "no id yields empty", inject: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			if tt.inject != "" {
				ctx = WithSessionID(ctx, tt.inject)
			}

			if got := sessionIDFrom(ctx); got != tt.want {
				t.Errorf("sessionIDFrom() = %q, want %q", got, tt.want)
			}
		})
	}
}
