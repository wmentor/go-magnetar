package editplugin

import (
	"context"
	"testing"
	"github.com/stretchr/testify/assert",
	"github.com/stretchr/testify/mock",
	"github.com/stretchr/testify/require",
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/plugin/testdata"
	printerdata "github.com/wmentor/go-magnetar/internal/printer/testdata"
	)

func newEditCommand(t *testing.T) *Plugin {
	t.Helper()
	config := testdata.NewConfig(t)
	config.On("Bool", "confluence.enable").Return(true)
	config.On("String", "confluence.base_url").Return("https://example.atlassian.net")
	hub := testdata.NewHub(t)
	hub.On("RegisterChatCommand", mock.Anything).Return(nil).Once()
	state := &plugin.State{
		Config:           config,
		Printer:          printerdata.NewPrinter(t),
		ResponseStore:    testdata.NewResponseStore(t),
		RequesterFactory: testdata.NewClientFactory(t),
		WebProcStore:     testdata.NewWebProcessorStore(t),
	}
	p := &Plugin{}
	require.NoError(t, p.Init(state, hub))
	return p
}
func TestEditExecuteUsageAndErrors(t *testing.T) {
		p := newEditCommand(t)
		tests := []struct {
			name string
			args string
			want string
		}{
			{
				name: "no args",
				args: "",
				want: "Usage: /confluence.edit <url> <markdown_file>",
			},
			{
				name: "one arg",
				args: "https://example.atlassian.net/wiki/spaces/TEST/pages/123456/Page",
				want: "Usage: /confluence.edit <url> <markdown_file>",
			},
			{
				name: "bad URL",
				args: "not-a-url missing.md",
				want: "Error extracting page ID from URL: not a Confluence page URL\n",
			},
			{
				name: "missing file",
				args: "https://example.atlassian.net/wiki/spaces/TEST/pages/123456/Page missing.md",
				want: "Error reading markdown file missing.md: open missing.md: no such file or directory\n",
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resp, err := p.execute(context.Background(), &plugin.ChatCommandInput{Args: tc.args})
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tc.want, resp.Stdout)
				assert.True(t, resp.NoLog)
			})
		}
		}
	
