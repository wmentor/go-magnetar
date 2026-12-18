package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

// block is one rendered unit in the scrollback transcript.
type block interface {
	render(width int, md *glamour.TermRenderer) string
}

// userBlock renders the user's input message.
type userBlock struct{ text string }

func (b userBlock) render(width int, _ *glamour.TermRenderer) string {
	prefix := styAccent.Render("›")
	return prefix + " " + indentContinuation(wrapText(b.text, width-2))
}

// shellCommandBlock renders a shell command that was executed.
type shellCommandBlock struct{ text string }

func (b shellCommandBlock) render(width int, _ *glamour.TermRenderer) string {
	prefix := styTool.Render("$")
	return prefix + " " + indentContinuation(wrapText(b.text, width-2))
}

// slashCommandBlock renders a slash command that was executed.
type slashCommandBlock struct{ text string }

func (b slashCommandBlock) render(width int, _ *glamour.TermRenderer) string {
	prefix := styAccent.Render("/")
	return prefix + " " + indentContinuation(wrapText(b.text, width-2))
}

// indentContinuation keeps wrapped lines aligned under a two-cell prefix.
func indentContinuation(s string) string {
	return strings.ReplaceAll(s, "\n", "\n  ")
}

// textBlock renders assistant text responses (rendered as markdown).
type textBlock struct{ text string }

func (b textBlock) render(width int, md *glamour.TermRenderer) string {
	if md == nil {
		return wrapText(b.text, width)
	}
	out, err := md.Render(b.text)
	if err != nil {
		return wrapText(b.text, width)
	}
	return strings.Trim(out, "\n")
}

// diffBlock renders diff output with raw ANSI colors (no markdown rendering).
type diffBlock struct{ text string }

func (b diffBlock) render(width int, _ *glamour.TermRenderer) string {
	// Replace tabs with spaces for consistent visual width and mouse selection.
	// ANSI colors are preserved by expandTabs.
	return expandTabs(b.text)
}

// rawTextBlock renders plain text without markdown processing.
type rawTextBlock struct{ text string }

func (b rawTextBlock) render(width int, _ *glamour.TermRenderer) string {
	// Preserve original text with line breaks, no markdown processing.
	// Replace tabs with spaces for consistent visual width and mouse selection.
	return expandTabs(b.text)
}

// codeBlock renders code with syntax highlighting.
type codeBlock struct {
	text     string
	language string
}

func (b codeBlock) render(width int, _ *glamour.TermRenderer) string {
	// Use chroma for syntax highlighting if language is specified.
	if b.language != "" {
		if highlighted, err := highlightCode(b.text, b.language); err == nil {
			// Replace tabs with spaces for consistent visual width and mouse selection.
			return expandTabs(highlighted)
		}
	}
	// Fallback to raw text if highlighting fails or no language specified.
	// Replace tabs with spaces for consistent visual width and mouse selection.
	return expandTabs(b.text)
}

// streamingTextBlock renders streaming assistant text (rendered as markdown).
// The streaming flag indicates whether the stream is still active.
type streamingTextBlock struct {
	text      string
	streaming bool
}

func (b *streamingTextBlock) render(width int, md *glamour.TermRenderer) string {
	if md == nil {
		return wrapText(b.text, width)
	}
	out, err := md.Render(b.text)
	if err != nil {
		return wrapText(b.text, width)
	}
	rendered := strings.Trim(out, "\n")
	// Add a cursor indicator while streaming
	if b.streaming {
		rendered += styDim.Render(" ▍")
	}
	return rendered
}

// streamingReasoningBlock renders streaming reasoning/thinking content.
type streamingReasoningBlock struct {
	text      string
	streaming bool
}

func (b *streamingReasoningBlock) render(width int, _ *glamour.TermRenderer) string {
	// Compact ASCII-style reasoning indicator
	prefix := styMuted.Render("~ ")
	// Remove excessive whitespace/newlines for compact display
	compactText := strings.Join(strings.Fields(b.text), " ")
	content := styMuted.Render(wrapText(compactText, width-2))
	result := prefix + content
	if b.streaming {
		result += styDim.Render(" ▍")
	}
	return result
}

// shellOutputBlock renders shell command output as plain text (preserving newlines).
type shellOutputBlock struct{ text string }

func (b shellOutputBlock) render(width int, _ *glamour.TermRenderer) string {
	// Render as plain text, preserving all newlines
	// Don't use lipgloss Width rendering as it may affect newlines
	// Replace tabs with spaces for consistent visual width
	text := expandTabs(b.text)
	// Remove single trailing newline only for multi-line output to avoid
	// an extra empty line at the bottom of the TUI block.
	if strings.HasSuffix(text, "\n") && strings.Count(text, "\n") > 1 {
		text = text[:len(text)-1]
	}
	return text
}

// noticeBlock is a quiet one-line status note.
type noticeBlock struct{ text string }

func (b noticeBlock) render(width int, _ *glamour.TermRenderer) string {
	return styMuted.Render("· " + indentContinuation(wrapText(b.text, width-2)))
}

// toolCallBlock renders a tool invocation message.
type toolCallBlock struct {
	message string
	params  []any
}

func (b toolCallBlock) render(width int, _ *glamour.TermRenderer) string {
	var sb strings.Builder

	// Arrow prefix
	sb.WriteString("→ ")

	// Message
	sb.WriteString(b.message)

	// Parameters as key-value pairs
	if len(b.params) >= 2 {
		for i := 0; i < len(b.params)-1; i += 2 {
			key := fmt.Sprintf("%v", b.params[i])
			value := fmt.Sprintf("%v", b.params[i+1])
			sb.WriteString(" ")
			sb.WriteString(key)
			sb.WriteString("=")
			sb.WriteString(value)
		}
	}

	return styMuted.Render(sb.String())
}

// errorBlock renders an error message.
type errorBlock struct{ err error }

func (b errorBlock) render(width int, _ *glamour.TermRenderer) string {
	return styErr.Render("! " + indentContinuation(wrapText(b.err.Error(), width-2)))
}

// resultSummaryBlock is a compact completion receipt.
type resultSummaryBlock struct {
	label   string
	detail  string
	elapsed time.Duration
	failed  bool
}

func (b resultSummaryBlock) render(width int, _ *glamour.TermRenderer) string {
	glyph := styOK.Render("✓")
	if b.failed {
		glyph = styWarn.Render("✗")
	}
	parts := []string{strings.TrimSpace(b.label)}
	if strings.TrimSpace(b.detail) != "" {
		parts = append(parts, strings.TrimSpace(b.detail))
	}
	if b.elapsed > 0 {
		parts = append(parts, formatElapsed(b.elapsed))
	}
	line := glyph + " " + strings.Join(parts, styMuted.Render(" · "))
	return styResultSummary.Render(truncate(line, max(width-2, 1)))
}

// splashBlock is the welcome banner shown at startup.
type splashBlock struct {
	version   string
	isStable  bool
	model     string
	cwd       string
	gitBranch string
}

func (b splashBlock) render(width int, _ *glamour.TermRenderer) string {
	var sb strings.Builder

	// Color version based on stability
	versionStyle := styErr // bright red for unstable
	if b.isStable {
		versionStyle = styOK // green for stable
	}

	title := styAccent.Render("go-magnetar") + versionStyle.Render(" "+b.version)
	sb.WriteString(title)
	sb.WriteRune('\n')
	sb.WriteString(styMuted.Render("Multi-agent TUI: agents, knowledge base, MCP server, codecs and security"))
	sb.WriteString("\n\n")
	if b.model != "" {
		sb.WriteString(styDim.Render("  Model: "))
		sb.WriteString(styLabel.Render(b.model))
		sb.WriteString("\n")
	}
	if b.cwd != "" {
		sb.WriteString(styDim.Render("  Dir:   "))
		sb.WriteString(styLabel.Render(b.cwd))
		sb.WriteString("\n")
	}
	if b.gitBranch != "" {
		sb.WriteString(styDim.Render("  Git:   "))
		sb.WriteString(styLabel.Render(b.gitBranch))
		sb.WriteString("\n")
	}
	sb.WriteString("\n")
	sb.WriteString(styMuted.Render("  Type your question and press Enter to send."))
	sb.WriteString("\n")
	sb.WriteString(styMuted.Render("  Use / for commands, ↑↓ for history, Tab for completion."))
	sb.WriteString("\n")
	return sb.String()
}

// oneLine collapses multi-line string to a single line.
func oneLine(s string) string { //nolint:unused // used.
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ⏎ ")
	return strings.TrimSpace(s)
}

// firstLine truncates s at the first newline (or carriage return) and appends
// an ellipsis if content was cut. This keeps multi-line labels (e.g. commands
// with heredocs) from breaking single-line frame borders.
func firstLine(s string) string {
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		return s[:idx] + "…"
	}
	return s
}

// truncate shortens s to at most n display cells.
func truncate(s string, n int) string {
	if lipgloss.Width(s) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	// Simple truncation - in production use ansi.Truncate
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}

// wrapText wraps text to the given width.
func wrapText(s string, width int) string {
	if width <= 0 {
		return s
	}
	return lipgloss.NewStyle().Width(width).Render(s)
}

// formatElapsed formats a duration for display.
func formatElapsed(d time.Duration) string {
	if d > 0 && d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.3fs", d.Seconds())
	}
	m := int(d / time.Minute)
	s := int(d/time.Second) % 60
	return fmt.Sprintf("%dm%02ds", m, s)
}

// padRight pads s with spaces to n display cells.
func padRight(s string, n int) string {
	w := lipgloss.Width(s)
	if w >= n {
		return s
	}
	return s + strings.Repeat(" ", n-w)
}

// formatInfoMessage formats a message with key-value parameters.
func formatInfoMessage(message string, params []any) string {
	if len(params) < 2 {
		return message
	}

	var sb strings.Builder
	sb.WriteString(message)

	for i := 0; i < len(params)-1; i += 2 {
		key := fmt.Sprintf("%v", params[i])
		value := fmt.Sprintf("%v", params[i+1])
		sb.WriteString(" ")
		sb.WriteString(key)
		sb.WriteString("=")
		sb.WriteString(value)
	}

	return sb.String()
}

// tabWidth is the number of spaces used to represent a tab character.
const tabWidth = 4

// streamOutputBlock renders real-time streaming output in a compact frame.
// It displays up to maxLines lines of output, with a labeled border.
type streamOutputBlock struct {
	label    string
	lines    []string
	maxLines int
}

func (b *streamOutputBlock) render(width int, _ *glamour.TermRenderer) string {
	if width <= 4 {
		// Too narrow to render a frame
		return strings.Join(b.lines, "\n")
	}

	innerWidth := width - 4 // Account for "│ " and " │" borders

	// Cut label at the first newline so embedded newlines (e.g. heredoc
	// commands) don't break the frame border.
	label := firstLine(b.label)

	// Truncate label to 48 characters max
	if len(label) > 48 {
		label = label[:45] + "..." // 45 chars + "..." = 48 total
	}

	// Build header line
	header := label
	if lipgloss.Width(header) > innerWidth-2 {
		// Truncate label if too long for the viewport
		header = truncate(header, innerWidth-2)
	}

	var sb strings.Builder

	// Top border with label
	topBorder := "┌─ " + header + " "
	remaining := innerWidth + 3 - lipgloss.Width(topBorder)
	if remaining > 0 {
		topBorder += strings.Repeat("─", remaining)
	}
	topBorder += "┐"
	sb.WriteString(styMuted.Render(topBorder))
	sb.WriteString("\n")

	// Content lines
	displayLines := b.lines
	if len(displayLines) > b.maxLines {
		displayLines = displayLines[len(displayLines)-b.maxLines:]
	}

	for _, line := range displayLines {
		// Replace tabs with spaces for accurate width calculation
		// Tabs expand to multiple spaces in terminal but count as 1 character
		line = expandTabs(line)

		// Truncate line if too long
		if lipgloss.Width(line) > innerWidth {
			line = truncate(line, innerWidth)
		}
		sb.WriteString(styMuted.Render("│ "))
		sb.WriteString(line)
		// Pad to innerWidth
		padding := innerWidth - lipgloss.Width(line)
		if padding > 0 {
			sb.WriteString(strings.Repeat(" ", padding))
		}
		sb.WriteString(styMuted.Render(" │"))
		sb.WriteString("\n")
	}

	// Bottom border
	bottomBorder := "└" + strings.Repeat("─", innerWidth+2) + "┘"
	sb.WriteString(styMuted.Render(bottomBorder))

	return sb.String()
}

// expandTabs replaces tab characters with spaces, using tab stops at every tabWidth columns.
// This ensures consistent visual width for text selection and display.
// ANSI escape sequences (starting with ESC and ending with a letter) are written to the
// output but not counted toward the visible column position.
func expandTabs(s string) string {
	if !strings.ContainsRune(s, '\t') {
		return s
	}

	var sb strings.Builder
	col := 0
	inEscape := false
	for _, r := range s {
		switch {
		case r == '\033':
			// Start of ANSI escape sequence — write but don't count as visible column.
			inEscape = true
			sb.WriteRune(r)
		case inEscape:
			// Inside ANSI escape sequence — write but don't count as visible column.
			sb.WriteRune(r)
			// ANSI escape sequences end with a letter (A-Z or a-z).
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEscape = false
			}
		case r == '\t':
			// Tab stops at every tabWidth columns.
			spaces := tabWidth - (col % tabWidth)
			sb.WriteString(strings.Repeat(" ", spaces))
			col += spaces
		case r == '\n':
			sb.WriteRune(r)
			col = 0
		default:
			sb.WriteRune(r)
			col++
		}
	}
	return sb.String()
}
