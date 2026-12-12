package execplugin

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// nopConfig implements plugin.Config with no-op methods for testing.
type nopConfig struct{}

func (nopConfig) Bool(string) bool                          { return false }
func (nopConfig) Copy() *config.Config                      { return nil }
func (nopConfig) Float64(string) float64                    { return 0 }
func (nopConfig) Int(string) int                            { return 0 }
func (nopConfig) Duration(string) time.Duration             { return 0 }
func (nopConfig) Profile() string                           { return "" }
func (nopConfig) ProfileParamBool(string) bool              { return false }
func (nopConfig) ProfileParamFloat64(string) float64        { return 0 }
func (nopConfig) ProfileParamInt(string) int                { return 0 }
func (nopConfig) ProfileParamString(string) string          { return "" }
func (nopConfig) ProfileParamDuration(string) time.Duration { return 0 }
func (nopConfig) Profiles() []string                        { return nil }
func (nopConfig) SetProfile(string) error                   { return nil }
func (nopConfig) String(string) string                      { return "" }
func (nopConfig) Strings(string) []string                   { return nil }
func (nopConfig) Map(string) map[string]string              { return nil }

// blockConfig extends nopConfig to provide guard.exec rules for testing.
type blockConfig struct{ nopConfig }

func (blockConfig) Bool(key string) bool {
	if key == "guard.enable" {
		return true
	}
	return false
}

func (blockConfig) Map(key string) map[string]string {
	if key == "guard.exec" {
		return map[string]string{"rm *": "deny"}
	}
	return nil
}

type registrationHub struct {
	commands []plugin.ChatCommand
}

func (h *registrationHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	h.commands = append(h.commands, cmd)
}

func (h *registrationHub) RegisterPreprocessor(plugin.PreprocessorFunc) {}
func (h *registrationHub) Go(func(context.Context))                     {}
func (h *registrationHub) Stop()                                        {}

func TestExecCommandRegistration(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		want bool
	}{
		{name: "exec", want: true},
		{name: "e", want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			hub := &registrationHub{}
			if err := (&Plugin{}).Init(&plugin.State{Config: &nopConfig{}}, hub); err != nil {
				t.Fatal(err)
			}
			if len(hub.commands) != 1 {
				t.Fatalf("registered %d commands, want one", len(hub.commands))
			}
			cmd := hub.commands[0]
			got := cmd.Name == tt.name || slices.Contains(cmd.Aliases, tt.name)
			if got != tt.want {
				t.Errorf("command %q registered = %v, want %v", tt.name, got, tt.want)
			}
			if cmd.Execute == nil {
				t.Error("exec command has no handler")
			}
		})
	}
}

func TestExecuteUsageAndBlockedReturnThroughResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args string
		cfg  plugin.Config
		want string
	}{
		{
			name: "no arguments",
			args: "   ",
			cfg:  &nopConfig{},
			want: "Usage: /exec <command> [args...]",
		},
		{
			name: "blocked command",
			args: "rm -rf /",
			cfg:  &blockConfig{},
			want: "Error: command blocked by security policy",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := &Plugin{}
			if err := p.Init(&plugin.State{Config: tt.cfg}, &registrationHub{}); err != nil {
				t.Fatal(err)
			}
			resp, err := p.execute(context.Background(), &plugin.ChatCommandInput{Args: tt.args})
			if err != nil {
				t.Fatalf("execute returned error: %v", err)
			}
			if resp == nil {
				t.Fatal("execute returned a nil response")
			}
			if resp.Stdout != tt.want {
				t.Errorf("Stdout = %q, want %q", resp.Stdout, tt.want)
			}
		})
	}
}
