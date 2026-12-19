package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// slashCommand represents a chat command for the picker.
type slashCommand struct {
	cmd  string
	desc string
}

// commandPicker is the inline command selector.
type commandPicker struct {
	visible      bool
	matches      []slashCommand
	selected     int
	dismissedFor string
}

// slashCommands returns all available chat commands.
func (m *model) slashCommands() []slashCommand {
	var cmds []slashCommand
	for _, cmd := range plugin.ChatCommands() {
		desc := cmd.Help
		if desc == "" {
			desc = "No description"
		}
		cmds = append(cmds, slashCommand{
			cmd:  "/" + cmd.Name,
			desc: desc,
		})
		// Add aliases.
		for _, alias := range cmd.Aliases {
			cmds = append(cmds, slashCommand{
				cmd:  "/" + alias,
				desc: desc + " (alias)",
			})
		}
	}

	// Add flows as slash commands
	if m.state != nil && m.state.FlowStore != nil {
		flows := m.state.FlowStore.List()
		for _, flow := range flows {
			// Skip flows with hide.command: true
			if flow.HideCommand {
				continue
			}
			desc := flow.Description
			if desc == "" {
				desc = "Flow"
			}
			cmds = append(cmds, slashCommand{
				cmd:  "/" + flow.Name,
				desc: desc + " (flow)",
			})
		}
	}

	return cmds
}

// updatePicker updates the picker visibility based on input.
func (m *model) updatePicker() {
	wasVisible := m.picker.visible
	query, ok := pickerQuery(m.input.Value())
	if !ok {
		m.hidePicker()
		if wasVisible {
			m.layout()
		}
		return
	}

	if m.picker.dismissedFor != "" {
		if query == m.picker.dismissedFor {
			m.picker.visible = false
			m.picker.matches = nil
			m.picker.selected = 0
			if wasVisible {
				m.layout()
			}
			return
		}
		m.picker.dismissedFor = ""
	}

	var matches []slashCommand
	for _, c := range m.slashCommands() {
		if strings.HasPrefix(c.cmd, query) {
			matches = append(matches, c)
		}
	}
	m.picker.matches = matches
	m.picker.visible = len(matches) > 0
	if m.picker.selected >= len(matches) {
		m.picker.selected = len(matches) - 1
	}
	if m.picker.selected < 0 {
		m.picker.selected = 0
	}
	m.layout()
}

// pickerQuery extracts the command query from input.
func pickerQuery(input string) (string, bool) {
	if !strings.HasPrefix(input, "/") {
		return "", false
	}
	query := strings.TrimSpace(input)
	if strings.ContainsAny(query, " \t\n\r") {
		return "", false
	}
	return query, true
}

// movePickerSelection moves the selection up or down.
func (m *model) movePickerSelection(delta int) bool { //nolint:unparam // it's ok.
	if !m.picker.visible || len(m.picker.matches) == 0 {
		return false
	}
	n := len(m.picker.matches)
	m.picker.selected = (m.picker.selected + delta + n) % n
	return true
}

// acceptPicker accepts the currently selected command.
func (m *model) acceptPicker() bool {
	if !m.picker.visible || len(m.picker.matches) == 0 {
		return false
	}
	current := strings.TrimSpace(m.input.Value())

	// If only one match, accept it directly
	if len(m.picker.matches) == 1 {
		cmd := m.picker.matches[0].cmd
		if current == cmd {
			return false
		}
		m.input.SetValue(cmd)
		m.picker = commandPicker{dismissedFor: cmd}
		return true
	}

	// Multiple matches - try to expand to common prefix
	cmds := make([]string, len(m.picker.matches))
	for i, sc := range m.picker.matches {
		cmds[i] = sc.cmd
	}
	commonPrefix := findCommonPrefix(cmds)

	// If common prefix is longer than current input, expand to it
	if len(commonPrefix) > len(current) && strings.HasPrefix(commonPrefix, current) {
		m.input.SetValue(commonPrefix)
		// Don't dismiss picker - let updatePicker refresh it with new matches
		return true
	}

	// Common prefix equals current input - don't accept automatically
	// Let user choose from picker using arrow keys and Tab
	return false
}

// hidePicker hides the command picker.
func (m *model) hidePicker() {
	m.picker.visible = false
	m.picker.matches = nil
	m.picker.selected = 0
	m.picker.dismissedFor = ""
}

// pickerView renders the command picker.
func (m *model) pickerView() string {
	if !m.picker.visible || len(m.picker.matches) == 0 {
		return ""
	}
	return renderPicker(m.width, m.picker, m.maxPickerRows())
}

// renderPicker renders the picker UI.
func renderPicker(width int, picker commandPicker, rowLimits ...int) string {
	if width <= 0 || len(picker.matches) == 0 {
		return ""
	}
	maxRows := len(picker.matches) + 2 // heading + matches + footer
	if len(rowLimits) > 0 {
		maxRows = min(maxRows, rowLimits[0])
	}
	if maxRows < 3 {
		return ""
	}
	start, end := pickerWindow(len(picker.matches), picker.selected, maxRows-2)
	contentWidth := max(
		// styPicker adds one column of horizontal padding.
		width-2, 1)
	cmdWidth := pickerCommandWidth(picker.matches)
	maxCmdWidth := contentWidth - 5 // prefix + gap + at least one desc column
	if maxCmdWidth < 1 {
		maxCmdWidth = contentWidth
	}
	if cmdWidth > maxCmdWidth {
		cmdWidth = maxCmdWidth
	}
	descWidth := max(
		// prefix + gap
		contentWidth-cmdWidth-4, 0)

	lines := []string{styLabel.Render("Commands")}
	for i := start; i < end; i++ {
		c := picker.matches[i]
		name := padRight(truncate(c.cmd, cmdWidth), cmdWidth)
		prefix := "  "
		cmdStyle := styPickerCommand
		descStyle := styMuted
		if i == picker.selected {
			prefix = styPickerSelected.Render("›") + " "
			cmdStyle = styPickerSelected
		}
		line := prefix + cmdStyle.Render(name)
		if descWidth > 0 {
			line += "  " + descStyle.Render(truncate(c.desc, descWidth))
		}
		lines = append(lines, line)
	}
	footer := fmt.Sprintf("↑↓ select · tab insert · esc close  %d/%d", picker.selected+1, len(picker.matches))
	lines = append(lines, styMuted.Render(truncate(footer, contentWidth)))
	return styPicker.Render(strings.Join(lines, "\n"))
}

// pickerWindow returns the visible range of items.
func pickerWindow(total, selected, limit int) (int, int) {
	if limit <= 0 || total <= 0 {
		return 0, 0
	}
	if limit >= total {
		return 0, total
	}
	selected = min(max(selected, 0), total-1)
	start := max(selected-limit+1, 0)
	end := min(start+limit, total)
	return start, end
}

// pickerCommandWidth calculates the width for command names.
func pickerCommandWidth(commands []slashCommand) int {
	width := 0
	for _, c := range commands {
		if n := lipgloss.Width(c.cmd); n > width {
			width = n
		}
	}
	if width < 10 {
		return 10
	}
	if width > 24 {
		return 24
	}
	return width
}
