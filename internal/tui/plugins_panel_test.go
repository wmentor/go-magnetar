package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/config"
)

func createTestConfig(t *testing.T, yamlContent string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(yamlContent), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestGetEnabledPlugins(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		config   string
		expected []string
	}{
		{
			name: "no plugins enabled",
			config: `version: "1.0"
profile: default
web:
  disable:
    fetch: true
    search: true
`,
			expected: []string{},
		},
		{
			name: "confluence enabled",
			config: `version: "1.0"
profile: default
confluence:
  base_url: https://confluence.example.com
  enable: true
web:
  disable:
    fetch: true
    search: true
`,
			expected: []string{"confluence"},
		},
		{
			name: "multiple plugins enabled",
			config: `version: "1.0"
profile: default
confluence:
  base_url: https://confluence.example.com
  enable: true
github:
  base_url: https://github.example.com
  enable: true
rag:
  llm:
    base_url: https://api.openai.com
  enable: true
web:
  disable:
    fetch: true
    search: true
`,
			expected: []string{"confluence", "github", "rag"},
		},
		{
			name: "plugin disabled even with base_url",
			config: `version: "1.0"
profile: default
confluence:
  base_url: https://confluence.example.com
  enable: false
web:
  disable:
    fetch: true
    search: true
`,
			expected: []string{},
		},
		{
			name: "guard plugin enabled",
			config: `version: "1.0"
profile: default
guard:
  enable: true
web:
  disable:
    fetch: true
    search: true
`,
			expected: []string{"guard"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := createTestConfig(t, tt.config)
			plugins := getEnabledPlugins(cfg)

			if len(plugins) != len(tt.expected) {
				t.Errorf("expected %d plugins, got %d", len(tt.expected), len(plugins))
				return
			}

			for i, expectedName := range tt.expected {
				if plugins[i].name != expectedName {
					t.Errorf("expected plugin %d to be %s, got %s", i, expectedName, plugins[i].name)
				}
				if !plugins[i].enabled {
					t.Errorf("expected plugin %s to be enabled", expectedName)
				}
			}
		})
	}
}

func TestPluginsPanelRender(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		plugins  []pluginInfo
		width    int
		height   int
		readOnly bool
		contains []string
	}{
		{
			name:     "empty plugins list",
			plugins:  []pluginInfo{},
			width:    30,
			height:   10,
			readOnly: false,
			contains: []string{
				"Plugins",
				"No plugins enabled",
			},
		},
		{
			name: "single plugin",
			plugins: []pluginInfo{
				{name: "confluence", icon: "📚", enabled: true},
			},
			width:    30,
			height:   10,
			readOnly: false,
			contains: []string{
				"Plugins",
				"●",
				"confluence",
			},
		},
		{
			name: "multiple plugins",
			plugins: []pluginInfo{
				{name: "confluence", icon: "📚", enabled: true},
				{name: "github", icon: "🐙", enabled: true},
				{name: "rag", icon: "🧠", enabled: true},
			},
			width:    30,
			height:   10,
			readOnly: false,
			contains: []string{
				"Plugins",
				"●",
				"confluence",
				"github",
				"rag",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			panel := &pluginsPanel{
				plugins: tt.plugins,
			}

			result := panel.render(tt.width, tt.height, tt.readOnly)

			for _, expected := range tt.contains {
				if !strings.Contains(result, expected) {
					t.Errorf("expected output to contain %q, but it didn't.\nOutput:\n%s", expected, result)
				}
			}
		})
	}
}

func TestPluginsPanelRenderWithReadOnly(t *testing.T) {
	t.Parallel()

	panel := &pluginsPanel{
		plugins: []pluginInfo{
			{name: "confluence", icon: "📚", enabled: true},
		},
	}

	// Test with ReadOnly = false
	resultNormal := panel.render(30, 10, false)
	if !strings.Contains(resultNormal, "●") {
		t.Error("expected output to contain dot indicator")
	}

	// Test with ReadOnly = true
	resultReadOnly := panel.render(30, 10, true)
	if !strings.Contains(resultReadOnly, "●") {
		t.Error("expected output to contain dot indicator in read-only mode")
	}

	// Both should render successfully with the dot indicator
	// The actual color difference is handled by lipgloss ANSI codes
}

func TestNewPluginsPanel(t *testing.T) {
	t.Parallel()

	yamlContent := `version: "1.0"
profile: default
confluence:
  base_url: https://confluence.example.com
  enable: true
github:
  base_url: https://github.example.com
  enable: true
web:
  disable:
    fetch: true
    search: true
`
	cfg := createTestConfig(t, yamlContent)
	panel := newPluginsPanel(cfg)

	if panel == nil {
		t.Fatal("expected non-nil panel")
	}

	if len(panel.plugins) != 2 {
		t.Errorf("expected 2 plugins, got %d", len(panel.plugins))
	}

	if panel.plugins[0].name != "confluence" {
		t.Errorf("expected first plugin to be confluence, got %s", panel.plugins[0].name)
	}

	if panel.plugins[1].name != "github" {
		t.Errorf("expected second plugin to be github, got %s", panel.plugins[1].name)
	}
}
