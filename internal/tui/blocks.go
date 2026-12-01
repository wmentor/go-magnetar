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

// shellOutputBlock renders shell command output as plain text (preserving newlines).
type shellOutputBlock struct{ text string }

func (b shellOutputBlock) render(width int, _ *glamour.TermRenderer) string {
	// Render as plain text, preserving all newlines
	// Don't use lipgloss Width rendering as it may affect newlines
	return b.text
}

// thinkingBlock renders model reasoning/thinking content.
type thinkingBlock struct{ text string }

func (b thinkingBlock) render(width int, _ *glamour.TermRenderer) string {
	body := strings.ReplaceAll(wrapText(b.text, width-2), "\n", "\n  ")
	return "  " + styThinking.Render(body)
}

// toolCallBlock renders a tool invocation.
type toolCallBlock struct {
	name    string
	args    string
	startAt time.Time
	elapsed time.Duration
	verbose bool
}

func (b toolCallBlock) render(width int, _ *glamour.TermRenderer) string {
	if !b.verbose {
		line := styDim.Render("·") + " " + styMuted.Render(toolReceiptLine(b.name, b.args))
		if b.elapsed > 0 {
			line += styDim.Render("  " + formatElapsed(b.elapsed))
		}
		return truncate(line, max(width, 1))
	}
	header := styTool.Render("⚙ " + b.name)
	body := ""
	if b.args != "" {
		body = styMuted.Render(truncate(oneLine(b.args), 200))
	}
	card := header
	if body != "" {
		card += "\n" + body
	}
	return styCardTool.Width(width - 2).Render(card)
}

// toolReceiptLine renders a concise past-tense record of a completed tool call.
func toolReceiptLine(name, args string) string {
	switch name {
	case "web_search":
		return "Searched " + truncate(oneLine(args), 60)
	case "rag_search":
		return "RAG search: " + truncate(oneLine(args), 60)
	case "file_read":
		return "Read " + truncate(oneLine(args), 80)
	case "cve":
		return "CVE lookup: " + truncate(oneLine(args), 60)
	case "index":
		return "Indexed " + truncate(oneLine(args), 80)
	}
	return "Used " + name
}

// toolResultBlock renders the result of a tool call.
type toolResultBlock struct {
	name     string
	text     string
	isError  bool
	elapsed  time.Duration
	expanded bool
}

const toolResultMaxLines = 12

func (b toolResultBlock) render(width int, _ *glamour.TermRenderer) string {
	body := strings.TrimRight(b.text, "\n")
	lines := strings.Split(body, "\n")
	hidden := 0
	if len(lines) > toolResultMaxLines && !b.expanded {
		hidden = len(lines) - toolResultMaxLines
		lines = lines[:toolResultMaxLines]
		body = strings.Join(lines, "\n")
	}
	if strings.TrimSpace(body) == "" {
		body = styMuted.Render("(no output)")
	}
	footerParts := []string{}
	if hidden > 0 {
		footerParts = append(footerParts, fmt.Sprintf("+%d lines", hidden))
	}
	if b.elapsed > 0 {
		footerParts = append(footerParts, fmtElapsed(b.elapsed))
	}
	footer := ""
	if len(footerParts) > 0 {
		footer = "\n" + styMuted.Render(strings.Join(footerParts, " · "))
	}
	card := styCardResult.Width(width - 2).Render(body + footer)
	if b.isError {
		card = styCardErr.Width(max(width-4, 1)).Render(body + footer)
		return accentCard(card, colWarn)
	}
	return card
}

func (b toolResultBlock) isTruncated() bool {
	body := strings.TrimRight(b.text, "\n")
	return len(strings.Split(body, "\n")) > toolResultMaxLines
}

// noticeBlock is a quiet one-line status note.
type noticeBlock struct{ text string }

func (b noticeBlock) render(width int, _ *glamour.TermRenderer) string {
	return styMuted.Render("· " + indentContinuation(wrapText(b.text, width-2)))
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
	version  string
	isStable bool
	model    string
	cwd      string
}

func (b splashBlock) render(width int, _ *glamour.TermRenderer) string {
	var sb strings.Builder

	// Color version based on stability
	versionStyle := styErr // bright red for unstable
	if b.isStable {
		versionStyle = styOK // green for stable
	}

	title := styAccent.Render("go-magnetar") + versionStyle.Render(" "+b.version)
	sb.WriteString(title + "\n")
	sb.WriteString(styMuted.Render("RAG-powered knowledge assistant") + "\n\n")
	if b.model != "" {
		sb.WriteString(styDim.Render("  Model: ") + styLabel.Render(b.model) + "\n")
	}
	if b.cwd != "" {
		sb.WriteString(styDim.Render("  Dir:   ") + styLabel.Render(b.cwd) + "\n")
	}
	sb.WriteString("\n")
	sb.WriteString(styMuted.Render("  Type your question and press Enter to send.") + "\n")
	sb.WriteString(styMuted.Render("  Use / for commands, ↑↓ for history, Tab for completion.") + "\n")
	return sb.String()
}

// accentCard renders content with a colored left stripe.
func accentCard(content string, barColor lipgloss.Color) string {
	bar := lipgloss.NewStyle().Foreground(barColor).Render("▌")
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = bar + " " + line
	}
	return strings.Join(lines, "\n")
}

// oneLine collapses multi-line string to a single line.
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ⏎ ")
	return strings.TrimSpace(s)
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
		return "<1s"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	m := int(d / time.Minute)
	s := int(d/time.Second) % 60
	return fmt.Sprintf("%dm%02ds", m, s)
}

// fmtElapsed formats a duration with "Took" prefix.
func fmtElapsed(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("Took %dms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("Took %.1fs", d.Seconds())
	default:
		return fmt.Sprintf("Took %s", d.Round(time.Second))
	}
}

// padRight pads s with spaces to n display cells.
func padRight(s string, n int) string {
	w := lipgloss.Width(s)
	if w >= n {
		return s
	}
	return s + strings.Repeat(" ", n-w)
}
