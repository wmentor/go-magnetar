package configure

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/template"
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
			name: "default profile without LLM settings",
			setup: func(t *testing.T) string {
				t.Helper()
				path := filepath.Join(t.TempDir(), "config.yml")
				content := `version: "1.0"
profiles:
  default:
    web:
      proxy:
        http: http://proxy.example.com:8080
`
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			},
			wantErr: false,
			validateCfg: func(t *testing.T, cfg *Config) {
				t.Helper()
				want := Profile{
					LLM: LLMConfig{BaseURL: "https://api.openai.com/v1", Model: "gpt-4o", Context: 128000, Temperature: 0.3, TopP: 0.95},
					Web: WebConfig{Proxy: ProxyConfig{HTTP: "http://proxy.example.com:8080"}},
				}
				if got := cfg.Profiles["default"]; got != want {
					t.Errorf("default profile = %+v, want %+v", got, want)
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

	// Change what the wizard asks for: the rest of the file has to stay
	profile.LLM.BaseURL = "https://new.example.com/v1"
	profile.LLM.APIKey = "new-key"
	profile.LLM.Model = "new-model"
	profile.LLM.Context = 2000
	cfg.Profiles["default"] = profile
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	want := strings.NewReplacer(
		"https://api.openai.com/v1", "https://new.example.com/v1",
		"test-key-12345", "new-key",
		"gpt-4", "new-model",
		"128000", "2000",
	).Replace(content)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("saved config = %s\nwant %s", got, want)
	}
}

// TestRunExistingConfig runs the wizard in a config directory as go-magnetar
// creates it. It cannot use t.Parallel() because it sets GITHUB_TOKEN and
// GITLAB_TOKEN via t.Setenv and replaces os.Stdin.
func TestRunExistingConfig(t *testing.T) {
	// A variable that isn't set is an empty key: no network, see runWithStdin.
	const own = `version: "1.0"

language: german   # for the team
profile: default

profiles:
  work:
    llm:
      api_key: work-key

  default:
    llm:
      api_key: $env:GO_MAGNETAR_TEST_OLD   # mine
      base_url: https://api.example.com/v1
      model: my-model
`

	tests := []struct {
		name    string
		content string // of config.yml, empty for a new install
		answer  string // to the first question, the API key
		want    string
	}{
		{
			name:   "new install",
			answer: "$env:GO_MAGNETAR_TEST_NEW",
			want:   newInstall(t, "$env:GO_MAGNETAR_TEST_NEW"),
		},
		{
			name:    "own settings, only Enter",
			content: own,
			want:    own,
		},
		{
			name:    "the key is under api, only Enter",
			content: strings.Replace(own, "api_key: $env", "api:\n        key: $env", 1),
			want:    strings.Replace(own, "api_key: $env", "api:\n        key: $env", 1),
		},
		{
			name:    "own settings, new API key",
			content: own,
			answer:  "$env:GO_MAGNETAR_TEST_NEW",
			want:    strings.Replace(own, "GO_MAGNETAR_TEST_OLD", "GO_MAGNETAR_TEST_NEW", 1),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GITHUB_TOKEN", "")
			t.Setenv("GITLAB_TOKEN", "")

			dir := filepath.Join(t.TempDir(), "config")
			if err := template.EnsureConfigDir(dir, printer.New(io.Discard, false)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "config.yml")
			if tt.content != "" {
				writeFile(t, path, tt.content)
			}

			// API key, base URL, model, API-test retry (n), RAG prompt (n).
			runWithStdin(t, tt.answer+"\n\n\nn\nn\n", dir)

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("config after the wizard = %s\nwant %s", got, tt.want)
			}
		})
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
				Enable:  true,
				BaseURL: "https://api.github.com",
				APIKey:  "$env:GITHUB_TOKEN",
			},
			want: []string{
				"github:",
				"enable: true",
				"base_url: https://api.github.com",
				`api_key: "$env:GITHUB_TOKEN"`,
			},
		},
		{
			name: "disabled with custom values",
			data: GitHubData{
				Enable:  false,
				BaseURL: "https://github.example.com/api/v3",
				APIKey:  "my-token",
			},
			want: []string{
				"github:",
				"enable: false",
				"base_url: https://github.example.com/api/v3",
				`api_key: "my-token"`,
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
				Enable:  true,
				BaseURL: "https://api.github.com",
				APIKey:  "$env:GITHUB_TOKEN",
			},
			makeSubdir: true,
			wantErr:    false,
		},
		{
			name: "missing directory returns error",
			data: GitHubData{
				Enable:  true,
				BaseURL: "https://api.github.com",
				APIKey:  "$env:GITHUB_TOKEN",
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
				`api_key: "$env:GITHUB_TOKEN"`,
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
				`api_key: "$env:GITHUB_TOKEN"`,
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

func TestRenderGitLabConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data GitLabData
		want string
	}{
		{
			name: "enabled with env token reference",
			data: GitLabData{
				Enable:  true,
				BaseURL: "https://gitlab.com",
				APIKey:  "$env:GITLAB_TOKEN",
			},
			want: `gitlab:
  enable: true  # enable/disable GitLab integration (default: false)
  base_url: https://gitlab.com  # GitLab base URL
  api_key: $env:GITLAB_TOKEN  # GitLab API key
`,
		},
		{
			name: "disabled with custom values",
			data: GitLabData{
				Enable:  false,
				BaseURL: "https://gitlab.example.com:8443",
				APIKey:  "my-token",
			},
			want: `gitlab:
  enable: false  # enable/disable GitLab integration (default: false)
  base_url: https://gitlab.example.com:8443  # GitLab base URL
  api_key: my-token  # GitLab API key
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := RenderGitLabConfig(tt.data)
			if err != nil {
				t.Fatalf("RenderGitLabConfig() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("RenderGitLabConfig() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSaveGitLabConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		existing bool
		wantErr  bool
	}{
		{
			name: "save valid gitlab config",
			path: "gitlab.yml",
		},
		{
			name:     "replace an existing file with mode 0644",
			path:     "gitlab.yml",
			existing: true,
		},
		{
			name:    "missing directory returns error",
			path:    filepath.Join("missing", "gitlab.yml"),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), tt.path)
			if tt.existing {
				if err := os.WriteFile(path, []byte("gitlab:\n  enable: false\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			err := saveGitLabConfig(path, defaultGitLabData("https://gitlab.com"))
			if (err != nil) != tt.wantErr {
				t.Fatalf("saveGitLabConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read saved gitlab config: %v", err)
			}
			if want := enabledGitLabConfig(t, "https://gitlab.com"); string(got) != want {
				t.Errorf("saved gitlab config = %q, want %q", got, want)
			}

			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if mode := info.Mode(); mode != 0o600 {
				t.Errorf("saved gitlab config mode = %v, want %v", mode, os.FileMode(0o600))
			}
		})
	}
}

// TestRunGitLabPlugin exercises the GitLab step of the setup wizard.
// It cannot use t.Parallel() because it sets GITLAB_TOKEN and GITHUB_TOKEN
// via t.Setenv and replaces os.Stdin and os.Stdout.
func TestRunGitLabPlugin(t *testing.T) {
	const (
		token           = "test-token-123"
		question        = "GITLAB_TOKEN detected. Configure GitLab plugin? (y/n) [n]: "
		urlQuestion     = "Enter GitLab base URL (e.g. https://gitlab.com): "
		emptyURLWarning = "Warning: GitLab base URL is empty, GitLab config not saved\n"
	)

	// A real config directory has a disabled gitlab.yml before the wizard starts.
	disabledConfig := func(t *testing.T, pluginsDir string) {
		t.Helper()
		if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		content := "gitlab:\n  enable: false\n  base_url: https://gitlab.example.com\n  api_key: $env:GITLAB_TOKEN\n"
		if err := os.WriteFile(filepath.Join(pluginsDir, "gitlab.yml"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name        string
		gitlabToken string
		githubToken string
		setup       func(t *testing.T, pluginsDir string)
		answers     string // typed after the RAG question
		wantURL     string // base URL in the new gitlab.yml, empty if the file must not change
		wantGitHub  bool
		wantOutput  string
		notOutput   string
	}{
		{
			name:        "token set and confirmed",
			gitlabToken: token,
			setup:       disabledConfig,
			answers:     "y\nhttps://gitlab.com\n",
			wantURL:     "https://gitlab.com",
			wantOutput:  question + urlQuestion,
		},
		{
			name:        "confirmed without a plugins directory",
			gitlabToken: token,
			answers:     " YES \n  https://gitlab.example.com:8443  \n",
			wantURL:     "https://gitlab.example.com:8443",
		},
		{
			name:        "token set and declined",
			gitlabToken: token,
			setup:       disabledConfig,
			answers:     "n\nhttps://gitlab.com\n",
			wantOutput:  question,
			notOutput:   urlQuestion,
		},
		{
			name:        "default answer is no",
			gitlabToken: token,
			setup:       disabledConfig,
			answers:     "\nhttps://gitlab.com\n",
			wantOutput:  question,
			notOutput:   urlQuestion,
		},
		{
			name:        "input ends at the question",
			gitlabToken: token,
			setup:       disabledConfig,
			answers:     "",
			wantOutput:  question,
			notOutput:   urlQuestion,
		},
		{
			name:      "token not set",
			setup:     disabledConfig,
			answers:   "y\nhttps://gitlab.com\n",
			notOutput: question,
		},
		{
			name:        "empty base URL",
			gitlabToken: token,
			setup:       disabledConfig,
			answers:     "y\n\n",
			wantOutput:  emptyURLWarning,
		},
		{
			name:        "blank base URL",
			gitlabToken: token,
			setup:       disabledConfig,
			answers:     "y\n \t \n",
			wantOutput:  emptyURLWarning,
		},
		{
			name:        "input ends at the base URL",
			gitlabToken: token,
			setup:       disabledConfig,
			answers:     "y\n",
			wantOutput:  emptyURLWarning,
		},
		{
			name:        "both tokens set, only GitLab confirmed",
			gitlabToken: token,
			githubToken: token,
			setup:       disabledConfig,
			answers:     "n\ny\nhttps://gitlab.com\n",
			wantURL:     "https://gitlab.com",
		},
		{
			name:        "both tokens set and confirmed",
			gitlabToken: token,
			githubToken: token,
			setup:       disabledConfig,
			answers:     "y\ny\nhttps://gitlab.com\n",
			wantURL:     "https://gitlab.com",
			wantGitHub:  true,
		},
		{
			name:        "plugins directory cannot be created",
			gitlabToken: token,
			setup: func(t *testing.T, pluginsDir string) {
				t.Helper()
				if err := os.WriteFile(pluginsDir, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			answers:    "y\nhttps://gitlab.com\n",
			wantOutput: "Warning: failed to create plugins directory: ",
		},
		{
			name:        "gitlab.yml cannot be written",
			gitlabToken: token,
			setup: func(t *testing.T, pluginsDir string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Join(pluginsDir, "gitlab.yml"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			answers:    "y\nhttps://gitlab.com\n",
			wantOutput: "Warning: failed to save GitLab config: ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GITLAB_TOKEN", tt.gitlabToken)
			t.Setenv("GITHUB_TOKEN", tt.githubToken)

			dir := t.TempDir()
			pluginsDir := filepath.Join(dir, "plugins")
			if tt.setup != nil {
				tt.setup(t, pluginsDir)
			}

			gitlabPath := filepath.Join(pluginsDir, "gitlab.yml")
			before, _ := os.ReadFile(gitlabPath)
			want := string(before)
			if tt.wantURL != "" {
				want = enabledGitLabConfig(t, tt.wantURL)
			}

			// The same answers as in TestRunGitHubPlugin up to the RAG question.
			output := captureStdout(t, func() {
				runWithStdin(t, "\n\n\nn\nn\n"+tt.answers, dir)
			})

			after, _ := os.ReadFile(gitlabPath)
			if got := string(after); got != want {
				t.Errorf("gitlab config = %q, want %q", got, want)
			}
			if strings.Contains(string(after)+output, token) {
				t.Errorf("the raw GITLAB_TOKEN value must not be saved or printed, got:\n%s\n%s", after, output)
			}

			saved := strings.Contains(output, "✓ GitLab configuration saved to "+gitlabPath+"\n")
			if wantSaved := tt.wantURL != ""; saved != wantSaved {
				t.Errorf("confirmation printed = %v, want %v, output:\n%s", saved, wantSaved, output)
			}
			if !strings.Contains(output, tt.wantOutput) {
				t.Errorf("wizard output missing %q, got:\n%s", tt.wantOutput, output)
			}
			if tt.notOutput != "" && strings.Contains(output, tt.notOutput) {
				t.Errorf("wizard output unexpectedly contains %q, got:\n%s", tt.notOutput, output)
			}

			_, err := os.Stat(filepath.Join(pluginsDir, "github.yml"))
			if gotGitHub := err == nil; gotGitHub != tt.wantGitHub {
				t.Errorf("github config saved = %v, want %v", gotGitHub, tt.wantGitHub)
			}
			// The wizard carries on after every one of these answers.
			if _, err := os.Stat(filepath.Join(dir, "config.yml")); err != nil {
				t.Errorf("config.yml was not saved: %v", err)
			}
		})
	}
}

// enabledGitLabConfig returns the gitlab.yml the wizard is expected to write.
func enabledGitLabConfig(t *testing.T, baseURL string) string {
	t.Helper()

	content, err := RenderGitLabConfig(GitLabData{
		Enable:  true,
		BaseURL: baseURL,
		APIKey:  "$env:GITLAB_TOKEN",
	})
	if err != nil {
		t.Fatalf("RenderGitLabConfig() error = %v", err)
	}
	return content
}

// captureStdout returns what run prints to os.Stdout.
func captureStdout(t *testing.T, run func()) string {
	t.Helper()

	file, err := os.Create(filepath.Join(t.TempDir(), "stdout.txt"))
	if err != nil {
		t.Fatalf("failed to create stdout file: %v", err)
	}
	defer file.Close()

	oldStdout := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = oldStdout }()

	run()

	content, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatalf("failed to read stdout file: %v", err)
	}
	return string(content)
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
