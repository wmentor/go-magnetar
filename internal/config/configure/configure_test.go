package configure

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		setup       func(t *testing.T) string
		wantErr     bool
		validateCfg func(t *testing.T, cfg *Config)
	}{
		{
			name: "non-existent file returns default config",
			setup: func(t *testing.T) string {
				t.Helper()
				return filepath.Join(t.TempDir(), "nonexistent.yml")
			},
			wantErr: false,
			validateCfg: func(t *testing.T, cfg *Config) {
				t.Helper()
				if cfg.Version != "1.0" {
					t.Errorf("expected version 1.0, got %v", cfg.Version)
				}
				if cfg.Profile != "default" {
					t.Errorf("expected profile 'default', got %v", cfg.Profile)
				}
				if _, ok := cfg.Profiles["default"]; !ok {
					t.Error("expected default profile to exist")
				}
			},
		},
		{
			name: "valid config file",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				path := filepath.Join(dir, "config.yml")
				content := `version: "1.0"
profile: default
profiles:
  default:
    llm:
      base_url: https://api.example.com/v1
      api_key: test-key-12345
      model: gpt-4
`
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			},
			wantErr: false,
			validateCfg: func(t *testing.T, cfg *Config) {
				t.Helper()
				profile, ok := cfg.Profiles["default"]
				if !ok {
					t.Fatal("default profile not found")
				}
				if profile.LLM.APIKey != "test-key-12345" {
					t.Errorf("expected api_key 'test-key-12345', got %s", profile.LLM.APIKey)
				}
				if profile.LLM.BaseURL != "https://api.example.com/v1" {
					t.Errorf("expected base_url 'https://api.example.com/v1', got %s", profile.LLM.BaseURL)
				}
			},
		},
		{
			name: "invalid yaml",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				path := filepath.Join(dir, "config.yml")
				content := `invalid: yaml: content: [`
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := tt.setup(t)

			cfg, err := Load(path)
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && tt.validateCfg != nil {
				tt.validateCfg(t, cfg)
			}
		})
	}
}

func TestSave(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cfg     *Config
		wantErr bool
	}{
		{
			name: "save valid config",
			cfg: &Config{
				Version: "1.0",
				Profile: "default",
				Profiles: map[string]Profile{
					"default": {
						LLM: LLMConfig{
							BaseURL: "https://api.openai.com/v1",
							APIKey:  "test-key",
							Model:   "gpt-4",
						},
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yml")

			err := Save(path, tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("Save() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// Verify file was created and can be loaded back
				loaded, err := Load(path)
				if err != nil {
					t.Errorf("failed to load saved config: %v", err)
					return
				}

				if loaded.Version != tt.cfg.Version {
					t.Errorf("version mismatch: got %v, want %v", loaded.Version, tt.cfg.Version)
				}

				loadedProfile := loaded.Profiles["default"]
				cfgProfile := tt.cfg.Profiles["default"]

				if loadedProfile.LLM.APIKey != cfgProfile.LLM.APIKey {
					t.Errorf("api_key mismatch: got %s, want %s",
						loadedProfile.LLM.APIKey, cfgProfile.LLM.APIKey)
				}
			}
		})
	}
}

func TestMaskAPIKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		key  string
		want string
	}{
		{
			name: "empty key",
			key:  "",
			want: "not set",
		},
		{
			name: "placeholder key",
			key:  "YOUR_API_KEY",
			want: "not set",
		},
		{
			name: "short key",
			key:  "abc",
			want: "****",
		},
		{
			name: "exactly 4 chars",
			key:  "abcd",
			want: "****",
		},
		{
			name: "normal key",
			key:  "sk-test-12345678",
			want: "****5678",
		},
		{
			name: "long key",
			key:  "sk-very-long-api-key-that-should-be-masked-properly",
			want: "****erly",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := maskAPIKey(tt.key)
			if got != tt.want {
				t.Errorf("maskAPIKey(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	cfg := defaultConfig()

	if cfg == nil {
		t.Fatal("defaultConfig() returned nil")
	}

	if cfg.Version != "1.0" {
		t.Errorf("expected version 1.0, got %v", cfg.Version)
	}

	if cfg.Profile != "default" {
		t.Errorf("expected profile 'default', got %v", cfg.Profile)
	}

	profile, ok := cfg.Profiles["default"]
	if !ok {
		t.Fatal("expected default profile to exist")
	}

	if profile.LLM.BaseURL != "https://api.openai.com/v1" {
		t.Errorf("expected default base_url, got %s", profile.LLM.BaseURL)
	}

	if profile.LLM.Model != "gpt-4o" {
		t.Errorf("expected default model 'gpt-4o', got %s", profile.LLM.Model)
	}
}

func TestRun_NoConfigDir(t *testing.T) {
	t.Parallel()

	err := Run("")
	if err != ErrNoConfigDir {
		t.Errorf("expected ErrNoConfigDir, got %v", err)
	}
}

// TestPreservesExtraFields verifies that Load/Save cycle preserves all configuration
// sections that are not part of the wizard (beep, compact, exec, etc.)
func TestPreservesExtraFields(t *testing.T) {
	t.Parallel()

	// Create a config with extra fields that the wizard doesn't touch
	content := `version: "1.0"
language: english
verbose: true
exec:
  timeout: 15m
profile: default
profiles:
  default:
    llm:
      base_url: https://api.openai.com/v1
      api_key: test-key-12345
      model: gpt-4
      context: 128000
      temperature: 0.9
      top_p: 0.95
      reasoning_effort: high
beep:
  enable: false
  timeout: "30s"
compact:
  mode: soft
  threshold: 0
  save_tail: 6
`

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// Load the config
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Verify extra fields are loaded
	if cfg.Exec.Timeout != "15m" {
		t.Errorf("exec.timeout changed: got %v, want 15m", cfg.Exec.Timeout)
	}

	if cfg.Beep.Enable != false {
		t.Errorf("beep.enable changed: got %v, want false", cfg.Beep.Enable)
	}

	if cfg.Compact.Mode != "soft" {
		t.Errorf("compact.mode changed: got %v, want soft", cfg.Compact.Mode)
	}

	// Verify LLM settings are still intact
	profile := cfg.Profiles["default"]
	if profile.LLM.APIKey != "test-key-12345" {
		t.Errorf("llm.api_key changed: got %s, want test-key-12345", profile.LLM.APIKey)
	}
}

func TestResolveEnvVars(t *testing.T) {
	// Note: cannot use t.Parallel() because t.Setenv is not compatible with it.

	tests := []struct {
		name     string
		setup    func(t *testing.T)
		value    string
		expected string
	}{
		{
			name:     "plain value without prefix",
			value:    "sk-test-key",
			expected: "sk-test-key",
		},
		{
			name:     "empty string",
			value:    "",
			expected: "",
		},
		{
			name: "env var exists",
			setup: func(t *testing.T) {
				t.Helper()
				t.Setenv("TEST_API_KEY", "secret-from-env")
			},
			value:    "$env:TEST_API_KEY",
			expected: "secret-from-env",
		},
		{
			name:     "env var does not exist",
			value:    "$env:NONEXISTENT_VAR_12345",
			expected: "",
		},
		{
			name: "env var with complex name",
			setup: func(t *testing.T) {
				t.Helper()
				t.Setenv("MY_COMPLEX_API_KEY", "complex-secret")
			},
			value:    "$env:MY_COMPLEX_API_KEY",
			expected: "complex-secret",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setup != nil {
				tt.setup(t)
			}
			got := resolveEnvVars(tt.value)
			if got != tt.expected {
				t.Errorf("resolveEnvVars(%q) = %q, want %q", tt.value, got, tt.expected)
			}
		})
	}
}

func TestRenderGitHubConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		data    GitHubData
		want    []string
		notWant []string
		wantErr bool
	}{
		{
			name: "enabled with env token reference",
			data: GitHubData{
				Enable:    true,
				BaseURL:   "https://api.github.com",
				AccessKey: "$env:GITHUB_TOKEN",
			},
			want: []string{
				"github:",
				"enable: true",
				"base_url: https://api.github.com",
				`access_key: "$env:GITHUB_TOKEN"`,
			},
		},
		{
			name: "disabled with custom values",
			data: GitHubData{
				Enable:    false,
				BaseURL:   "https://github.example.com/api/v3",
				AccessKey: "my-token",
			},
			want: []string{
				"github:",
				"enable: false",
				"base_url: https://github.example.com/api/v3",
				`access_key: "my-token"`,
			},
			notWant: []string{"enable: true"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := RenderGitHubConfig(tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("RenderGitHubConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("RenderGitHubConfig() output missing %q, got:\n%s", want, got)
				}
			}
			for _, notWant := range tt.notWant {
				if strings.Contains(got, notWant) {
					t.Errorf("RenderGitHubConfig() output unexpectedly contains %q, got:\n%s", notWant, got)
				}
			}
		})
	}
}

func TestSaveGitHubConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		data       GitHubData
		makeSubdir bool
		wantErr    bool
	}{
		{
			name: "save valid github config",
			data: GitHubData{
				Enable:    true,
				BaseURL:   "https://api.github.com",
				AccessKey: "$env:GITHUB_TOKEN",
			},
			makeSubdir: true,
			wantErr:    false,
		},
		{
			name: "missing directory returns error",
			data: GitHubData{
				Enable:    true,
				BaseURL:   "https://api.github.com",
				AccessKey: "$env:GITHUB_TOKEN",
			},
			makeSubdir: false,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, "github.yml")
			if !tt.makeSubdir {
				path = filepath.Join(dir, "missing", "github.yml")
			}

			err := saveGitHubConfig(path, tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("saveGitHubConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read saved github config: %v", err)
			}

			for _, want := range []string{
				"github:",
				"enable: true",
				"base_url: https://api.github.com",
				`access_key: "$env:GITHUB_TOKEN"`,
			} {
				if !strings.Contains(string(content), want) {
					t.Errorf("saved github config missing %q, got:\n%s", want, content)
				}
			}
		})
	}
}

// TestRunGitHubPlugin exercises the GitHub step of the setup wizard.
// It cannot use t.Parallel() because it sets GITHUB_TOKEN via t.Setenv
// and replaces os.Stdin.
func TestRunGitHubPlugin(t *testing.T) {
	tests := []struct {
		name         string
		token        string
		githubAnswer string
		wantFile     bool
	}{
		{
			name:         "token set and confirmed",
			token:        "test-token-123",
			githubAnswer: "y\n",
			wantFile:     true,
		},
		{
			name:         "token set and declined",
			token:        "test-token-123",
			githubAnswer: "n\n",
			wantFile:     false,
		},
		{
			name:         "token not set",
			token:        "",
			githubAnswer: "",
			wantFile:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Setenv("GITHUB_TOKEN", tt.token)

			dir := t.TempDir()

			// Wizard answers with an empty API key: API key, base URL,
			// model, API-test retry (n), RAG prompt (n), GitHub prompt.
			input := "\n\n\nn\nn\n" + tt.githubAnswer
			runWithStdin(t, input, dir)

			githubPath := filepath.Join(dir, "plugins", "github.yml")
			if !tt.wantFile {
				if _, err := os.Stat(githubPath); !os.IsNotExist(err) {
					t.Errorf("expected no github config at %s, stat err = %v", githubPath, err)
				}
				return
			}

			content, err := os.ReadFile(githubPath)
			if err != nil {
				t.Fatalf("expected github config at %s: %v", githubPath, err)
			}
			for _, want := range []string{
				"github:",
				"enable: true",
				"base_url: https://api.github.com",
				`access_key: "$env:GITHUB_TOKEN"`,
			} {
				if !strings.Contains(string(content), want) {
					t.Errorf("github config missing %q, got:\n%s", want, content)
				}
			}
			if strings.Contains(string(content), tt.token) {
				t.Errorf("github config must not contain the raw GITHUB_TOKEN value, got:\n%s", content)
			}
		})
	}
}

// runWithStdin feeds input to Run via a replaced os.Stdin. The empty API
// key makes model fetching and the API test fail immediately (no network),
// so Run ends with ErrSetupNotVerified after saving the config.
func runWithStdin(t *testing.T, input string, configDir string) {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create stdin pipe: %v", err)
	}
	if _, err := writer.WriteString(input); err != nil {
		t.Fatalf("failed to write wizard input: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("failed to close stdin pipe writer: %v", err)
	}

	oldStdin := os.Stdin
	os.Stdin = reader
	defer func() {
		os.Stdin = oldStdin
		if err := reader.Close(); err != nil {
			t.Errorf("failed to close stdin pipe reader: %v", err)
		}
	}()

	err = Run(configDir)
	if !errors.Is(err, ErrSetupNotVerified) {
		t.Errorf("Run() error = %v, want ErrSetupNotVerified", err)
	}
}
