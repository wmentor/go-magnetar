package tui

import "github.com/charmbracelet/lipgloss"

// Color palette for modern TUI.
var (
	colMuted  = lipgloss.Color("244")
	colDim    = lipgloss.Color("240")
	colAccent = lipgloss.Color("12")  // Blue accent
	colTool   = lipgloss.Color("14")  // Cyan for tools
	colOK     = lipgloss.Color("10")  // Green for success
	colWarn   = lipgloss.Color("173") // Copper for warnings
	colErr    = lipgloss.Color("167") // Red for errors
	colSelect = lipgloss.Color("62")  // Purple for selection background

	// Status dot colors.
	colDotReady    = lipgloss.Color("42")  // Green - idle
	colDotReadOnly = lipgloss.Color("220") // Yellow - read-only mode
	colDotThinking = lipgloss.Color("208") // Orange - thinking

	// Cyan - tool running.
	colDotTool = lipgloss.Color("14") //nolint:unused // useful.

	// Background colors.
	colCardBg  = lipgloss.Color("236") //nolint:unused // useful.
	colToolBg  = lipgloss.Color("235") //nolint:unused // useful.
	colInputBg = lipgloss.Color("234")

	// Style definitions.
	styMuted    = lipgloss.NewStyle().Foreground(colMuted)
	styDim      = lipgloss.NewStyle().Foreground(colDim)
	styLabel    = lipgloss.NewStyle().Bold(true)
	styAccent   = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styTool     = lipgloss.NewStyle().Foreground(colTool).Bold(true)
	styOK       = lipgloss.NewStyle().Foreground(colOK)
	styWarn     = lipgloss.NewStyle().Foreground(colWarn)
	styReadOnly = lipgloss.NewStyle().Foreground(colDotReadOnly)
	styErr      = lipgloss.NewStyle().Foreground(colErr)
	styThinking = lipgloss.NewStyle().Foreground(colMuted) //nolint:unused // useful.

	styCardTool = lipgloss.NewStyle(). //nolint:unused // useful.
			Background(colToolBg).
			Padding(0, 1)

	styCardResult = lipgloss.NewStyle(). //nolint:unused // useful.
			Background(colCardBg).
			Padding(0, 1)

	styCardErr = lipgloss.NewStyle(). //nolint:unused // useful.
			Background(colCardBg).
			Padding(0, 1)

	styResultSummary = lipgloss.NewStyle().
				Padding(0, 1)

	// Input bar - solid background like Codex.
	styInputBar = lipgloss.NewStyle().
			Background(colInputBg).
			Padding(1, 1)

	styPicker = lipgloss.NewStyle().
			Padding(0, 1)

	styPickerSelected = lipgloss.NewStyle().
				Foreground(colTool).
				Bold(true)

	styPickerCommand = lipgloss.NewStyle().
				Bold(true)

	styFooter = lipgloss.NewStyle().
			Foreground(colMuted)

	// Selection highlight style.
	stySelect = lipgloss.NewStyle().
			Background(colSelect).
			Foreground(lipgloss.Color("230"))
)
