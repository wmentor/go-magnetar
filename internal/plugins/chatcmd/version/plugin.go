package versionplugin

import (
	"context"
	"fmt"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/version"
)

func init() {
	plugin.Register("chatcmd.version", &Plugin{})
}

var template = `✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦

                           🌌  GO-MAGNETAR  🌌

✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦

     💫  Version:      %s
     👨  Commander:    Mikhail Kirillov (wmentor) 
     🌐  Repository:   github.com/wmentor/go-magnetar
     ✨  Engine:       Retrieval-Augmented Generation Engine
     🤖  LLM:          %s
     🪐  License:      MIT
     🛰️  Orbit:        %s
     🌌  Made with:    💖 among the stars

✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦  ·  ✧  ·  ✦

`

// Plugin registers the /version chat command.
type Plugin struct{}

func (p *Plugin) Init(st *plugin.State, hub plugin.Hub) error {
	hub.RegisterChatCommand(plugin.ChatCommand{
		Name: "version",
		Help: "Show the current program version.",
		Execute: func(_ context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
			PrintVersion(st.Config.ProfileParamString("llm.model"))
			return plugin.NopChatCommandResponse, nil
		},
	})
	return nil
}

func PrintVersion(model string) {
	versionStr := version.GetVersion()

	stable := "Stable"
	if !version.IsStable(versionStr) {
		stable = "Unstable"
	}

	fmt.Printf(template, versionStr, model, stable)
}
