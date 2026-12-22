package config

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"testing"
	"time"
)

func TestSetProfileUpdatesProfileKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	testConfig := `version: "1.0"
profile: work

profiles:
  work:
    llm:
      model: work-model
  home:
    llm:
      model: home-model
`
	if err := os.WriteFile(path, []byte(testConfig), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := cfg.SetProfile("home"); err != nil {
		t.Fatal(err)
	}
	if got := cfg.String("profile"); got != "home" {
		t.Errorf("String(\"profile\") = %q after SetProfile(\"home\"), want \"home\"", got)
	}
	if got := cfg.Profile(); got != "home" {
		t.Errorf("Profile() = %q, want \"home\"", got)
	}
	if got := cfg.ProfileParamString("llm.model"); got != "home-model" {
		t.Errorf("ProfileParamString(\"llm.model\") = %q, want \"home-model\"", got)
	}

	// an unknown profile changes nothing
	if err := cfg.SetProfile("missing"); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("SetProfile(\"missing\") error = %v, want ErrProfileNotFound", err)
	}
	if got := cfg.String("profile"); got != "home" {
		t.Errorf("String(\"profile\") = %q after a failed SetProfile, want \"home\"", got)
	}
}

func TestConfigCopy(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	testConfig := `version: "1.0"
profile: work

profiles:
  work:
    llm:
      model: work-model
      temperature: 0.9
    rag:
      search:
        limit: 5
  home:
    llm:
      base_url: "http://127.0.0.1:9999/v1"
      model: home-model
      temperature: 0.7
`
	if err := os.WriteFile(path, []byte(testConfig), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	// Set profile to work
	if err := cfg.SetProfile("work"); err != nil {
		t.Fatal(err)
	}

	// Create a copy
	cfgCopy := cfg.Copy()

	// Verify copy has same profile
	if got := cfgCopy.Profile(); got != "work" {
		t.Errorf("Copy().Profile() = %q, want \"work\"", got)
	}

	// Verify copy has same values
	if got := cfgCopy.String("profile"); got != "work" {
		t.Errorf("Copy().String(\"profile\") = %q, want \"work\"", got)
	}

	if got := cfgCopy.ProfileParamString("llm.model"); got != "work-model" {
		t.Errorf("Copy().ProfileParamString(\"llm.model\") = %q, want \"work-model\"", got)
	}

	if got := cfgCopy.ProfileParamFloat64("llm.temperature"); got != 0.9 {
		t.Errorf("Copy().ProfileParamFloat64(\"llm.temperature\") = %v, want 0.9", got)
	}

	// Verify copy is independent - modify original
	if err := cfg.SetProfile("home"); err != nil {
		t.Fatal(err)
	}

	// Copy should still have work profile
	if got := cfgCopy.Profile(); got != "work" {
		t.Errorf("After modifying original, Copy().Profile() = %q, want \"work\"", got)
	}

	// Original should have home profile
	if got := cfg.Profile(); got != "home" {
		t.Errorf("After SetProfile(\"home\"), Profile() = %q, want \"home\"", got)
	}

	if cfg.ProfileParamString("llm.base_url") != "http://127.0.0.1:9999/v1" {
		t.Errorf("invalid value llm.base_url")
	}
}

func TestMap(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	testConfig := `version: "1.0"

my_map:
  key1: value1
  key2: value2
  key3: value3

empty_map: {}
`
	if err := os.WriteFile(path, []byte(testConfig), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		key       string
		wantLen   int
		wantValue map[string]string
	}{
		{
			name:    "existing map",
			key:     "my_map",
			wantLen: 3,
			wantValue: map[string]string{
				"key1": "value1",
				"key2": "value2",
				"key3": "value3",
			},
		},
		{
			name:      "empty map",
			key:       "empty_map",
			wantLen:   0,
			wantValue: map[string]string{},
		},
		{
			name:      "missing key returns empty map",
			key:       "nonexistent.key",
			wantLen:   0,
			wantValue: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			got := cfg.Map(tt.key)
			if len(got) != tt.wantLen {
				t.Errorf("Map(%q) returned map with %d entries, want %d", tt.key, len(got), tt.wantLen)
			}
			for k, v := range tt.wantValue {
				if got[k] != v {
					t.Errorf("Map(%q)[%q] = %q, want %q", tt.key, k, got[k], v)
				}
			}
		})
	}
}

func TestDefaultCompactMode(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("version: \"1.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if got := cfg.String("compact.mode"); got != "soft" {
		t.Errorf("String(\"compact.mode\") = %q, want \"soft\"", got)
	}
}

func TestDurationUsesCalcKey(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	testConfig := `version: "1.0"
profile: work

beep:
  timeout: 15s

profiles:
  work:
    llm:
      request_timeout: 45s
`
	if err := os.WriteFile(path, []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if got := cfg.Duration("beep.timeout"); got != 15*time.Second {
		t.Errorf("Duration(\"beep.timeout\") = %v, want %v", got, 15*time.Second)
	}
	if got := cfg.Duration("beep_timeout"); got != 15*time.Second {
		t.Errorf("Duration(\"beep_timeout\") = %v, want %v", got, 15*time.Second)
	}
	if got := cfg.ProfileParamDuration("llm.request_timeout"); got != 45*time.Second {
		t.Errorf("ProfileParamDuration(\"llm.request_timeout\") = %v, want %v", got, 45*time.Second)
	}
}

func TestDefaultSSHUserIsUsername(t *testing.T) {
	t.Parallel()

	currentUser, err := user.Current()
	if err != nil {
		t.Skipf("user.Current() failed: %v", err)
	}

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("version: \"1.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if got := cfg.String("ssh.user"); got != currentUser.Username {
		t.Errorf("String(\"ssh.user\") = %q, want current username %q", got, currentUser.Username)
	}
}
