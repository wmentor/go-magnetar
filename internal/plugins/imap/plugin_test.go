package imapplugin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/mask"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
)

func TestInitRegistersToolsOnlyWhenEnabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config string
		want   []string
	}{
		{name: "disabled by default", config: "version: '1.0'\n"},
		{name: "explicitly disabled", config: "version: '1.0'\nimap:\n  enable: false\n"},
		{name: "enabled", config: "version: '1.0'\nimap:\n  enable: true\n", want: []string{"imap_list_folders", "imap_read", "imap_search"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "config.yml")
			require.NoError(t, os.WriteFile(path, []byte(tt.config), 0o600))
			cfg, err := config.Load(path)
			require.NoError(t, err)
			assert.Equal(t, 993, cfg.Int("imap.port"))
			assert.Equal(t, "tls", cfg.String("imap.encryption"))
			assert.Equal(t, "INBOX", cfg.String("imap.folder"))
			state := &plugin.State{Config: cfg, ToolStore: tools.NewStore(mask.NewService(cfg))}
			require.NoError(t, (&Plugin{}).Init(state, nil))

			names := make([]string, 0, len(state.ToolStore.Tools()))
			for _, tool := range state.ToolStore.Tools() {
				names = append(names, tool.Name)
			}
			assert.ElementsMatch(t, tt.want, names)
		})
	}
}
