package cmd

import (
	"github.com/wmentor/go-magnetar/internal/config/configure"
)

// configureFlow runs the interactive configuration wizard.
func configureFlow(g *Globals) error {
	return configure.Run(g.ConfigDir)
}
