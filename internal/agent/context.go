package agent

import (
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// projectContextFiles lists project context files in priority order; the first one found is loaded.
var projectContextFiles = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"}

// loadProjectContext returns the name and content of the first existing project context file in root.
func loadProjectContext(root plugin.FileGuard) (string, []byte, bool) {
	if root == nil {
		return "", nil, false
	}
	for _, name := range projectContextFiles {
		if content, err := root.ReadFile(name); err == nil {
			return name, content, true
		}
	}
	return "", nil, false
}
