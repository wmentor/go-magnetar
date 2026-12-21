package acp

import (
	"testing"
	"time"
)

func TestSessionGuardConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		check func(t *testing.T, cfg sessionGuardConfig)
	}{
		{
			name: "guard enabled with cwd rw rule",
			check: func(t *testing.T, cfg sessionGuardConfig) {
				t.Helper()

				if !cfg.Bool("guard.enable") {
					t.Error("Bool(guard.enable) must be true")
				}

				if cfg.Bool("other.key") {
					t.Error("Bool(other.key) must be false")
				}

				dirs := cfg.Map("guard.directories")
				if dirs == nil || dirs["."] != "rw" || len(dirs) != 1 {
					t.Errorf("Map(guard.directories) = %v, want {\".\": \"rw\"}", dirs)
				}

				if cfg.Map("other.key") != nil {
					t.Error("Map(other.key) must be nil")
				}
			},
		},
		{
			name: "zero values for all other accessors",
			check: func(t *testing.T, cfg sessionGuardConfig) {
				t.Helper()

				if cfg.Copy() != nil || cfg.Float64("k") != 0 || cfg.Int("k") != 0 ||
					cfg.Duration("k") != 0 || cfg.Profile() != "" || cfg.ProfileParamBool("k") ||
					cfg.ProfileParamFloat64("k") != 0 || cfg.ProfileParamInt("k") != 0 ||
					cfg.ProfileParamString("k") != "" || cfg.ProfileParamDuration("k") != 0 ||
					cfg.Profiles() != nil || cfg.SetProfile("p") != nil ||
					cfg.String("k") != "" || cfg.Strings("k") != nil {
					t.Error("accessors must return zero values")
				}

				if cfg.Duration("k") != time.Duration(0) {
					t.Error("Duration must be zero")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			tt.check(t, sessionGuardConfig{})
		})
	}
}
