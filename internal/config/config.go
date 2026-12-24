package config

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/x/exp/slice"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

const (
	currentVersion = "1.0"
)

// Config is the root configuration structure.
type Config struct {
	cfg       *koanf.Koanf
	profile   string
	configDir string
}

var ErrProfileNotFound = errors.New("profile not found")

// defaultValues returns standard default config values.
func defaultValues() map[string]any {
	defaults := map[string]any{
		"rag.chunk.size":             2048,                    // runes; matches DefaultConfig in internal/chunk
		"rag.chunk.overlap":          256,                     // runes; ~12.5% overlap is the RAG sweet-spot
		"rag.search.limit":           10,                      // top-N results per query
		"rag.search.threshold":       0.40,                    // minimum cosine-similarity score
		"rag.search.multi_query":     2,                       // number of extra query reformulations
		"rag.search.dedup_threshold": 0.95,                    // near-duplicate suppression threshold
		"llm.temperature":            0.9,                     // LLM temperature for response generation
		"llm.top_p":                  0.95,                    // LLM top_p for response generation
		"llm.reasoning_effort":       "high",                  // LLM reasoning effort: low, medium, or high
		"language":                   "english",               // language for agent responses (default: english)
		"rag.store.type":             "chromem",               // default vector store type
		"rag.chromem.data_dir":       "~/.go-magnetar/store",  // default chromem data directory
		"rag.chromem.collection":     "documents",             // default chromem collection name
		"rag.qdrant.connstr":         "http://localhost:6334", // default qdrant connection string
		"rag.qdrant.collection":      "documents",             // default qdrant collection name
		"gitlab.base_url":            "",                      // GitLab base URL (optional)
		"gitlab.api_key":             "",                      // GitLab API key (optional)
		"github.base_url":            "",                      // GitHub base URL (optional)
		"github.access_key":          "",                      // GitHub access key (optional)
		"github.enable":              false,                   // enable GitHub integration (default: false)
		"ssh.enable":                 false,                   // enable SSH execution (default: false)
		"ssh.user":                   "",                      // SSH username (optional, defaults to current user)
		"ssh.key":                    "~/.ssh/id_rsa",         // SSH private key path (optional)
		"ssh.password":               "",                      // SSH password (optional)
		"ssh.use_ssh_agent":          false,                   // use ssh-agent for authentication (default: false)
		"ssh.remote_dir":             "",                      // remote working directory (optional, default: $HOME)
		"ssh.timeout":                120,                     // SSH command timeout in seconds (default: 120)
		"imap.port":                  993,                     // IMAPS server port
		"imap.encryption":            "tls",                   // default IMAP encryption mode
		"imap.folder":                "INBOX",                 // default IMAP mailbox
		"compact.mode":               "soft",                  // compacting strategy: soft or compact (default: soft)
		"compact.threshold_ratio":    0.8,                     // ratio of llm.context for compaction threshold (default: 0.8 = 80%)
		"compact.save_tail":          6,                       // trailing messages preserved unchanged in soft mode (default: 6)
		"web.proxy.http":             os.Getenv("HTTP_PROXY"),
		"web.proxy.https":            os.Getenv("HTTPS_PROXY"),
		"web.proxy.noproxy":          os.Getenv("NO_PROXY"),
		"mcp.mode":                   "stdio", // MCP mode: stdio | http (default: stdio)
		"mcp.server.host":            "",      // host for HTTP server (default: empty for stdio)
		"mcp.server.port":            12123,   // port for HTTP server (default: 12123)
		"mcp.server.cert":            "",      // path to TLS certificate (empty for HTTP, required for HTTPS)
		"mcp.server.key":             "",      // path to TLS private key (empty for HTTP, required for HTTPS)
		"mcp.server.tls":             false,   // enable TLS encryption (default: false)
		"mcp.server.endpoint":        "/mcp",  // HTTP endpoint path (default: /mcp)
		"acp.mode":                   "stdio", // ACP mode: stdio | http (default: stdio)
		"acp.server.host":            "",      // host for ACP HTTP server (default: empty)
		"acp.server.port":            12124,   // port for ACP HTTP server (default: 12124)
		"acp.server.cert":            "",      // path to TLS certificate (empty for HTTP, required for HTTPS)
		"acp.server.key":             "",      // path to TLS private key (empty for HTTP, required for HTTPS)
		"acp.server.tls":             false,   // enable TLS encryption (default: false)
		"acp.server.endpoint":        "/acp",  // HTTP endpoint path (default: /acp)
		"acp.session.max_sessions":   30,      // max ACP sessions kept in memory and on disk, most recently active (default: 30; 0 disables retention)
		"beep.enable":                false,   // enable beep notification on long response times (default: false)
		"beep.timeout":               "30s",   // duration threshold for beep trigger (default: 30s)
		"guard.enable":               true,    // enable security guards (default: true)
		"exec.timeout":               "15m",   // timeout for command execution (default: 15m)
	}

	if currentUser, err := user.Current(); err == nil {
		defaults["ssh.user"] = currentUser.Username
	}

	return defaults
}

// Load reads and parses a YAML config file at the given path.
func Load(path string) (*Config, error) {
	k := koanf.New(".")

	// defaults holds default config values that are applied before the
	// YAML file is loaded, so the user doesn't need to set them.
	defaults := defaultValues()

	if err := k.Load(confmap.Provider(defaults, "."), nil); err != nil {
		return nil, fmt.Errorf("config: failed to load defaults: %w", err)
	}

	// Load main config file (overrides defaults)
	if err := k.Load(file.Provider(path), yaml.Parser()); err != nil {
		return nil, fmt.Errorf("config: failed to load %q: %w", path, err)
	}

	envOpt := env.Opt{
		Prefix: "MAGNETAR_",
		TransformFunc: func(key, value string) (string, any) {
			cleanedKey := strings.ReplaceAll(
				strings.ToLower(strings.TrimPrefix(key, "MAGNETAR_")),
				"_",
				".",
			)

			return cleanedKey, value
		},
	}

	if err := k.Load(env.Provider(".", envOpt), nil); err != nil {
		return nil, fmt.Errorf("config: failed to load envs: %w", err)
	}

	if ver := k.String("version"); ver != currentVersion {
		return nil, fmt.Errorf("config: unsupported config version %q", ver)
	}

	configDir := filepath.Dir(path)
	pluginDir := filepath.Join(configDir, "plugins")

	if items, err := os.ReadDir(pluginDir); err == nil {
		// Load plugin files (override main values)
		for _, includePath := range items {
			if includePath.IsDir() || !strings.HasSuffix(includePath.Name(), ".yml") {
				continue
			}
			includeAbsPath, err := filepath.Abs(filepath.Join(pluginDir, includePath.Name()))
			if err != nil {
				return nil, fmt.Errorf("config: failed to resolve include path %q: %w", includePath, err)
			}

			if err := k.Load(file.Provider(includeAbsPath), yaml.Parser()); err != nil {
				return nil, fmt.Errorf("config: failed to load include %q: %w", includeAbsPath, err)
			}
		}
	}

	return &Config{
		cfg:       k,
		profile:   k.String("profile"),
		configDir: configDir,
	}, nil
}

func (c *Config) Profiles() []string {
	list := c.cfg.MapKeys("profiles")
	sort.Strings(list)
	return list
}

// String returns the string value for the given key.
func (c *Config) String(key string) string {
	return ResolveEnvVars(c.cfg.String(c.calcKey(key)), c.configDir)
}

// Bool returns the boolean value for the given key.
func (c *Config) Bool(key string) bool {
	return c.cfg.Bool(c.calcKey(key))
}

// Int returns the integer value for the given key.
func (c *Config) Int(key string) int {
	return c.cfg.Int(c.calcKey(key))
}

// Float64 returns the float64 value for the given key.
func (c *Config) Float64(key string) float64 {
	return c.cfg.Float64(c.calcKey(key))
}

// Map returns the map[string]string value for the given key.
func (c *Config) Map(key string) map[string]string {
	return c.cfg.StringMap(c.calcKey(key))
}

// Strings returns the string slice value for the given key.
func (c *Config) Strings(key string) []string {
	values := c.cfg.Strings(c.calcKey(key))
	result := make([]string, len(values))
	for i, v := range values {
		result[i] = ResolveEnvVars(v, c.configDir)
	}
	return result
}

// String returns the string value for the given key.
func (c *Config) ProfileParamString(key string) string {
	return c.String(c.makeProfileKey(key))
}

// Bool returns the boolean value for the given key.
func (c *Config) ProfileParamBool(key string) bool {
	return c.Bool(c.makeProfileKey(key))
}

// Int returns the integer value for the given key.
func (c *Config) ProfileParamInt(key string) int {
	return c.Int(c.makeProfileKey(key))
}

// Float64 returns the float64 value for the given key.
func (c *Config) ProfileParamFloat64(key string) float64 {
	return c.Float64(c.makeProfileKey(key))
}

// SetProfile sets the profile name to use for parameter lookup.
func (c *Config) SetProfile(profile string) error {
	profiles := c.Profiles()

	if slice.ContainsAny(profiles, profile) {
		// String("profile") reads the koanf key, so it has to follow the switch too.
		if err := c.cfg.Set("profile", profile); err != nil {
			return err
		}
		c.profile = profile
		return nil
	}

	return ErrProfileNotFound
}

// Profile returns the current profile name.
func (c *Config) Profile() string {
	return c.profile
}

func (c *Config) makeProfileKey(key string) string {
	if c.profile == "" {
		return key
	}
	return fmt.Sprintf("profiles.%s.%s", c.profile, key)
}

func (c *Config) calcKey(key string) string {
	replaced := strings.ReplaceAll(key, "_", ".")
	if c.cfg.Exists(replaced) {
		return replaced
	}
	return key
}

// Copy creates a full copy of the current config.
func (c *Config) Copy() *Config {
	return &Config{
		cfg:       c.cfg.Copy(),
		profile:   c.profile,
		configDir: c.configDir,
	}
}

func (c *Config) Duration(key string) time.Duration {
	return c.cfg.Duration(c.calcKey(key))
}

func (c *Config) ProfileParamDuration(key string) time.Duration {
	return c.Duration(c.makeProfileKey(key))
}

// ConfigDir returns the directory containing the configuration file.
func (c *Config) ConfigDir() string {
	return c.configDir
}
