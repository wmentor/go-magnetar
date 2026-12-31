package configure

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
	"go.yaml.in/yaml/v3"
)

const (
	apiTestTimeout = 30 * time.Second
)

var (
	ErrLoadConfig  = errors.New("failed to load config")
	ErrSaveConfig  = errors.New("failed to save config")
	ErrTestAPI     = errors.New("API test failed")
	ErrNoConfigDir = errors.New("config directory not specified")
	// ErrSetupNotVerified is returned when the wizard finishes but the LLM
	// API test never succeeded. The configuration is saved, but the
	// non-zero exit tells ACP terminal-auth clients the setup failed.
	ErrSetupNotVerified = errors.New("setup finished without a verified API connection")
)

// Load reads the configuration from the specified file path.
// If the file does not exist, it returns a default configuration.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultConfig(), nil
		}
		return nil, fmt.Errorf("%w: %w", ErrLoadConfig, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLoadConfig, err)
	}

	// Ensure default profile exists, with the settings of a new install
	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]Profile)
	}
	if profile := cfg.Profiles["default"]; profile.LLM == (LLMConfig{}) {
		profile.LLM = LLMConfig{
			BaseURL:     "https://api.openai.com/v1",
			Model:       "gpt-4o",
			Context:     128000,
			Temperature: 0.3,
			TopP:        0.95,
		}
		cfg.Profiles["default"] = profile
	}

	return &cfg, nil
}

// Save writes the LLM settings of the default profile to the config file and
// makes this profile the active one. If the user has settings of their own in
// the file, the rest of it stays. Otherwise it is written from the template.
func Save(path string, cfg *Config) error {
	// Extract LLM data from default profile
	llm := cfg.Profiles["default"].LLM
	data := ConfigData{
		BaseURL: llm.BaseURL,
		APIKey:  llm.APIKey,
		Model:   llm.Model,
		Context: llm.Context,
	}

	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("%w: %w", ErrSaveConfig, err)
	}

	var content string
	if isNew(path, old) {
		content, err = RenderConfig(data)
	} else {
		content, err = updateConfig(old, llm)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSaveConfig, err)
	}

	if content == string(old) {
		return nil
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("%w: %w", ErrSaveConfig, err)
	}

	return nil
}

// defaultConfig returns a configuration with sensible defaults.
func defaultConfig() *Config {
	return &Config{
		Version:  "1.0",
		Language: "english",
		Verbose:  true,
		Exec: ExecConfig{
			Timeout: "15m",
		},
		Profile: "default",
		Profiles: map[string]Profile{
			"default": {
				LLM: LLMConfig{
					BaseURL:         "https://api.openai.com/v1",
					Model:           "gpt-4o",
					Context:         128000,
					Temperature:     0.9,
					TopP:            0.95,
					ReasoningEffort: "high",
				},
			},
		},
		Beep: BeepConfig{
			Enable:  false,
			Timeout: "30s",
		},
		Compact: CompactConfig{
			Mode:      "soft",
			Threshold: 0,
			SaveTail:  6,
		},
	}
}

// Run executes the interactive configuration wizard.
// It loads the existing config, prompts for LLM settings, tests the API,
// and saves the updated configuration.
func Run(configDir string) error {
	if configDir == "" {
		return ErrNoConfigDir
	}

	configPath := filepath.Join(configDir, "config.yml")

	// Load existing configuration
	cfg, err := Load(configPath)
	if err != nil {
		return err
	}

	// Get default profile LLM config
	profile := cfg.Profiles["default"]
	llm := &profile.LLM

	fmt.Println("Configuration wizard")
	fmt.Println()
	fmt.Println("Current settings will be shown in brackets.")
	fmt.Println("Press Enter to keep the current value.")
	fmt.Println()
	fmt.Println("Tip: Use $env:VAR_NAME syntax to reference environment variables")
	fmt.Println("     (e.g., $env:OPENAI_API_KEY) instead of storing secrets in config.")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)

	// apiVerified tracks whether the LLM API test succeeded. The wizard
	// exits with a non-zero status when the credentials were never
	// verified, so ACP terminal-auth clients treat the setup as failed
	// (exit status zero signals success, per the ACP terminal auth flow).
	apiVerified := false

	// Retry loop for API test failures
	for {
		// Prompt for API key
		displayKey := maskAPIKey(llm.APIKey)
		fmt.Printf("API key [%s]\n", displayKey)
		fmt.Print("Enter API key (or press Enter to keep current): ")
		if scanner.Scan() {
			newAPIKey := strings.TrimSpace(scanner.Text())
			if newAPIKey != "" {
				llm.APIKey = newAPIKey
			}
		}

		// Prompt for base URL
		if llm.BaseURL == "" {
			llm.BaseURL = "https://api.openai.com/v1"
		}
		fmt.Printf("Base URL [%s]\n", llm.BaseURL)
		fmt.Print("Enter base URL (or press Enter to keep current): ")
		if scanner.Scan() {
			newBaseURL := strings.TrimSpace(scanner.Text())
			if newBaseURL != "" {
				llm.BaseURL = newBaseURL
			}
		}

		// Prompt for model
		if llm.Model == "" {
			llm.Model = "gpt-4o"
		}

		// Try to fetch available models from API
		fmt.Println()
		fmt.Println("Fetching available models...")
		finalAPIKeyForModels := resolveEnvVars(llm.APIKey)
		models, err := fetchModels(llm.BaseURL, finalAPIKeyForModels)

		if err != nil { //nolint:nestif // later.
			fmt.Printf("Warning: could not fetch models: %v\n", err)
			fmt.Printf("Model [%s]\n", llm.Model)
			fmt.Print("Enter model name (or press Enter to keep current): ")
			if scanner.Scan() {
				newModel := strings.TrimSpace(scanner.Text())
				if newModel != "" {
					llm.Model = newModel
				}
			}
		} else if len(models) == 0 {
			fmt.Println("No models available from API")
			fmt.Printf("Model [%s]\n", llm.Model)
			fmt.Print("Enter model name (or press Enter to keep current): ")
			if scanner.Scan() {
				newModel := strings.TrimSpace(scanner.Text())
				if newModel != "" {
					llm.Model = newModel
				}
			}
		} else {
			// Display available models
			fmt.Printf("\nAvailable models (%d):\n", len(models))
			for i, model := range models {
				// Use max_model_len from API if available, otherwise fallback to known contexts
				ctx := model.MaxModelLen
				if ctx == 0 {
					ctx = model.ContextLength
				}
				if ctx == 0 {
					ctx = getModelContext(model.ID)
				}

				if ctx > 0 {
					fmt.Printf("  %d. %s (context: %d tokens)\n", i+1, model.ID, ctx)
				} else {
					fmt.Printf("  %d. %s\n", i+1, model.ID)
				}
			}

			fmt.Printf("\nModel [%s]\n", llm.Model)
			fmt.Print("Enter model number or name (or press Enter to keep current): ")
			if scanner.Scan() {
				input := strings.TrimSpace(scanner.Text())
				if input != "" {
					// Try to parse as number
					if num, err := parseInt(input); err == nil && num > 0 && num <= len(models) {
						llm.Model = models[num-1].ID
					} else {
						// Use as model name
						llm.Model = input
					}
				}
			}
		}

		// Auto-detect context size: first try to get from API response, then from known models
		if ctx := getModelContextFromAPI(models, llm.Model); ctx > 0 {
			llm.Context = ctx
			fmt.Printf("✓ Auto-detected context size for %s: %d tokens\n", llm.Model, ctx)
		} else if ctx := getModelContext(llm.Model); ctx > 0 {
			llm.Context = ctx
			fmt.Printf("✓ Auto-detected context size for %s: %d tokens\n", llm.Model, ctx)
		}

		fmt.Println()
		fmt.Println("Testing API connection...")

		// Test API connectivity
		finalAPIKey := resolveEnvVars(llm.APIKey)

		if err := testAPI(llm.BaseURL, finalAPIKey, llm.Model); err != nil {
			fmt.Printf("API test failed: %v\n", err)
			fmt.Print("Do you want to change parameters? (y/n): ")
			if scanner.Scan() {
				retry := strings.TrimSpace(scanner.Text())
				if strings.EqualFold(retry, "y") || strings.EqualFold(retry, "yes") {
					fmt.Println()
					continue // Loop back to prompts
				}
			}
			// User doesn't want to retry, continue to save
		} else {
			fmt.Println("✓ API test successful")
			apiVerified = true
		}

		// Break out of retry loop
		break
	}

	// Save updated LLM config back to profile
	cfg.Profiles["default"] = profile

	// RAG configuration
	fmt.Println()
	fmt.Print("Do you want to configure RAG (document embeddings)? (y/n) [n]: ")
	configureRAG := false
	if scanner.Scan() {
		answer := strings.TrimSpace(scanner.Text())
		configureRAG = strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
	}

	if configureRAG { //nolint:nestif // ok.
		// Load or create RAG plugin config
		pluginsDir := filepath.Join(configDir, "plugins")
		ragConfigPath := filepath.Join(pluginsDir, "rag.yml")

		ragCfg, err := loadRagConfig(ragConfigPath)
		if err != nil {
			fmt.Printf("Warning: failed to load RAG config: %v\n", err)
			ragCfg = defaultRagConfig()
		}

		// Ensure rag.enable is set to true
		ragCfg.Enable = true

		fmt.Println()
		fmt.Println("RAG Embedding Configuration")
		fmt.Println()

		// Prompt for embedding API key
		displayRAGKey := maskAPIKey(ragCfg.LLM.APIKey)
		fmt.Printf("Embedding API key [%s]\n", displayRAGKey)
		fmt.Print("Enter API key (or press Enter to keep current): ")
		if scanner.Scan() {
			newRAGAPIKey := strings.TrimSpace(scanner.Text())
			if newRAGAPIKey != "" {
				ragCfg.LLM.APIKey = newRAGAPIKey
			}
		}

		// Prompt for embedding base URL
		if ragCfg.LLM.BaseURL == "" {
			ragCfg.LLM.BaseURL = llm.BaseURL
			if ragCfg.LLM.BaseURL == "" {
				ragCfg.LLM.BaseURL = "https://api.openai.com/v1"
			}
		}
		fmt.Printf("Embedding Base URL [%s]\n", ragCfg.LLM.BaseURL)
		fmt.Print("Enter base URL (or press Enter to keep current): ")
		if scanner.Scan() {
			newRAGBaseURL := strings.TrimSpace(scanner.Text())
			if newRAGBaseURL != "" {
				ragCfg.LLM.BaseURL = newRAGBaseURL
			}
		}

		// Prompt for embedding model
		if ragCfg.LLM.Model == "" {
			ragCfg.LLM.Model = "text-embedding-3-small"
		}
		fmt.Printf("Embedding Model [%s]\n", ragCfg.LLM.Model)
		fmt.Print("Enter model name (or press Enter to keep current): ")
		if scanner.Scan() {
			newRAGModel := strings.TrimSpace(scanner.Text())
			if newRAGModel != "" {
				ragCfg.LLM.Model = newRAGModel
			}
		}

		// Prompt for vector size
		if ragCfg.LLM.VectorSize == 0 {
			// Default based on model
			if ragCfg.LLM.Model == "text-embedding-3-small" || ragCfg.LLM.Model == "text-embedding-3-large" {
				ragCfg.LLM.VectorSize = 1536
			} else {
				ragCfg.LLM.VectorSize = 1536 // default fallback
			}
		}
		fmt.Printf("Vector Size [%d]\n", ragCfg.LLM.VectorSize)
		fmt.Print("Enter vector size (or press Enter to keep current): ")
		if scanner.Scan() {
			newVectorSize := strings.TrimSpace(scanner.Text())
			if newVectorSize != "" {
				if size, err := parseInt(newVectorSize); err == nil && size > 0 {
					ragCfg.LLM.VectorSize = size
				}
			}
		}

		fmt.Println()
		fmt.Println("Testing embedding API connection...")

		// Test embedding API connectivity
		finalRAGAPIKey := resolveEnvVars(ragCfg.LLM.APIKey)

		if err := testEmbeddingAPI(ragCfg.LLM.BaseURL, finalRAGAPIKey, ragCfg.LLM.Model); err != nil {
			fmt.Printf("Embedding API test failed: %v\n", err)
			fmt.Println("You can fix this later by editing the config file manually.")
		} else {
			fmt.Println("✓ Embedding API test successful")
		}

		// Save RAG plugin config
		if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
			fmt.Printf("Warning: failed to create plugins directory: %v\n", err)
		} else if err := saveRagConfig(ragConfigPath, ragCfg, configDir); err != nil {
			fmt.Printf("Warning: failed to save RAG config: %v\n", err)
		} else {
			fmt.Printf("✓ RAG configuration saved to %s\n", ragConfigPath)
		}
	}

	// GitHub plugin configuration (offered only when GITHUB_TOKEN is set
	// in the environment; the generated config references the variable
	// via $env:GITHUB_TOKEN so the token itself is never written to disk).
	if os.Getenv("GITHUB_TOKEN") != "" {
		fmt.Println()
		fmt.Print("GITHUB_TOKEN detected. Configure GitHub plugin? (y/n) [n]: ")
		configureGitHub := false
		if scanner.Scan() {
			answer := strings.TrimSpace(scanner.Text())
			configureGitHub = strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
		}

		if configureGitHub {
			pluginsDir := filepath.Join(configDir, "plugins")
			githubConfigPath := filepath.Join(pluginsDir, "github.yml")

			if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
				fmt.Printf("Warning: failed to create plugins directory: %v\n", err)
			} else if err := saveGitHubConfig(githubConfigPath, defaultGitHubData()); err != nil {
				fmt.Printf("Warning: failed to save GitHub config: %v\n", err)
			} else {
				fmt.Printf("✓ GitHub configuration saved to %s\n", githubConfigPath)
			}
		}
	}

	// GitLab plugin configuration (offered only when GITLAB_TOKEN is set
	// in the environment; the generated config references the variable
	// via $env:GITLAB_TOKEN so the token itself is never written to disk).
	if os.Getenv("GITLAB_TOKEN") != "" {
		fmt.Println()
		fmt.Print("GITLAB_TOKEN detected. Configure GitLab plugin? (y/n) [n]: ")
		configureGitLab := false
		if scanner.Scan() {
			answer := strings.TrimSpace(scanner.Text())
			configureGitLab = strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
		}

		if configureGitLab {
			fmt.Print("Enter GitLab base URL (e.g. https://gitlab.com): ")
			baseURL := ""
			if scanner.Scan() {
				baseURL = strings.TrimSpace(scanner.Text())
			}

			pluginsDir := filepath.Join(configDir, "plugins")
			gitlabConfigPath := filepath.Join(pluginsDir, "gitlab.yml")

			// The plugin stays off without a base URL, so an empty one is reported, not saved.
			if baseURL == "" {
				fmt.Println("Warning: GitLab base URL is empty, GitLab config not saved")
			} else if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
				fmt.Printf("Warning: failed to create plugins directory: %v\n", err)
			} else if err := saveGitLabConfig(gitlabConfigPath, defaultGitLabData(baseURL)); err != nil {
				fmt.Printf("Warning: failed to save GitLab config: %v\n", err)
			} else {
				fmt.Printf("✓ GitLab configuration saved to %s\n", gitlabConfigPath)
			}
		}
	}

	// Ensure config directory exists (handles fresh installs)
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Save configuration
	if err := Save(configPath, cfg); err != nil {
		return err
	}

	fmt.Println()
	fmt.Printf("✓ Configuration saved to %s\n", configPath)

	if !apiVerified {
		// Non-zero exit signals a failed setup to ACP terminal-auth
		// clients: the configuration was saved but never verified.
		return ErrSetupNotVerified
	}

	return nil
}

// testAPI verifies API connectivity by making a simple chat completion request.
func testAPI(baseURL, apiKey, model string) error {
	if apiKey == "" || apiKey == "YOUR_API_KEY" {
		return errors.New("API key is not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), apiTestTimeout)
	defer cancel()

	config := openai.DefaultConfig(apiKey)
	config.BaseURL = baseURL

	client := openai.NewClientWithConfig(config)

	// Make a minimal request to test connectivity
	req := openai.ChatCompletionRequest{
		Model: model,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleUser,
				Content: "Hi",
			},
		},
		MaxTokens: 5,
	}

	_, err := client.CreateChatCompletion(ctx, req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTestAPI, err)
	}

	return nil
}

// resolveEnvVars resolves $env:VAR_NAME references in a string.
// If the value starts with "$env:", the environment variable is looked up.
// Otherwise, the value is returned as-is.
func resolveEnvVars(value string) string {
	if !strings.HasPrefix(value, "$env:") {
		return value
	}
	envName := strings.TrimPrefix(value, "$env:")
	return os.Getenv(envName)
}

// maskAPIKey masks the API key for display, showing only the last 4 characters.
func maskAPIKey(key string) string {
	if key == "" || key == "YOUR_API_KEY" {
		return "not set"
	}
	if len(key) <= 4 {
		return "****"
	}
	return "****" + key[len(key)-4:]
}

// loadRagConfig loads the RAG plugin configuration from a YAML file.
// Returns a default configuration if the file doesn't exist.
func loadRagConfig(path string) (*RagConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultRagConfig(), nil
		}
		return nil, fmt.Errorf("failed to read RAG config: %w", err)
	}

	var cfg RagConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse RAG config: %w", err)
	}

	return &cfg, nil
}

// saveRagConfig saves the RAG plugin configuration to a YAML file using template.
func saveRagConfig(path string, cfg *RagConfig, configDir string) error {
	data := RagData{
		BaseURL:    cfg.LLM.BaseURL,
		APIKey:     cfg.LLM.APIKey,
		Model:      cfg.LLM.Model,
		VectorSize: cfg.LLM.VectorSize,
		DataDir:    filepath.Join(configDir, "store"),
	}

	content, err := RenderRagConfig(data)
	if err != nil {
		return fmt.Errorf("failed to render RAG config: %w", err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("failed to write RAG config: %w", err)
	}

	return nil
}

// defaultGitHubData returns the default GitHub plugin configuration data.
// The API key references the GITHUB_TOKEN environment variable so the
// token itself is never written to the config file.
func defaultGitHubData() GitHubData {
	return GitHubData{ //nolint:gosec // a reference to the variable, not a credential.
		Enable:  true,
		BaseURL: "https://api.github.com",
		APIKey:  "$env:GITHUB_TOKEN",
	}
}

// saveGitHubConfig saves the GitHub plugin configuration to a YAML file using template.
func saveGitHubConfig(path string, data GitHubData) error {
	content, err := RenderGitHubConfig(data)
	if err != nil {
		return fmt.Errorf("failed to render GitHub config: %w", err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("failed to write GitHub config: %w", err)
	}

	return nil
}

// defaultGitLabData returns the GitLab plugin configuration data for the
// given base URL. The API key references the GITLAB_TOKEN environment
// variable so the token itself is never written to the config file.
func defaultGitLabData(baseURL string) GitLabData {
	return GitLabData{ //nolint:gosec // a reference to the variable, not a credential.
		Enable:  true,
		BaseURL: baseURL,
		APIKey:  "$env:GITLAB_TOKEN",
	}
}

// saveGitLabConfig saves the GitLab plugin configuration to a YAML file using template.
func saveGitLabConfig(path string, data GitLabData) error {
	content, err := RenderGitLabConfig(data)
	if err != nil {
		return fmt.Errorf("failed to render GitLab config: %w", err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("failed to write GitLab config: %w", err)
	}

	// WriteFile doesn't change the mode of a file that already exists.
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("failed to set GitLab config mode: %w", err)
	}

	return nil
}

// defaultRagConfig returns a default RAG configuration.
func defaultRagConfig() *RagConfig {
	return &RagConfig{
		Enable: false,
		Store: StoreConfig{
			Type: "chromem",
		},
		Chunk: ChunkConfig{
			Size:    2048,
			Overlap: 256,
		},
		Search: SearchConfig{
			Limit:          10,
			Threshold:      0.40,
			MultiQuery:     2,
			DedupThreshold: 0.95,
		},
		Qdrant: QdrantConfig{
			ConnStr:    "http://localhost:6334",
			Collection: "documents",
		},
		Chromem: ChromemConfig{
			DataDir:    "~/.go-magnetar/store",
			Collection: "documents",
		},
		LLM: RagLLMConfig{
			BaseURL:    "https://api.openai.com/v1",
			APIKey:     "",
			Model:      "text-embedding-3-small",
			VectorSize: 1536,
		},
	}
}

// parseInt parses a string to int.
func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

// knownModelContexts contains context sizes for well-known models.
var knownModelContexts = map[string]int{
	// GPT-4 models
	"gpt-4":                  8192,
	"gpt-4-32k":              32768,
	"gpt-4-turbo":            128000,
	"gpt-4-turbo-preview":    128000,
	"gpt-4-0125-preview":     128000,
	"gpt-4-1106-preview":     128000,
	"gpt-4-vision-preview":   128000,
	"gpt-4o":                 128000,
	"gpt-4o-2024-05-13":      128000,
	"gpt-4o-mini":            128000,
	"gpt-4o-mini-2024-07-18": 128000,

	// GPT-3.5 models
	"gpt-3.5-turbo":          16385,
	"gpt-3.5-turbo-16k":      16385,
	"gpt-3.5-turbo-0125":     16385,
	"gpt-3.5-turbo-1106":     16385,
	"gpt-3.5-turbo-instruct": 4096,

	// O1 models
	"o1":                    200000,
	"o1-2024-12-17":         200000,
	"o1-mini":               128000,
	"o1-mini-2024-09-12":    128000,
	"o1-preview":            128000,
	"o1-preview-2024-09-12": 128000,

	// O3 models
	"o3-mini":            200000,
	"o3-mini-2025-01-31": 200000,
}

// getModelContext returns the context size for a known model, or 0 if unknown.
func getModelContext(model string) int {
	if ctx, ok := knownModelContexts[model]; ok {
		return ctx
	}
	return 0
}

// getModelContextFromAPI extracts context size from API response for a specific model.
func getModelContextFromAPI(models []ModelInfo, modelID string) int {
	for _, model := range models {
		if model.ID == modelID {
			// Prefer max_model_len, fallback to context_length
			if model.MaxModelLen > 0 {
				return model.MaxModelLen
			}
			if model.ContextLength > 0 {
				return model.ContextLength
			}
		}
	}
	return 0
}

// ModelInfo contains information about a model from the API.
type ModelInfo struct {
	ID            string `json:"id"`
	MaxModelLen   int    `json:"max_model_len,omitempty"`
	ContextLength int    `json:"context_length,omitempty"`
}

// ModelsResponse represents the response from /models endpoint.
type ModelsResponse struct {
	Data []ModelInfo `json:"data"`
}

// fetchModels retrieves the list of available models from the API.
func fetchModels(baseURL, apiKey string) ([]ModelInfo, error) {
	if apiKey == "" || apiKey == "YOUR_API_KEY" {
		return nil, errors.New("API key is not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), apiTestTimeout)
	defer cancel()

	// Make direct HTTP request to get full model info
	url := strings.TrimSuffix(baseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch models: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var modelsResp ModelsResponse
	if err := json.Unmarshal(body, &modelsResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	// Sort models by ID for better UX
	sort.Slice(modelsResp.Data, func(i, j int) bool {
		return modelsResp.Data[i].ID < modelsResp.Data[j].ID
	})

	return modelsResp.Data, nil
}

// testEmbeddingAPI verifies embedding API connectivity by making a simple embedding request.
func testEmbeddingAPI(baseURL, apiKey, model string) error {
	if apiKey == "" || apiKey == "YOUR_API_KEY" {
		return errors.New("API key is not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), apiTestTimeout)
	defer cancel()

	config := openai.DefaultConfig(apiKey)
	config.BaseURL = baseURL

	client := openai.NewClientWithConfig(config)

	// Make a minimal embedding request to test connectivity
	req := openai.EmbeddingRequest{
		Input: []string{"test"},
		Model: openai.EmbeddingModel(model),
	}

	_, err := client.CreateEmbeddings(ctx, req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTestAPI, err)
	}

	return nil
}
