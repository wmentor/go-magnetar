package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/wmentor/go-magnetar/internal/config"
)

// pluginInfo represents information about an enabled plugin.
type pluginInfo struct {
	name    string
	icon    string
	enabled bool
}

// mcpServerInfo represents information about an MCP server with connection status.
type mcpServerInfo struct {
	name      string
	connected bool
}

// getEnabledPlugins returns a list of enabled plugins from the configuration.
func getEnabledPlugins(cfg *config.Config) []pluginInfo {
	var plugins []pluginInfo

	if cfg.String("confluence.base_url") != "" && cfg.Bool("confluence.enable") {
		plugins = append(plugins, pluginInfo{name: "confluence", icon: "📚", enabled: true})
	}
	if cfg.String("gitlab.base_url") != "" && cfg.Bool("gitlab.enable") {
		plugins = append(plugins, pluginInfo{name: "gitlab", icon: "🦊", enabled: true})
	}
	if cfg.String("github.base_url") != "" && cfg.Bool("github.enable") {
		plugins = append(plugins, pluginInfo{name: "github", icon: "🐙", enabled: true})
	}
	if cfg.String("imap.host") != "" && cfg.Bool("imap.enable") {
		plugins = append(plugins, pluginInfo{name: "imap", icon: "📧", enabled: true})
	}
	if len(cfg.Map("guard.exec")) > 0 {
		plugins = append(plugins, pluginInfo{name: "guard", icon: "🛡️", enabled: true})
	}
	if cfg.String("jira.base_url") != "" && cfg.Bool("jira.enable") {
		plugins = append(plugins, pluginInfo{name: "jira", icon: "🎫", enabled: true})
	}
	if cfg.Bool("mask.enable") {
		plugins = append(plugins, pluginInfo{name: "mask", icon: "🛡️", enabled: true})
	}
	if cfg.String("rag.llm.base_url") != "" && cfg.Bool("rag.enable") {
		plugins = append(plugins, pluginInfo{name: "rag", icon: "🧠", enabled: true})
	}
	if cfg.String("slack.token") != "" && cfg.Bool("slack.enable") {
		plugins = append(plugins, pluginInfo{name: "slack", icon: "📧", enabled: true})
	}
	if cfg.String("smtp.host") != "" && cfg.Bool("smtp.enable") {
		plugins = append(plugins, pluginInfo{name: "smtp", icon: "📧", enabled: true})
	}
	if cfg.Bool("ssh.enable") {
		plugins = append(plugins, pluginInfo{name: "ssh", icon: "🔐", enabled: true})
	}
	if cfg.String("telegram.bot_token") != "" && cfg.Bool("telegram.enable") {
		plugins = append(plugins, pluginInfo{name: "telegram", icon: "📧", enabled: true})
	}
	if !cfg.Bool("web.disable.fetch") || !cfg.Bool("web.disable.search") {
		plugins = append(plugins, pluginInfo{name: "web", icon: "🔭", enabled: true})
	}

	return plugins
}

// writeItemList writes styled "● name" lines to the builder.
func writeItemList(sb *strings.Builder, items []string, readOnly bool) {
	dotColor := colDotReady
	if readOnly {
		dotColor = colDotReadOnly
	}
	for _, name := range items {
		dot := lipgloss.NewStyle().Foreground(dotColor).Render("●")
		line := styPluginItem.Render("  " + dot + " " + name)
		sb.WriteString(line)
		sb.WriteString("\n")
	}
}

// writeMCPItemList writes styled "● name" lines for MCP servers with per-server status.
func writeMCPItemList(sb *strings.Builder, items []mcpServerInfo, readOnly bool) {
	for _, item := range items {
		var dotColor lipgloss.Color
		if !item.connected {
			dotColor = colErr // Red for failed connections
		} else if readOnly {
			dotColor = colDotReadOnly // Yellow in read-only mode
		} else {
			dotColor = colDotReady // Green for connected
		}
		dot := lipgloss.NewStyle().Foreground(dotColor).Render("●")
		line := styPluginItem.Render("  " + dot + " " + item.name)
		sb.WriteString(line)
		sb.WriteString("\n")
	}
}

// pluginsPanel renders the right-side panel showing enabled plugins.
type pluginsPanel struct {
	plugins    []pluginInfo
	mcpServers []mcpServerInfo
	width      int
	height     int
}

// newPluginsPanel creates a new plugins panel.
func newPluginsPanel(cfg *config.Config, mcpServers []mcpServerInfo) *pluginsPanel {
	return &pluginsPanel{
		plugins:    getEnabledPlugins(cfg),
		mcpServers: mcpServers,
	}
}

// render renders the plugins panel.
func (p *pluginsPanel) render(width, height int, readOnly bool) string {
	p.width = width
	p.height = height

	var sb strings.Builder

	// Header
	header := styPanelHeader.Render("Plugins")
	sb.WriteString(header)
	sb.WriteString("\n")

	// Separator
	separator := styPanelBorder.Render(strings.Repeat("─", width-2))
	sb.WriteString(separator)
	sb.WriteString("\n")

	// Plugin list
	if len(p.plugins) == 0 {
		sb.WriteString(styMuted.Render("  No plugins enabled"))
		sb.WriteString("\n")
	} else {
		pluginNames := make([]string, len(p.plugins))
		for i, plugin := range p.plugins {
			pluginNames[i] = plugin.name
		}
		writeItemList(&sb, pluginNames, readOnly)
	}

	// MCP section (only if there are enabled MCP servers)
	if len(p.mcpServers) > 0 {
		// Empty line
		sb.WriteString("\n")

		// MCP header
		mcpHeader := styPanelHeader.Render("MCP")
		sb.WriteString(mcpHeader)
		sb.WriteString("\n")

		// Separator
		sb.WriteString(separator)
		sb.WriteString("\n")

		writeMCPItemList(&sb, p.mcpServers, readOnly)
	}

	// Fill remaining space with empty lines
	contentHeight := strings.Count(sb.String(), "\n")
	for i := contentHeight; i < height-1; i++ {
		sb.WriteString("\n")
	}

	return sb.String()
}

// Styles for the plugins panel.
var (
	styPanelHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39")).
			Padding(0, 0, 0, 2) // 2 spaces left padding to align with plugins

	styPanelBorder = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))

	styPluginItem = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252"))
)
