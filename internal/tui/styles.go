package tui

import "github.com/charmbracelet/lipgloss"

// Color palette for modern TUI
var (
	colMuted  = lipgloss.Color("244")
	colDim    = lipgloss.Color("240")
	colAccent = lipgloss.Color("12")  // Blue accent
	colTool   = lipgloss.Color("14")  // Cyan for tools
	colOK     = lipgloss.Color("10")  // Green for success
	colWarn   = lipgloss.Color("173") // Copper for warnings
	colErr    = lipgloss.Color("167") // Red for errors

	// Status dot colors
	colDotReady    = lipgloss.Color("42")  // Green - idle
	colDotThinking = lipgloss.Color("208") // Orange - thinking
	colDotTool     = lipgloss.Color("14")  // Cyan - tool running

	// Background colors
	colCardBg  = lipgloss.Color("236")
	colToolBg  = lipgloss.Color("235")
	colInputBg = lipgloss.Color("234")

	// Style definitions
	styMuted    = lipgloss.NewStyle().Foreground(colMuted)
	styDim      = lipgloss.NewStyle().Foreground(colDim)
	styLabel    = lipgloss.NewStyle().Bold(true)
	styAccent   = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styTool     = lipgloss.NewStyle().Foreground(colTool).Bold(true)
	styOK       = lipgloss.NewStyle().Foreground(colOK)
	styWarn     = lipgloss.NewStyle().Foreground(colWarn)
	styErr      = lipgloss.NewStyle().Foreground(colErr)
	styThinking = lipgloss.NewStyle().Foreground(colMuted)

	styCardTool = lipgloss.NewStyle().
			Background(colToolBg).
			Padding(0, 1)

	styCardResult = lipgloss.NewStyle().
			Background(colCardBg).
			Padding(0, 1)

	styCardErr = lipgloss.NewStyle().
			Background(colCardBg).
			Padding(0, 1)

	styResultSummary = lipgloss.NewStyle().
				Padding(0, 1)

	// Input bar - solid background like Codex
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
)
